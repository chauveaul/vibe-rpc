package notch

import "os"

// ownedByMe: VibeNotch doesn't run on Windows, so there's never a socket.
func ownedByMe(os.FileInfo) bool { return false }
