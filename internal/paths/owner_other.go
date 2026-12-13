//go:build !unix

package paths

import "os"

// ownedByMe: on Windows the temp and profile folders are already per-user
// (ACLs, not Unix owners), so there is nothing to check.
func ownedByMe(os.FileInfo) bool { return true }
