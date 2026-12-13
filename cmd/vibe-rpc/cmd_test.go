package main

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/notch"
	"github.com/chauveaul/vibe-rpc/internal/pause"
)

// isolate points config, state and data at a temp dir, so a command under
// test can never read or change the user's real setup.
func isolate(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("VIBE_RPC_CONFIG", filepath.Join(dir, "config.json"))
	t.Setenv("VIBE_RPC_STATE_DIR", filepath.Join(dir, "state"))
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(dir, "data"))
	t.Setenv("VIBE_RPC_PRIVATE_LIST", filepath.Join(dir, "private.json"))
	return dir
}

// execute runs cmd with args and returns its error. Commands print with
// fmt.Print*, so stdout goes to /dev/null meanwhile to keep test output clean.
func execute(t *testing.T, cmd *cobra.Command, args ...string) error {
	t.Helper()
	devNull, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer devNull.Close()
	stdout := os.Stdout
	os.Stdout = devNull
	defer func() { os.Stdout = stdout }()
	cmd.SetArgs(args)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	return cmd.Execute()
}

// wantErr fails unless err is non-nil and mentions substr.
func wantErr(t *testing.T, err error, substr string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), substr) {
		t.Fatalf("error = %v, want one mentioning %q", err, substr)
	}
}

func TestFlagDefaults(t *testing.T) {
	root := newRootCmd()
	cases := []struct {
		cmd, flag, def string
	}{
		{"projects", "limit", "15"},
		{"logs", "lines", "40"},
		{"recap", "md", "true"},
		{"recap", "json", "false"},
		{"statcards", "metric", "hours"},
		{"statcards", "scale", "2"},
		{"statcards", "png", "false"},
		{"statusline", "format", "text"},
		{"statusline", "template", ""},
		{"statusline", "watch", "false"},
		{"serve", "port", "0"},
		{"serve", "no-open", "false"},
		{"settings", "port", "0"},
		{"wrapped", "port", "0"},
		{"mobile", "port", "0"},
		{"mobile", "host", ""},
		{"readme-sync", "cards", "[]"},
		{"readme-sync", "interval", "0"},
		{"setup", "agents", ""},
		{"hook", "source", ""},
		{"upgrade", "check", "false"},
	}
	for _, c := range cases {
		cmd, _, err := root.Find([]string{c.cmd})
		if err != nil || cmd.Name() != c.cmd {
			t.Fatalf("command %q not registered (%v)", c.cmd, err)
		}
		f := cmd.Flags().Lookup(c.flag)
		if f == nil {
			t.Errorf("%s: no --%s flag", c.cmd, c.flag)
			continue
		}
		if f.DefValue != c.def {
			t.Errorf("%s --%s default = %q, want %q", c.cmd, c.flag, f.DefValue, c.def)
		}
	}
	if f := newLogsCmd().Flags().ShorthandLookup("n"); f == nil || f.Name != "lines" {
		t.Errorf("logs -n should be short for --lines, got %v", f)
	}
}

// Every command the root help groups list must exist, and every visible
// top-level command must be in a group, or it would be missing from
// `vibe-rpc --help`.
func TestRootHelpCoversCommands(t *testing.T) {
	root := newRootCmd()
	grouped := map[string]bool{}
	for _, g := range helpGroups {
		for _, n := range g.commands {
			grouped[n] = true
			if c, _, err := root.Find([]string{n}); err != nil || c.Name() != n {
				t.Errorf("help group %q lists %q, which is not registered", g.title, n)
			}
		}
	}
	for _, c := range root.Commands() {
		if !c.Hidden && c.Name() != "help" && !grouped[c.Name()] {
			t.Errorf("command %q is not in any helpGroups entry", c.Name())
		}
	}
}

func TestStatuslineFormatValidation(t *testing.T) {
	isolate(t)
	wantErr(t, execute(t, newStatuslineCmd(), "--format", "json"), "--format must be text or waybar")
	wantErr(t, execute(t, newStatuslineCmd(), "--watch"), "--watch needs --format waybar")
	wantErr(t, execute(t, newStatuslineCmd(), "--format", "text", "--watch"), "--watch needs --format waybar")
}

