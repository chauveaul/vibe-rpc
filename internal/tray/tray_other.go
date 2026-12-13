//go:build !windows

package tray

import "errors"

// Run is Windows only: macOS and Linux have their own VibeNotch apps.
func Run() error {
	return errors.New("the tray icon is for Windows; use `vibe-rpc notch` for VibeNotch on macOS and Linux")
}
