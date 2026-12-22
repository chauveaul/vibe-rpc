package main

import (
	"os"
	"testing"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/mobiletls"
	"github.com/chauveaul/vibe-rpc/internal/paths"
)

func TestPairMobileKeepsAnEncryptedPairing(t *testing.T) {
	isolate(t)
	first, err := pairMobile(0)
	if err != nil {
		t.Fatal(err)
	}
	if first.cfg.Token == "" || first.id.Fingerprint == "" || first.revoked {
		t.Fatalf("first pairing = %+v", first)
	}
	// Pairing a second phone must not unpair the first.
	second, err := pairMobile(5555)
	if err != nil {
		t.Fatal(err)
	}
	if second.cfg.Token != first.cfg.Token || second.id.Fingerprint != first.id.Fingerprint || second.revoked {
		t.Error("pairing again replaced the token or certificate")
	}
	if got := config.Load().Mobile; !got.Enabled || got.Port != 5555 || got.Token != first.cfg.Token {
		t.Errorf("saved config = %+v", got)
	}
}

// A token with no certificate was used over plain HTTP, so it can't be kept.
func TestPairMobileReplacesAPlainHTTPToken(t *testing.T) {
	isolate(t)
	const old = "token-that-crossed-the-network"
	base := config.Load()
	edited := base.Clone()
	edited.Mobile.Enabled, edited.Mobile.Token = true, old
	if _, err := config.SaveDiff(paths.ConfigPath(), base, edited); err != nil {
		t.Fatal(err)
	}
	p, err := pairMobile(0)
	if err != nil {
		t.Fatal(err)
	}
	if p.cfg.Token == old || config.Load().Mobile.Token != p.cfg.Token || !p.revoked {
		t.Errorf("the old token survived: %+v", p)
	}
}

// If the new token can't be saved, no certificate may be left behind: the next
// run would take the old token for an encrypted one.
func TestPairMobileLeavesNoCertificateWhenSavingFails(t *testing.T) {
	isolate(t)
	if err := os.WriteFile(paths.ConfigPath(), []byte("{ not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := pairMobile(0); err == nil {
		t.Fatal("want an error for a broken config file")
	}
	if _, err := mobiletls.Load(); !mobiletls.NeedsNew(err) {
		t.Errorf("certificate after a failed pairing: %v", err)
	}
}

func TestRotateTokenReplacesTokenAndCertificate(t *testing.T) {
	isolate(t)
	before, err := pairMobile(0)
	if err != nil {
		t.Fatal(err)
	}
	if err := execute(t, newMobileCmd(), "rotate-token"); err != nil {
		t.Fatal(err)
	}
	id, err := mobiletls.Load()
	if err != nil {
		t.Fatal(err)
	}
	if config.Load().Mobile.Token == before.cfg.Token || id.Fingerprint == before.id.Fingerprint {
		t.Error("rotate-token kept the old token or certificate")
	}
}
