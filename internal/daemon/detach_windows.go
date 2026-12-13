//go:build windows

package daemon

import (
	"os/exec"
	"syscall"
)

// Process creation flags (winbase.h).
const (
	createNewProcessGroup = 0x00000200
	createNoWindow        = 0x08000000
)

// detachCmd starts the daemon in its own process group without a console
// window, so it neither shows one nor dies with the terminal or agent hook
// that started it. Commands it runs share its hidden console instead of
// flashing their own.
func detachCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: createNewProcessGroup | createNoWindow,
		HideWindow:    true,
	}
}
