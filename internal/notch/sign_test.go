package notch

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestListsIdentity(t *testing.T) {
	listed := "  1) 51189A75AFE3FC09F23DF1401D19E95D68DD3F9F \"vibe-rpc-cert\"\n     1 valid identities found\n"
	if !listsIdentity(listed) {
		t.Error("missed the identity")
	}
	if listsIdentity("     0 valid identities found\n") {
		t.Error("found an identity in empty output")
	}
	if listsIdentity("  1) ABC \"vibe-rpc-cert-old\"\n") {
		t.Error("matched a different identity by prefix")
	}
}

func TestParseAuthority(t *testing.T) {
	out := "Executable=/Applications/VibeNotch.app/Contents/MacOS/VibeNotch\nIdentifier=io.github.chauveaul.vibenotch\nAuthority=vibe-rpc-cert\nTeamIdentifier=not set\n"
	if got := parseAuthority(out); got != CertName {
		t.Errorf("parseAuthority = %q", got)
	}
	if got := parseAuthority("Signature=adhoc\nTeamIdentifier=not set\n"); got != "" {
		t.Errorf("ad-hoc parseAuthority = %q, want empty", got)
	}
	devID := "Authority=Developer ID Application: Someone (ABCDE12345)\nAuthority=Developer ID Certification Authority\n"
	if got := parseAuthority(devID); !developerID(got) {
		t.Errorf("parseAuthority = %q, want the Developer ID leaf", got)
	}
}

// fakeTools stands in for security and codesign: it records every command
// and answers find-identity and codesign -dvv from its fields.
type fakeTools struct {
	authority   string // what codesign -dvv reports
	valid       bool   // find-identity -v lists vibe-rpc-cert
	present     bool   // find-identity (without -v) lists it
	signErr     string // stderr of a failing codesign --sign
	calls       []string
	interactive []string
}

func (f *fakeTools) signer() Signer {
	return Signer{
		Keychain: "/tmp/test.keychain-db",
		Run: func(_ context.Context, name string, args ...string) ([]byte, []byte, error) {
			call := filepath.Base(name) + " " + strings.Join(args, " ")
			f.calls = append(f.calls, call)
			switch {
			case strings.HasPrefix(call, "security find-identity -v"):
				if f.valid {
					return []byte(`1) ABC "vibe-rpc-cert"`), nil, nil
				}
			case strings.HasPrefix(call, "security find-identity"):
				if f.present || f.valid {
					return []byte(`1) ABC "vibe-rpc-cert"`), nil, nil
				}
			case strings.HasPrefix(call, "codesign -dvv"):
				if f.authority == "" {
					return nil, []byte("Signature=adhoc\n"), nil
				}
				return nil, []byte("Authority=" + f.authority + "\n"), nil
			case strings.HasPrefix(call, "codesign --force"):
				if f.signErr != "" {
					return nil, []byte(f.signErr), errors.New("exit status 1")
				}
				f.authority = CertName
			case strings.HasPrefix(call, "security find-certificate"):
				return []byte("-----BEGIN CERTIFICATE-----\n"), nil, nil
			}
			return nil, nil, nil
		},
		RunInteractive: func(_ context.Context, name string, args ...string) error {
			f.interactive = append(f.interactive, filepath.Base(name)+" "+strings.Join(args, " "))
			f.valid = true
			return nil
		},
	}
}

func (f *fakeTools) ran(prefix string) bool {
	for _, c := range append(append([]string{}, f.calls...), f.interactive...) {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

func TestKeepSignedNeverCreatesAnIdentity(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("signing is macOS only")
	}
	f := &fakeTools{}
	signed, err := f.signer().KeepSigned(context.Background(), "/Applications/VibeNotch.app")
	if signed || err != nil {
		t.Fatalf("KeepSigned = %v, %v; want false, nil without an identity", signed, err)
	}
	if f.ran("codesign --force") || f.ran("security import") || f.ran("security add-trusted-cert") || f.ran("openssl") {
		t.Fatalf("KeepSigned changed something without an identity: %v %v", f.calls, f.interactive)
	}

	// An untrusted identity isn't trusted behind the user's back either.
	f = &fakeTools{present: true}
	if signed, _ := f.signer().KeepSigned(context.Background(), "/Applications/VibeNotch.app"); signed || len(f.interactive) > 0 {
		t.Fatalf("KeepSigned signed or asked for trust with an untrusted identity: %v", f.interactive)
	}
}

func TestKeepSignedResignsAdHocApps(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("signing is macOS only")
	}
	app := t.TempDir()
	f := &fakeTools{valid: true}
	signed, err := f.signer().KeepSigned(context.Background(), app)
	if !signed || err != nil {
		t.Fatalf("KeepSigned = %v, %v; want true, nil", signed, err)
	}
	if !f.ran("codesign --force --sign vibe-rpc-cert --keychain /tmp/test.keychain-db") {
		t.Fatalf("didn't sign with vibe-rpc-cert from the keychain: %v", f.calls)
	}

	// Already ours, or a Developer ID: left alone.
	for _, auth := range []string{CertName, "Developer ID Application: Someone (ABCDE12345)"} {
		f := &fakeTools{valid: true, authority: auth}
		if signed, err := f.signer().KeepSigned(context.Background(), app); signed || err != nil || f.ran("codesign --force") {
			t.Errorf("KeepSigned re-signed an app signed by %q", auth)
		}
	}
}

