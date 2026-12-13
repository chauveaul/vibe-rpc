package decide

import "os"

// Windows never gets this far (peerCredSupported is false there).
func ownedByMe(os.FileInfo) bool { return false }
