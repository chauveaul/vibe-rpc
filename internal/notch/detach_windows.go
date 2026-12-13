package notch

import (
	"os/exec"
	"syscall"
)

// Process creation flags (winbase.h).
const (
	createNewProcessGroup = 0x00000200
	createNoWindow        = 0x08000000
)

// detach starts the tray in its own process group, so Ctrl+C in the terminal
// that ran `vibe-rpc notch` doesn't stop it, and without a console window.
// The hidden console it gets instead is shared with the commands it runs
// (git, the menu's `vibe-rpc pause`…), so those don't flash windows either.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: createNewProcessGroup | createNoWindow,
		HideWindow:    true,
	}
}
