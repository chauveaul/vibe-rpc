package theme

import (
	"fmt"
	"hash/fnv"
	"os"
	"sync"
	"time"
)

// Sheet is a generated style sheet and its ETag.
type Sheet struct {
	CSS  []byte
	ETag string
}

func newSheet(css []byte) Sheet {
	h := fnv.New64a()
	_, _ = h.Write(css)
	return Sheet{CSS: css, ETag: fmt.Sprintf(`"%016x"`, h.Sum64())}
}

// MonoSheet is the built-in palette, with its light variant.
var MonoSheet = newSheet(CSS(Mono, &MonoLight))

// Source builds `/theme.css` and keeps it until something changes. Finding
// the sheet (which may ask noren's socket) happens at most once per Every;
// the files the palette came from are stat'ed on every call, so an edit to
// the style sheet or one of its imports shows on the next page load.
type Source struct {
	// Find locates the style sheet; StylePath unless a test swaps it.
	Find func() string
	// Every is how long a found path is trusted before looking again.
	Every time.Duration
	// Now is the clock; time.Now unless a test swaps it.
	Now func() time.Time

	mu      sync.Mutex
	primed  bool
	checked time.Time
	style   string
	stamps  map[string]time.Time
	sheet   *Sheet // nil when the sheet is missing or has no palette
}

// NewSource returns a Source that finds the sheet the way VibeNotch does and
// looks again every three seconds, VibeNotch's own polling interval.
func NewSource() *Source {
	return &Source{Find: StylePath, Every: 3 * time.Second, Now: time.Now}
}

// Sheet returns the style sheet for a notch theme (config `notch.theme`):
// "mono" is always the built-in palette; "auto" is the noren palette when a
// style sheet is found and parses, else the built-in one too.
func (s *Source) Sheet(mode string) Sheet {
	if mode == "mono" {
		return MonoSheet
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.Now()
	changed := !s.primed
	if !s.primed || now.Sub(s.checked) >= s.Every {
		s.checked = now
		if style := s.Find(); style != s.style {
			s.style = style
			changed = true
		}
	}
	if !changed {
		for path, stamp := range s.stamps {
			if !mtime(path).Equal(stamp) {
				changed = true
				break
			}
		}
	}
	if changed {
		s.primed = true
		s.reparse()
	}
	if s.sheet == nil {
		return MonoSheet
	}
	return *s.sheet
}

// reparse reads s.style afresh and records the mtimes of what it read. A
// sheet that doesn't parse is still watched, so fixing it takes effect.
func (s *Source) reparse() {
	s.sheet = nil
	var watched []string
	if s.style != "" {
		watched = []string{s.style}
		if res, ok := Parse(s.style); ok {
			sh := newSheet(CSS(res.Palette, nil))
			s.sheet = &sh
			watched = res.Files
		}
	}
	s.stamps = make(map[string]time.Time, len(watched))
	for _, p := range watched {
		s.stamps[p] = mtime(p)
	}
}

// mtime is the file's modification time; zero when it doesn't exist, so a
// file appearing or vanishing counts as a change too.
func mtime(path string) time.Time {
	fi, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return fi.ModTime()
}
