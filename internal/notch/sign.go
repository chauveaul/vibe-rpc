package notch

// Signing VibeNotch.app with a local certificate (see docs/adr/0007).
//
// Releases are ad-hoc signed because the project has no paid Apple Developer
// ID. An ad-hoc signature is just a hash of the build, so every upgrade gives
// VibeNotch a new code identity and macOS forgets what it allowed the old one
// (privacy permissions, "Always Allow" keychain answers, firewall rules).
// Signed with the same certificate every time, the identity stays put.
//
// `vibe-rpc notch sign` creates a self-signed code signing identity named
// vibe-rpc-cert in the login keychain (once, and only when the user runs it)
// and re-signs the installed app with it. After that, whoever is about to
// launch a freshly upgraded, ad-hoc signed VibeNotch (the daemon, `notch on`,
// `notch install`) re-signs it first with KeepSigned.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// CertName is the code signing identity `vibe-rpc notch sign` creates and
// reuses.
const CertName = "vibe-rpc-cert"

// certConfig makes a leaf certificate that macOS accepts for code signing.
const certConfig = `[req]
distinguished_name = dn
x509_extensions = ext
prompt = no
[dn]
CN = ` + CertName + `
[ext]
basicConstraints = critical,CA:false
keyUsage = critical,digitalSignature
extendedKeyUsage = critical,codeSigning
`

// IdentityState says whether the vibe-rpc-cert identity exists and is usable.
type IdentityState int

const (
	// IdentityMissing: no vibe-rpc-cert identity in the keychain.
	IdentityMissing IdentityState = iota
	// IdentityUntrusted: it exists but isn't trusted for code signing yet.
	IdentityUntrusted
	// IdentityValid: ready to sign with.
	IdentityValid
)

// Signer runs the keychain and codesign tools. The zero value uses the login
// keychain and the real commands; tests point it at a throwaway keychain or
// swap the command runners.
type Signer struct {
	// Keychain holds the identity. "" means the login keychain.
	Keychain string
	// Out receives progress messages. nil discards them.
	Out io.Writer
	// Run runs a command and returns its stdout and stderr. nil runs it for
	// real.
	Run func(ctx context.Context, name string, args ...string) (stdout, stderr []byte, err error)
	// RunInteractive runs a command attached to the terminal, for steps that
	// may ask for the user's password. nil runs it for real.
	RunInteractive func(ctx context.Context, name string, args ...string) error
}