func TestSignAppCreatesAndTrustsOnce(t *testing.T) {
	f := &fakeTools{}
	s := f.signer() // openssl is faked too: nothing touches a real keychain
	res, err := s.SignApp(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if !res.Changed || res.Before != "" {
		t.Fatalf("SignApp = %+v, want a change from ad-hoc", res)
	}
	for _, want := range []string{"openssl req", "openssl pkcs12", "security import", "security add-trusted-cert -r trustRoot -p codeSign", "codesign --force --sign vibe-rpc-cert"} {
		if !f.ran(want) {
			t.Errorf("SignApp didn't run %q: %v %v", want, f.calls, f.interactive)
		}
	}

	// Run again: the identity is reused and the app already carries it.
	f.calls, f.interactive = nil, nil
	res, err = s.SignApp(context.Background(), t.TempDir())
	if err != nil || res.Changed {
		t.Fatalf("second SignApp = %+v, %v; want no change", res, err)
	}
	if f.ran("openssl") || f.ran("security import") || f.ran("security add-trusted-cert") || f.ran("codesign --force") {
		t.Fatalf("second SignApp redid work: %v %v", f.calls, f.interactive)
	}
}

func TestSignAppTrustsAnExistingUntrustedIdentity(t *testing.T) {
	f := &fakeTools{present: true}
	if _, err := f.signer().SignApp(context.Background(), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if f.ran("openssl") || f.ran("security import") {
		t.Fatalf("created a second identity: %v", f.calls)
	}
	if !f.ran("security add-trusted-cert") {
		t.Fatal("didn't trust the existing identity")
	}
}

func TestSignAppLeavesDeveloperIDAlone(t *testing.T) {
	f := &fakeTools{authority: "Developer ID Application: Someone (ABCDE12345)"}
	if _, err := f.signer().SignApp(context.Background(), t.TempDir()); !errors.Is(err, ErrDeveloperID) {
		t.Fatalf("err = %v, want ErrDeveloperID", err)
	}
	if f.ran("openssl") || f.ran("codesign --force") {
		t.Fatalf("touched a Developer ID app: %v", f.calls)
	}
}

func TestSignErrorsExplainThemselves(t *testing.T) {
	cases := map[string]string{
		"/Applications/VibeNotch.app: Operation not permitted": "App Management",
		"/Applications/VibeNotch.app: Permission denied":       "vibe-rpc notch install",
		"something odd": "codesign failed: something odd",
	}
	for stderr, want := range cases {
		f := &fakeTools{valid: true, signErr: stderr}
		err := f.signer().Sign(context.Background(), t.TempDir())
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("stderr %q: err = %v, want it to mention %q", stderr, err, want)
		}
	}
}

// TestSignWithThrowawayKeychain creates a real identity in a temporary
// keychain and signs a tiny app with it, without touching the login keychain
// or trust settings. Opt in with VIBE_RPC_KEYCHAIN_TEST=1, since it runs
// security and codesign for real.
func TestSignWithThrowawayKeychain(t *testing.T) {
	if runtime.GOOS != "darwin" || os.Getenv("VIBE_RPC_KEYCHAIN_TEST") != "1" {
		t.Skip("set VIBE_RPC_KEYCHAIN_TEST=1 on macOS to run")
	}
	dir := t.TempDir()
	kc := filepath.Join(dir, "test.keychain-db")
	security := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("/usr/bin/security", args...).CombinedOutput(); err != nil {
			t.Fatalf("security %v: %v\n%s", args, err, out)
		}
	}
	// create-keychain can add the keychain to the user's search list; put
	// the list back exactly as it was.
	before, err := exec.Command("/usr/bin/security", "list-keychains", "-d", "user").Output()
	if err != nil {
		t.Fatal(err)
	}
	security("create-keychain", "-p", "test", kc)
	t.Cleanup(func() {
		_ = exec.Command("/usr/bin/security", "delete-keychain", kc).Run()
		var list []string
		for _, l := range strings.Split(string(before), "\n") {
			if l = strings.Trim(strings.TrimSpace(l), `"`); l != "" {
				list = append(list, l)
			}
		}
		_ = exec.Command("/usr/bin/security", append([]string{"list-keychains", "-d", "user", "-s"}, list...)...).Run()
	})
	security("unlock-keychain", "-p", "test", kc)

	s := Signer{Keychain: kc}
	ctx := context.Background()
	if got := s.Identity(ctx); got != IdentityMissing {
		t.Fatalf("fresh keychain Identity = %v", got)
	}
	if _, err := s.createIdentity(ctx, dir); err != nil {
		t.Fatal(err)
	}
	// Not trusted (that would change the user's trust settings), but the
	// identity is there and codesign can use it.
	if got := s.Identity(ctx); got != IdentityUntrusted {
		t.Fatalf("after import Identity = %v, want untrusted", got)
	}

	app := filepath.Join(dir, "Test.app")
	if err := os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	bin, err := os.ReadFile("/usr/bin/true")
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(app, "Contents", "MacOS", "Test"), bin, 0o755)
	_ = os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(`<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleExecutable</key><string>Test</string><key>CFBundleIdentifier</key><string>test.vibe-rpc.sign</string></dict></plist>`), 0o644)
	if out, err := exec.Command("/usr/bin/codesign", "--force", "--sign", "-", app).CombinedOutput(); err != nil {
		t.Fatalf("ad-hoc sign: %v\n%s", err, out)
	}
	if got := s.Authority(ctx, app); got != "" {
		t.Fatalf("ad-hoc Authority = %q", got)
	}
	if err := s.Sign(ctx, app); err != nil {
		t.Fatal(err)
	}
	if got := s.Authority(ctx, app); got != CertName {
		t.Fatalf("Authority = %q, want %q", got, CertName)
	}
}
