//go:build !windows

package daemon

import (
	"os"
	"syscall"
)

// IsAlive reports whether a process with this pid exists.
func IsAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = p.Signal(syscall.Signal(0))
	return err == nil || err == syscall.EPERM
}
