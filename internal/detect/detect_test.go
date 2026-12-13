package detect

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/chauveaul/vibe-rpc/internal/config"
)

// fakeEnv points HOME at a temp dir and PATH at an empty bin dir, and clears
// the agent home overrides. It returns (home, bin).
func fakeEnv(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	bin := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PATH", bin)
	for _, k := range []string{"CODEX_HOME", "COPILOT_HOME", "JCODE_HOME"} {
		t.Setenv(k, "")
	}
	return home, bin
}

func touch(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), mode); err != nil {
		t.Fatal(err)
	}
}

// skipIfSystem skips when a machine-wide path that find() also checks exists,
// since the test can't hide it.
func skipIfSystem(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if exists(p) {
			t.Skipf("%s exists on this machine", p)
		}
	}
}

func TestHomeOverrides(t *testing.T) {
	home, _ := fakeEnv(t)
	tests := []struct {
		name, env string
		fn        func() string
		def       string
	}{
		{"CodexHome", "CODEX_HOME", CodexHome, filepath.Join(home, ".codex")},
		{"CopilotHome", "COPILOT_HOME", CopilotHome, filepath.Join(home, ".copilot")},
		{"JcodeHome", "JCODE_HOME", JcodeHome, filepath.Join(home, ".jcode")},
	}
	for _, tc := range tests {
		if got := tc.fn(); got != tc.def {
			t.Errorf("%s default = %q, want %q", tc.name, got, tc.def)
		}
		t.Setenv(tc.env, "/custom/"+tc.name)
		if got := tc.fn(); got != "/custom/"+tc.name {
			t.Errorf("%s with $%s = %q", tc.name, tc.env, got)
		}
	}
}

func TestClaudeDetection(t *testing.T) {
	t.Run("on PATH", func(t *testing.T) {
		_, bin := fakeEnv(t)
		want := filepath.Join(bin, "claude")
		touch(t, want, 0o755)
		if got := find("claude"); got != want {
			t.Fatalf("find(claude) = %q, want %q", got, want)
		}
	})
	t.Run("non-executable on PATH is ignored", func(t *testing.T) {
		_, bin := fakeEnv(t)
		touch(t, filepath.Join(bin, "claude"), 0o644)
		if got := find("claude"); got != "" {
			t.Fatalf("find(claude) = %q, want empty", got)
		}
	})
	t.Run("local install", func(t *testing.T) {
		home, _ := fakeEnv(t)
		want := filepath.Join(home, ".claude", "local", "claude")
		touch(t, want, 0o755)
		if got := find("claude"); got != want {
			t.Fatalf("find(claude) = %q, want %q", got, want)
		}
	})
	t.Run("only data dir", func(t *testing.T) {
		home, _ := fakeEnv(t)
		want := filepath.Join(home, ".claude")
		if err := os.MkdirAll(want, 0o755); err != nil {
			t.Fatal(err)
		}
		if got := find("claude"); got != want {
			t.Fatalf("find(claude) = %q, want %q", got, want)
		}
	})
	t.Run("absent", func(t *testing.T) {
		fakeEnv(t)
		if got := find("claude"); got != "" {
			t.Fatalf("find(claude) = %q, want empty", got)
		}
	})
}

func TestOpenCodeBinary(t *testing.T) {
	t.Run("on PATH", func(t *testing.T) {
		_, bin := fakeEnv(t)
		want := filepath.Join(bin, "opencode")
		touch(t, want, 0o755)
		if got := OpenCodeBinary(); got != want {
			t.Fatalf("OpenCodeBinary = %q, want %q", got, want)
		}
	})
	t.Run("home install", func(t *testing.T) {
		home, _ := fakeEnv(t)
		want := filepath.Join(home, ".opencode", "bin", "opencode")
		touch(t, want, 0o755)
		if got := OpenCodeBinary(); got != want {
			t.Fatalf("OpenCodeBinary = %q, want %q", got, want)
		}
	})
	t.Run("absent", func(t *testing.T) {
		fakeEnv(t)
		skipIfSystem(t, "/opt/homebrew/bin/opencode", "/usr/local/bin/opencode")
		if got := OpenCodeBinary(); got != "" {
			t.Fatalf("OpenCodeBinary = %q, want empty", got)
		}
	})
}

func TestCopilotBinary(t *testing.T) {
	t.Run("npm global", func(t *testing.T) {
		home, _ := fakeEnv(t)
		skipIfSystem(t, "/opt/homebrew/bin/copilot", "/usr/local/bin/copilot")
		want := filepath.Join(home, ".npm-global", "bin", "copilot")
		touch(t, want, 0o755)
		if got := CopilotBinary(); got != want {
			t.Fatalf("CopilotBinary = %q, want %q", got, want)
		}
	})
	t.Run("data dir alone does not count", func(t *testing.T) {
		home, _ := fakeEnv(t)
		skipIfSystem(t, "/opt/homebrew/bin/copilot", "/usr/local/bin/copilot")
		if err := os.MkdirAll(filepath.Join(home, ".copilot"), 0o755); err != nil {
			t.Fatal(err)
		}
		if got := CopilotBinary(); got != "" {
			t.Fatalf("CopilotBinary = %q, want empty", got)
		}
		if got := find("copilot"); got != "" {
			t.Fatalf("find(copilot) = %q, want empty", got)
		}
	})
}

