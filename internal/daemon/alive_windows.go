//go:build windows

package daemon

import "golang.org/x/sys/windows"

// stillActive is the exit code GetExitCodeProcess reports for a process
// that hasn't exited (STILL_ACTIVE).
const stillActive = 259

// IsAlive reports whether a process with this pid exists. Windows has no
// signal 0 to probe with (os.Process.Signal only supports Kill there), so
// it opens the process and asks whether it has exited.
func IsAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		// Someone else's or an elevated process: it exists, we just can't look.
		return err == windows.ERROR_ACCESS_DENIED
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == stillActive
}
