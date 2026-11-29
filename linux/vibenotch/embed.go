// Package vibenotch embeds the Linux VibeNotch app (vibenotch.py), so every
// vibe-rpc binary carries the copy that matches its own version.
package vibenotch

import _ "embed"

// Script is the VibeNotch app: Python 3 with PyGObject and GTK 3.
//
//go:embed vibenotch.py
var Script []byte
