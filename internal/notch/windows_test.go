package notch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/paths"
)

// The Windows tray is the vibe-rpc binary itself, so its version must change
// whenever the file does: that's what makes the daemon relaunch it.
func TestWindowsAppVersionFollowsTheBinary(t *testing.T) {
	if windowsAppVersion("") != "" || windowsAppVersion(filepath.Join(t.TempDir(), "missing.exe")) != "" {
		t.Fatal("no binary should mean no version")
	}
	exe := filepath.Join(t.TempDir(), "vibe-rpc.exe")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	v1 := windowsAppVersion(exe)
	if !strings.HasPrefix(v1, paths.Version+"+") {
		t.Fatalf("version %q doesn't start with %q", v1, paths.Version)
	}
	if err := os.WriteFile(exe, []byte("upgraded"), 0o755); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	_ = os.Chtimes(exe, later, later)
	if v2 := windowsAppVersion(exe); v2 == v1 {
		t.Fatalf("version didn't change after the binary did: %q", v2)
	}
}

func TestLaunchWindowsNeedsTheBinary(t *testing.T) {
	if _, err := launchWindows(""); err == nil {
		t.Fatal("launching the tray without a binary should fail")
	}
}
