//go:build !windows

package notch

func trayRunning() bool { return false }

func quitTray() {}
