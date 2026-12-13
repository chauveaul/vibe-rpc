package notch

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/chauveaul/vibe-rpc/internal/paths"
)

// On Windows, VibeNotch is a tray icon with toast notifications that this
// binary runs itself (`vibe-rpc notch-tray`, see internal/tray), so there's
// nothing to install and it always matches the vibe-rpc version.

func launchWindows(exe string) (string, error) {
	if exe == "" {
		return "", errors.New("couldn't find the vibe-rpc binary to run the tray icon from")
	}
	if err := startApp(exec.Command(exe, TrayCommand)); err != nil {
		return exe, err
	}
	recordLaunch(exe, windowsAppVersion(exe))
	return exe, nil
}

// windowsAppVersion identifies the binary the tray would run now: the
// vibe-rpc version plus the file's size and modification time, so an upgrade
// (which swaps the file while the old tray keeps running from the renamed
// copy) or a new dev build relaunches it.
func windowsAppVersion(exe string) string {
	if exe == "" {
		return ""
	}
	fi, err := os.Stat(exe)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%s+%x.%x", paths.Version, fi.Size(), fi.ModTime().Unix())
}
