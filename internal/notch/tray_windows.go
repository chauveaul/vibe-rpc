//go:build windows

package notch

import (
	"os"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                       = windows.NewLazySystemDLL("user32.dll")
	procFindWindowW              = user32.NewProc("FindWindowW")
	procPostMessageW             = user32.NewProc("PostMessageW")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
)

// trayWindow returns the tray's hidden window in this session, or 0.
func trayWindow() uintptr {
	cls, err := windows.UTF16PtrFromString(TrayWindowClass)
	if err != nil {
		return 0
	}
	h, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(cls)), 0)
	return h
}

func trayRunning() bool { return trayWindow() != 0 }

// quitTray asks the tray to close its window, which removes its icon and
// exits. Killing it outright would leave a dead icon in the notification
// area until the mouse passes over it, so that's only the fallback for a
// tray that doesn't answer within a few seconds.
func quitTray() {
	h := trayWindow()
	if h == 0 {
		return
	}
	const wmClose = 0x0010
	_, _, _ = procPostMessageW.Call(h, wmClose, 0, 0)
	for i := 0; i < 30; i++ {
		time.Sleep(100 * time.Millisecond)
		if trayWindow() == 0 {
			return
		}
	}
	var pid uint32
	_, _, _ = procGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 || int(pid) == os.Getpid() {
		return
	}
	if p, err := os.FindProcess(int(pid)); err == nil {
		_ = p.Kill()
	}
}
