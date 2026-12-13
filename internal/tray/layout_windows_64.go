//go:build windows && (amd64 || arm64)

package tray

import "unsafe"

// Compile-time checks that the Win32 structs match the Windows SDK's 64-bit
// layout (sizeof NOTIFYICONDATAW is 976, WNDCLASSEXW 80, MSG 48), since a
// mismatch would only show up as a missing icon on someone's PC.
var (
	_ [976 - unsafe.Sizeof(notifyIconData{})]byte
	_ [unsafe.Sizeof(notifyIconData{}) - 976]byte
	_ [80 - unsafe.Sizeof(wndClassEx{})]byte
	_ [unsafe.Sizeof(wndClassEx{}) - 80]byte
	_ [48 - unsafe.Sizeof(winMsg{})]byte
	_ [unsafe.Sizeof(winMsg{}) - 48]byte
)