func TestJcodeDetection(t *testing.T) {
	sys := []string{"/opt/homebrew/bin/jcode", "/usr/local/bin/jcode"}
	t.Run("cargo binary", func(t *testing.T) {
		home, _ := fakeEnv(t)
		want := filepath.Join(home, ".cargo", "bin", "jcode")
		touch(t, want, 0o755)
		if got := JcodeBinary(); got != want {
			t.Fatalf("JcodeBinary = %q, want %q", got, want)
		}
	})
	t.Run("JCODE_HOME build", func(t *testing.T) {
		fakeEnv(t)
		skipIfSystem(t, sys...)
		jh := t.TempDir()
		t.Setenv("JCODE_HOME", jh)
		want := filepath.Join(jh, "bin", "jcode")
		touch(t, want, 0o755)
		if got := JcodeBinary(); got != want {
			t.Fatalf("JcodeBinary = %q, want %q", got, want)
		}
	})
	t.Run("config only", func(t *testing.T) {
		home, _ := fakeEnv(t)
		skipIfSystem(t, sys...)
		want := filepath.Join(home, ".jcode", "config.toml")
		touch(t, want, 0o644)
		if got := find("jcode"); got != want {
			t.Fatalf("find(jcode) = %q, want %q", got, want)
		}
	})
	t.Run("absent", func(t *testing.T) {
		fakeEnv(t)
		skipIfSystem(t, sys...)
		if got := find("jcode"); got != "" {
			t.Fatalf("find(jcode) = %q, want empty", got)
		}
	})
}

func TestCodexDetection(t *testing.T) {
	t.Run("on PATH", func(t *testing.T) {
		_, bin := fakeEnv(t)
		want := filepath.Join(bin, "codex")
		touch(t, want, 0o755)
		if got := find("codex"); got != want {
			t.Fatalf("find(codex) = %q, want %q", got, want)
		}
	})
	t.Run("CODEX_HOME only", func(t *testing.T) {
		fakeEnv(t)
		skipIfSystem(t, "/Applications/Codex.app", "/opt/homebrew/bin/codex", "/usr/local/bin/codex")
		ch := t.TempDir()
		t.Setenv("CODEX_HOME", ch)
		if got := find("codex"); got != ch {
			t.Fatalf("find(codex) = %q, want %q", got, ch)
		}
	})
}

func TestAntigravityDetection(t *testing.T) {
	skipIfSystem(t, "/Applications/Antigravity.app")
	t.Run("agy on PATH", func(t *testing.T) {
		_, bin := fakeEnv(t)
		want := filepath.Join(bin, "agy")
		touch(t, want, 0o755)
		if got := find("antigravity"); got != want {
			t.Fatalf("find(antigravity) = %q, want %q", got, want)
		}
	})
	t.Run("cli data dir", func(t *testing.T) {
		home, _ := fakeEnv(t)
		want := filepath.Join(home, ".gemini", "antigravity-cli")
		if err := os.MkdirAll(want, 0o755); err != nil {
			t.Fatal(err)
		}
		if got := find("antigravity"); got != want {
			t.Fatalf("find(antigravity) = %q, want %q", got, want)
		}
	})
	t.Run("absent", func(t *testing.T) {
		home, _ := fakeEnv(t)
		skipIfSystem(t, filepath.Join(home, "Applications", "Antigravity.app"))
		if got := find("antigravity"); got != "" {
			t.Fatalf("find(antigravity) = %q, want empty", got)
		}
	})
}

func TestAll(t *testing.T) {
	home, bin := fakeEnv(t)
	touch(t, filepath.Join(bin, "claude"), 0o755)
	touch(t, filepath.Join(home, ".opencode", "bin", "opencode"), 0o755)

	agents := All()
	if len(agents) != len(config.Agents) {
		t.Fatalf("All returned %d agents, want %d", len(agents), len(config.Agents))
	}
	for i, a := range agents {
		if a.Key != config.Agents[i] {
			t.Errorf("agent %d key = %q, want %q", i, a.Key, config.Agents[i])
		}
		if a.Name != config.AgentName(a.Key) {
			t.Errorf("%s name = %q", a.Key, a.Name)
		}
		if a.Installed != (a.Where != "") {
			t.Errorf("%s: Installed=%v but Where=%q", a.Key, a.Installed, a.Where)
		}
		switch a.Key {
		case "claude":
			if a.Where != filepath.Join(bin, "claude") {
				t.Errorf("claude Where = %q", a.Where)
			}
		case "opencode":
			if a.Where != filepath.Join(home, ".opencode", "bin", "opencode") && !exists("/opt/homebrew/bin/opencode") {
				t.Errorf("opencode Where = %q", a.Where)
			}
		}
	}
}

func TestFirstExisting(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	touch(t, a, 0o644)
	if got := firstExisting("", filepath.Join(dir, "missing"), a); got != a {
		t.Fatalf("firstExisting = %q, want %q", got, a)
	}
	if got := firstExisting("", filepath.Join(dir, "missing")); got != "" {
		t.Fatalf("firstExisting = %q, want empty", got)
	}
}
