//go:build !windows

package notch

import (
	"os"
	"syscall"
)

// ownedByMe reports whether the file belongs to the current user, so actions
// never go to a socket someone else planted.
func ownedByMe(fi os.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid()
}
