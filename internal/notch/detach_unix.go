//go:build !windows

package notch

import (
	"os/exec"
	"syscall"
)

// detach starts VibeNotch in its own session so it outlives the command or
// daemon that launched it.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