func (s Signer) keychain() string {
	if s.Keychain != "" {
		return s.Keychain
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Keychains", "login.keychain-db")
}

func (s Signer) out() io.Writer {
	if s.Out == nil {
		return io.Discard
	}
	return s.Out
}

func (s Signer) run(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
	if s.Run != nil {
		return s.Run(ctx, name, args...)
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: name and args are the fixed security/codesign/openssl calls in this file
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

func (s Signer) runInteractive(ctx context.Context, name string, args ...string) error {
	if s.RunInteractive != nil {
		return s.RunInteractive(ctx, name, args...)
	}
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: name and args are the fixed security/codesign/openssl calls in this file
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// Identity reports whether vibe-rpc-cert exists and is trusted. It only
// reads the keychain.
func (s Signer) Identity(ctx context.Context) IdentityState {
	if s.findIdentity(ctx, true) {
		return IdentityValid
	}
	if s.findIdentity(ctx, false) {
		return IdentityUntrusted
	}
	return IdentityMissing
}

func (s Signer) findIdentity(ctx context.Context, validOnly bool) bool {
	args := []string{"find-identity"}
	if validOnly {
		args = append(args, "-v")
	}
	args = append(args, "-p", "codesigning", s.keychain())
	stdout, _, _ := s.run(ctx, "/usr/bin/security", args...)
	return listsIdentity(string(stdout))
}

// listsIdentity reports whether `security find-identity` output names
// vibe-rpc-cert exactly (not, say, "vibe-rpc-cert-old").
func listsIdentity(out string) bool {
	return strings.Contains(out, `"`+CertName+`"`)
}

// Authority returns who signed app: the first Authority= line of
// `codesign -dvv`, or "" for an ad-hoc signed or unsigned app.
func (s Signer) Authority(ctx context.Context, app string) string {
	_, stderr, _ := s.run(ctx, "/usr/bin/codesign", "-dvv", app)
	return parseAuthority(string(stderr))
}

func parseAuthority(out string) string {
	for _, line := range strings.Split(out, "\n") {
		if a, ok := strings.CutPrefix(strings.TrimSpace(line), "Authority="); ok {
			return a
		}
	}
	return ""
}

// developerID reports whether authority is an Apple Developer ID, whose
// identity is already stable: re-signing it locally would only lose the
// notarization.
func developerID(authority string) bool {
	return strings.HasPrefix(authority, "Developer ID Application:")
}

// EnsureIdentity makes vibe-rpc-cert ready to sign with: it creates the
// certificate if it's missing and trusts it for code signing if it isn't
// yet. Trusting asks for the user's password, so only an explicit user
// command may call this, never the daemon.
func (s Signer) EnsureIdentity(ctx context.Context) error {
	switch s.Identity(ctx) {
	case IdentityValid:
		fmt.Fprintf(s.out(), "Certificate %q found in the keychain.\n", CertName)
		return nil
	case IdentityUntrusted:
		fmt.Fprintf(s.out(), "Certificate %q exists but isn't trusted for code signing yet.\n", CertName)
		return s.trustExisting(ctx)
	}
	fmt.Fprintf(s.out(), "Creating the self-signed code signing certificate %q…\n", CertName)
	dir, err := os.MkdirTemp("", "vibe-rpc-sign-*") // 0700, so only this user can read the key
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	cert, err := s.createIdentity(ctx, dir)
	if err != nil {
		return err
	}
	fmt.Fprintln(s.out(), "Certificate added to the login keychain.")
	return s.trust(ctx, cert)
}

// createIdentity generates a certificate and key in dir and imports them into
// the keychain, letting codesign use the key. It returns the certificate's
// path for trusting.
func (s Signer) createIdentity(ctx context.Context, dir string) (string, error) {
	cnf := filepath.Join(dir, "cert.cnf")
	key := filepath.Join(dir, "key.pem")
	cert := filepath.Join(dir, "cert.pem")
	p12 := filepath.Join(dir, "identity.p12")
	if err := os.WriteFile(cnf, []byte(certConfig), 0o600); err != nil {
		return "", err
	}
	// The system LibreSSL, not a Homebrew OpenSSL 3, whose PKCS#12 defaults
	// `security import` can't read.
	if err := s.quiet(ctx, "creating the certificate", "/usr/bin/openssl",
		"req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "3650",
		"-config", cnf, "-keyout", key, "-out", cert); err != nil {
		return "", err
	}
	// The PKCS#12 bundle only lives for a moment in the private directory;
	// its password just satisfies `security import`.
	pw := make([]byte, 16)
	if _, err := rand.Read(pw); err != nil {
		return "", err
	}
	password := hex.EncodeToString(pw)
	if err := s.quiet(ctx, "packaging the certificate", "/usr/bin/openssl",
		"pkcs12", "-export", "-name", CertName, "-inkey", key, "-in", cert,
		"-out", p12, "-passout", "pass:"+password); err != nil {
		return "", err
	}
	if err := s.quiet(ctx, "importing the certificate into the keychain", "/usr/bin/security",
		"import", p12, "-k", s.keychain(), "-P", password, "-T", "/usr/bin/codesign"); err != nil {
		return "", err
	}
	return cert, nil
}

func (s Signer) trustExisting(ctx context.Context) error {
	pem, _, err := s.run(ctx, "/usr/bin/security", "find-certificate", "-c", CertName, "-p", s.keychain())
	if err != nil || len(pem) == 0 {
		return fmt.Errorf("couldn't read the existing %q certificate from the keychain", CertName)
	}
	dir, err := os.MkdirTemp("", "vibe-rpc-sign-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	cert := filepath.Join(dir, "cert.pem")
	if err := os.WriteFile(cert, pem, 0o600); err != nil {
		return err
	}
	return s.trust(ctx, cert)
}

func (s Signer) trust(ctx context.Context, cert string) error {
	fmt.Fprintln(s.out(), "Trusting it for code signing (macOS asks for your password)…")
	if err := s.runInteractive(ctx, "/usr/bin/security", "add-trusted-cert",
		"-r", "trustRoot", "-p", "codeSign", "-k", s.keychain(), cert); err != nil {
		return fmt.Errorf("trusting the certificate failed or was cancelled: %w", err)
	}
	if s.Identity(ctx) != IdentityValid {
		return fmt.Errorf("%q still isn't a valid code signing identity; check it in Keychain Access", CertName)
	}
	fmt.Fprintln(s.out(), "Certificate trusted for code signing.")
	return nil
}

// Sign re-signs app with vibe-rpc-cert and checks the result.
func (s Signer) Sign(ctx context.Context, app string) error {
	if real, err := filepath.EvalSymlinks(app); err == nil {
		app = real // Homebrew's opt/ path is a symlink into the Cellar
	}
	_, stderr, err := s.run(ctx, "/usr/bin/codesign", "--force", "--sign", CertName,
		"--keychain", s.keychain(), app)
	if err != nil {
		return signError(app, string(stderr), err)
	}
	if got := s.Authority(ctx, app); got != CertName {
		return fmt.Errorf("%s is signed by %q instead of %q after codesign", app, got, CertName)
	}
	return nil
}

// signError turns codesign's failures into something the user can act on.
func signError(app, stderr string, err error) error {
	msg := strings.TrimSpace(stderr)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("codesign timed out signing %s (is macOS waiting for you to allow access to the %q key?)", app, CertName)
	case strings.Contains(msg, "Operation not permitted"):
		return fmt.Errorf("macOS blocked changing %s. Allow your terminal (or vibe-rpc) under System Settings > Privacy & Security > App Management, then run `vibe-rpc notch sign` again", app)
	case strings.Contains(msg, "Permission denied"):
		return fmt.Errorf("can't write to %s. Install VibeNotch in ~/Applications with `vibe-rpc notch install`, or make the app yours with `sudo chown -R $USER %q`", app, app)
	case msg != "":
		return fmt.Errorf("codesign failed: %s", msg)
	}
	return fmt.Errorf("codesign failed: %w", err)
}

func (s Signer) quiet(ctx context.Context, what, name string, args ...string) error {
	_, stderr, err := s.run(ctx, name, args...)
	if err != nil {
		if msg := strings.TrimSpace(string(stderr)); msg != "" {
			return fmt.Errorf("%s failed: %s", what, msg)
		}
		return fmt.Errorf("%s failed: %w", what, err)
	}
	return nil
}

// SignResult says what SignApp did.
type SignResult struct {
	// Before is who signed the app before ("" for ad-hoc).
	Before string
	// Changed is false when the app was already signed with vibe-rpc-cert,
	// so macOS keeps everything it allowed.
	Changed bool
}

// ErrDeveloperID means the app already carries an Apple Developer ID
// signature, which is stable and notarized, so it's left alone.
var ErrDeveloperID = errors.New("already signed with a Developer ID")

// SignApp is `vibe-rpc notch sign`: it makes sure vibe-rpc-cert exists
// (creating and trusting it if needed) and signs app with it.
func (s Signer) SignApp(ctx context.Context, app string) (SignResult, error) {
	before := s.Authority(ctx, app)
	if developerID(before) {
		return SignResult{Before: before}, ErrDeveloperID
	}
	if err := s.EnsureIdentity(ctx); err != nil {
		return SignResult{Before: before}, err
	}
	if before == CertName {
		return SignResult{Before: before}, nil
	}
	fmt.Fprintf(s.out(), "Signing %s…\n", app)
	fmt.Fprintf(s.out(), "  (macOS may ask once to let codesign use the key: choose \"Always Allow\" so upgrades can re-sign it without asking)\n")
	if err := s.Sign(ctx, app); err != nil {
		return SignResult{Before: before}, err
	}
	return SignResult{Before: before, Changed: true}, nil
}

// KeepSigned re-signs an ad-hoc signed app (a fresh install or upgrade) with
// vibe-rpc-cert, if the user has set that identity up with `notch sign`. It
// never creates or trusts an identity, and leaves apps signed by anyone
// (vibe-rpc-cert, a Developer ID) alone. It reports whether it signed.
func (s Signer) KeepSigned(ctx context.Context, app string) (bool, error) {
	if runtime.GOOS != "darwin" || app == "" {
		return false, nil
	}
	if s.Authority(ctx, app) != "" {
		return false, nil
	}
	if s.Identity(ctx) != IdentityValid {
		return false, nil
	}
	if err := s.Sign(ctx, app); err != nil {
		return false, err
	}
	return true, nil
}