func TestNotchArgs(t *testing.T) {
	if !notch.Supported() {
		t.Skip("VibeNotch is macOS and Linux only")
	}
	dir := isolate(t)
	if got := newNotchCmd().ValidArgs; !slices.Equal(got, []string{"on", "off", "install", "sign", "move"}) {
		t.Errorf("ValidArgs = %v", got)
	}

	wantErr(t, execute(t, newNotchCmd(), "move", "left", "0.5", "extra"), "accepts at most 3 arg(s)")
	wantErr(t, execute(t, newNotchCmd(), "sideways"), "use `vibe-rpc notch on`")
	wantErr(t, execute(t, newNotchCmd(), "on", "off"), "use `vibe-rpc notch on`")
	wantErr(t, execute(t, newNotchCmd(), "sign", "now"), "use `vibe-rpc notch on`")
	wantErr(t, execute(t, newNotchCmd(), "move"), "notch move <top|bottom|left|right>")
	wantErr(t, execute(t, newNotchCmd(), "move", "diagonal"), "notch move <top|bottom|left|right>")
	wantErr(t, execute(t, newNotchCmd(), "move", "left", "2"), "offset must be a number from 0 to 1")
	wantErr(t, execute(t, newNotchCmd(), "move", "left", "half"), "offset must be a number from 0 to 1")
	if _, err := os.Stat(filepath.Join(dir, "config.json")); !os.IsNotExist(err) {
		t.Fatalf("rejected arguments must not write the config (stat: %v)", err)
	}

	if err := execute(t, newNotchCmd(), "move", "bottom", "0.25"); err != nil {
		t.Fatal(err)
	}
	n := config.Load().Notch
	if n.Edge != "bottom" || n.Offset == nil || *n.Offset != 0.25 {
		t.Fatalf("notch move saved edge %q offset %v, want bottom 0.25", n.Edge, n.Offset)
	}
}

func TestPauseArgs(t *testing.T) {
	isolate(t)
	wantErr(t, execute(t, newPauseCmd(), "soon"), `invalid duration "soon"`)
	if !pause.Until("").IsZero() {
		t.Fatal("a rejected duration must not pause")
	}

	if err := execute(t, newPauseCmd(), "30m"); err != nil {
		t.Fatal(err)
	}
	if left := time.Until(pause.Until("")); left < 29*time.Minute || left > 30*time.Minute {
		t.Fatalf("pause 30m left %v remaining", left)
	}
	if err := execute(t, newPauseCmd(), "status"); err != nil {
		t.Fatal(err)
	}

	// The resume alias is only told apart through the parent, so go via root.
	if err := execute(t, newRootCmd(), "resume"); err != nil {
		t.Fatal(err)
	}
	if !pause.Until("").IsZero() {
		t.Fatal("resume should clear the pause")
	}
}

func TestArgumentValidation(t *testing.T) {
	isolate(t)
	cases := []struct {
		name string
		cmd  *cobra.Command
		args []string
		want string
	}{
		{"backfill needs a dir", newBackfillCmd(), nil, "accepts 1 arg(s)"},
		{"backfill takes one dir", newBackfillCmd(), []string{"a", "b"}, "accepts 1 arg(s)"},
		{"hook takes one event", newHookCmd(), []string{"a", "b"}, "accepts at most 1 arg(s)"},
		{"mobile takes one subcommand", newMobileCmd(), []string{"pair", "now"}, "accepts at most 1 arg(s)"},
		{"mobile rejects unknown", newMobileCmd(), []string{"bogus"}, `unknown mobile subcommand "bogus"`},
		{"readme-sync rejects unknown", newReadmeSyncCmd(), []string{"bogus"}, `unknown readme-sync subcommand "bogus"`},
		{"readme-sync takes two args", newReadmeSyncCmd(), []string{"setup", "a/b", "c"}, "accepts at most 2 arg(s)"},
		{"assets export takes one dir", newRootCmd(), []string{"assets", "export", "a", "b"}, "accepts at most 1 arg(s)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			wantErr(t, execute(t, c.cmd, c.args...), c.want)
		})
	}
}

func TestNotchControlNotRunning(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("hotkey actions drive the macOS (and later Linux) VibeNotch")
	}
	isolate(t)
	orig := notchProcessRunning
	defer func() { notchProcessRunning = orig }()
	notchProcessRunning = func() bool { return false }
	for _, action := range []string{"toggle", "jump"} {
		wantErr(t, execute(t, newNotchCmd(), action), "VibeNotch isn't running")
	}
	notchProcessRunning = func() bool { return true }
	want := "too old for hotkey actions"
	if runtime.GOOS == "linux" {
		want = "doesn't take hotkey actions yet"
	}
	wantErr(t, execute(t, newNotchCmd(), "jump"), want)
	wantErr(t, execute(t, newNotchCmd(), "jump", "now"), "unknown command")
}
