package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJcodeHooksInstallPreserveAndUninstall(t *testing.T) {
	home := t.TempDir()
	t.Setenv("JCODE_HOME", home)

	// 1. Fresh install creates config.toml with [hooks].
	changed, err := InstallJcodeHooks("/opt/homebrew/bin/vibe-rpc")
	if err != nil || !changed {
		t.Fatalf("first install = (%v, %v)", changed, err)
	}
	if !JcodeHooksInstalled() {
		t.Fatal("expected JcodeHooksInstalled() == true")
	}

	// 2. Second install with same path is a no-op.
	if changed, err := InstallJcodeHooks("/opt/homebrew/bin/vibe-rpc"); err != nil || changed {
		t.Fatalf("repeat install = (%v, %v), want (false, nil)", changed, err)
	}

	// 3. Updating binary path updates entries in place without duplicating.
	if changed, err := InstallJcodeHooks("/Users/me/My Tools/vibe-rpc"); err != nil || !changed {
		t.Fatalf("repoint install = (%v, %v)", changed, err)
	}
	b, _ := os.ReadFile(JcodeConfigPath())
	text := string(b)
	if strings.Contains(text, "/opt/homebrew/bin/vibe-rpc") {
		t.Fatalf("old binary path still present:\n%s", text)
	}
	if !strings.Contains(text, `\"/Users/me/My Tools/vibe-rpc\" hook PreToolUse --source jcode`) {
		t.Fatalf("quoted path missing:\n%s", text)
	}

	// 4. Uninstall on a vibe-rpc-only config leaves empty file cleanly.
	if removed, err := UninstallJcodeHooks(); err != nil || !removed {
		t.Fatalf("uninstall = (%v, %v)", removed, err)
	}
	if JcodeHooksInstalled() {
		t.Fatal("expected JcodeHooksInstalled() == false after uninstall")
	}
}

func TestJcodeHooksPreservesExistingConfigAndUserHooks(t *testing.T) {
	home := t.TempDir()
	t.Setenv("JCODE_HOME", home)

	initial := `# My jcode config
[provider]
default_model = "claude-sonnet-4-6"

[hooks]
# Keep my notifier!
turn_end = "notify-send 'done'"
pre_tool = [
  "/usr/local/bin/my-gate",
  "other-gate --strict",
]
pre_tool_timeout_ms = 8000

[ambient]
enabled = false
`
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	changed, err := InstallJcodeHooks("/usr/local/bin/vibe-rpc")
	if err != nil || !changed {
		t.Fatalf("install = (%v, %v)", changed, err)
	}
	afterInstall, _ := os.ReadFile(JcodeConfigPath())
	s := string(afterInstall)

	// Other sections and comments survive untouched.
	for _, want := range []string{
		"# My jcode config",
		`default_model = "claude-sonnet-4-6"`,
		"# Keep my notifier!",
		"pre_tool_timeout_ms = 8000",
		"[ambient]",
		"enabled = false",
		`turn_end = ["notify-send 'done'", "/usr/local/bin/vibe-rpc hook Stop --source jcode"]`,
		`pre_tool = ["/usr/local/bin/my-gate", "other-gate --strict", "/usr/local/bin/vibe-rpc hook PreToolUse --source jcode"]`,
		`session_start = "/usr/local/bin/vibe-rpc hook SessionStart --source jcode"`,
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in:\n%s", want, s)
		}
	}

	// Re-installing is idempotent.
	if changed, err := InstallJcodeHooks("/usr/local/bin/vibe-rpc"); err != nil || changed {
		t.Fatalf("second install = (%v, %v), want (false, nil)", changed, err)
	}

	// Uninstall removes only vibe-rpc entries and restores user hooks.
	if removed, err := UninstallJcodeHooks(); err != nil || !removed {
		t.Fatalf("uninstall = (%v, %v)", removed, err)
	}
	afterUninstall, _ := os.ReadFile(JcodeConfigPath())
	u := string(afterUninstall)
	if strings.Contains(u, "vibe-rpc") {
		t.Fatalf("vibe-rpc still present after uninstall:\n%s", u)
	}
	for _, want := range []string{
		`turn_end = "notify-send 'done'"`,
		`pre_tool = ["/usr/local/bin/my-gate", "other-gate --strict"]`,
		"pre_tool_timeout_ms = 8000",
		"[ambient]",
	} {
		if !strings.Contains(u, want) {
			t.Fatalf("user config lost %q after uninstall:\n%s", want, u)
		}
	}
}
