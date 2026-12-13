// Package vibenotch embeds the Linux VibeNotch app (the Python package in
// this directory), so every vibe-rpc binary carries the copy that matches
// its own version.
package vibenotch

import (
	"crypto/sha256"
	"embed"
	"io/fs"
)

// Files is the VibeNotch app: Python 3 with PyGObject and GTK 3.
// __main__.py is what `python3 <dir>` runs; it imports the vibenotch
// package next to it. The tests stay out of the binary.
//
//go:embed __main__.py vibenotch/*.py
var Files embed.FS

// Globs lists the app's files, matching the go:embed line above. Keep the
// two in step: they decide what gets extracted and what a dev checkout's
// version hash covers.
var Globs = []string{"__main__.py", "vibenotch/*.py"}

// AppFiles returns the paths of the app's files in fsys (Files, or a
// checkout's linux/vibenotch directory), sorted.
func AppFiles(fsys fs.FS) ([]string, error) {
	var out []string
	for _, g := range Globs {
		m, err := fs.Glob(fsys, g)
		if err != nil {
			return nil, err
		}
		out = append(out, m...)
	}
	return out, nil
}

// Hash fingerprints the app in fsys, so a changed module counts as a new
// version. It's nil when fsys holds no app files.
func Hash(fsys fs.FS) []byte {
	names, err := AppFiles(fsys)
	if err != nil || len(names) == 0 {
		return nil
	}
	h := sha256.New()
	for _, n := range names {
		b, err := fs.ReadFile(fsys, n)
		if err != nil {
			return nil
		}
		// The name goes in too, so moving code between files changes it.
		h.Write([]byte(n))
		h.Write([]byte{0})
		h.Write(b)
		h.Write([]byte{0})
	}
	return h.Sum(nil)
}
