package theme

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Result is a parsed style sheet: its palette, and every file read for it
// (the sheet plus its imports), so a cache knows what to watch.
type Result struct {
	Palette Palette
	Files   []string
}

var (
	commentRe     = regexp.MustCompile(`(?s)/\*.*?\*/`)
	importRe      = regexp.MustCompile(`(?i)@import\s+(?:url\()?\s*["']?([^"')]+)["']?\s*\)?\s*;`)
	defineRe      = regexp.MustCompile(`(?i)@define-color\s+([A-Za-z0-9_-]+)\s+([^;]+);`)
	alphaRe       = regexp.MustCompile(`(?i)^alpha\(\s*([^,]+?)\s*,\s*([0-9.]+)\s*\)$`)
	waybarRe      = regexp.MustCompile(`(?i)window#waybar\s*\{([^}]*)\}`)
	activeButtonR = regexp.MustCompile(`(?i)#workspaces\s+button\.(?:focused|active)[^{]*\{([^}]*)\}`)
)

// maxImportDepth and maxRefDepth match VibeNotch's limits, so a sheet with
// deep or circular imports / references gives up at the same point.
const (
	maxImportDepth = 5
	maxRefDepth    = 8
)

// Parse reads a waybar / noren style sheet into a Palette, exactly as
// VibeNotch's PaletteParser does: `@define-color` tokens first (following
// `@import`s, skipping `@media` variants), then what themes without them
// still say: `window#waybar { color }` and the focused workspace button's
// background. ok is false when the sheet can't be read or names no
// foreground, since without one there is no palette to speak of.
func Parse(stylePath string) (Result, bool) {
	var files []string
	css := load(stylePath, 0, &files)
	if css == "" {
		return Result{}, false
	}
	flat := StripMedia(css)

	defs := map[string]string{}
	for _, m := range defineRe.FindAllStringSubmatch(flat, -1) {
		defs[strings.ToLower(m[1])] = strings.TrimSpace(m[2])
	}

	var color func(raw string, depth int) (Color, bool)
	color = func(raw string, depth int) (Color, bool) {
		v := strings.TrimSpace(raw)
		if v == "" || depth >= maxRefDepth {
			return Color{}, false
		}
		if ref, ok := strings.CutPrefix(v, "@"); ok {
			return color(defs[strings.ToLower(ref)], depth+1)
		}
		if m := alphaRe.FindStringSubmatch(v); m != nil {
			base, ok := color(m[1], depth+1)
			a, err := strconv.ParseFloat(m[2], 64)
			if ok && err == nil {
				return base.Opacity(a), true
			}
		}
		return ParseColor(v)
	}
	token := func(names ...string) (Color, bool) {
		for _, n := range names {
			if c, ok := color(defs[n], 0); ok {
				return c, true
			}
		}
		return Color{}, false
	}
	or := func(c Color, ok bool) func(Color) Color {
		return func(fallback Color) Color {
			if ok {
				return c
			}
			return fallback
		}
	}

	// The first window#waybar block that sets a color, and the first focused /
	// active workspace button that sets a background.
	firstDecl := func(re *regexp.Regexp, props ...string) (Color, bool) {
		for _, m := range re.FindAllStringSubmatch(flat, -1) {
			for _, p := range props {
				if v, ok := decl(p, m[1]); ok {
					return color(v, 0)
				}
			}
		}
		return Color{}, false
	}
	waybarColor, waybarOK := firstDecl(waybarRe, "color")
	activeButton, activeOK := firstDecl(activeButtonR, "background-color", "background")

	fg, ok := token("fg", "foreground", "text", "fg0")
	if !ok {
		if !waybarOK {
			return Result{}, false
		}
		fg = waybarColor
	}
	m := Mono
	yellow := or(token("yellow", "warning", "peach", "color3"))(m.Yellow)
	red := or(token("red", "critical", "error", "color1"))(m.Red)
	fgDim := or(token("fg-dim", "fg_dim", "subtext0", "subtext", "muted", "comment"))(fg.Opacity(0.62))
	accent := fg
	if c, ok := token("accent", "primary", "active", "lavender"); ok {
		accent = c
	} else if activeOK {
		accent = activeButton
	}

	p := Palette{
		Fg:       fg,
		FgDim:    fgDim,
		Faint:    fgDim.Opacity(0.7),
		Edge:     or(token("edge", "border", "outline"))(fg.Opacity(0.14)),
		Veil:     or(token("veil"))(fg.Opacity(0.07)),
		Veil2:    or(token("veil2"))(fg.Opacity(0.13)),
		Accent:   accent,
		OnAccent: or(token("on-accent", "on_accent"))(White(0.06)),
		Green:    or(token("green", "success", "color2"))(m.Green),
		Yellow:   yellow,
		Orange:   or(token("orange", "peach"))(Blend(yellow, red)),
		Red:      red,
		Blue:     or(token("blue", "info", "sapphire", "color4"))(m.Blue),
		Magenta:  or(token("magenta", "purple", "mauve", "color5"))(m.Magenta),
		Pink:     or(token("pink", "flamingo", "rosewater"))(m.Pink),
		Bg:       pageBackground(fg, token, func() (Color, bool) { return firstDecl(waybarRe, "background-color", "background") }),
		Origin:   stylePath,
	}
	return Result{Palette: p, Files: files}, true
}

// pageBackground picks the page background: the sheet's own background
// token, else the bar's background, made opaque (bars are often translucent;
// a page can't be). If that leaves too little contrast with fg (a light theme
// whose bar is dark, say), it falls back to a neutral one that suits fg.
func pageBackground(fg Color, token func(...string) (Color, bool), bar func() (Color, bool)) Color {
	bg, ok := token("bg", "background", "base", "bg0")
	if !ok {
		bg, ok = bar()
	}
	if !ok || contrast(fg, bg.Opaque()) < 3 {
		return defaultBg(fg)
	}
	return bg.Opaque()
}

func contrast(a, b Color) float64 {
	la, lb := a.Luminance()+0.05, b.Luminance()+0.05
	if la < lb {
		la, lb = lb, la
	}
	return la / lb
}

// load returns the file plus its `@import`s, imports first so later rules
// win, with comments removed.
func load(path string, depth int, files *[]string) string {
	if depth >= maxImportDepth || slices.Contains(*files, path) {
		return ""
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	*files = append(*files, path)
	clean := commentRe.ReplaceAllString(string(b), "")
	dir := filepath.Dir(path)
	var out strings.Builder
	for _, m := range importRe.FindAllStringSubmatch(clean, -1) {
		out.WriteString(load(resolve(dir, m[1]), depth+1, files))
		out.WriteString("\n")
	}
	out.WriteString(clean)
	return out.String()
}

// resolve turns an @import target into a path: absolute as is, `~/` from
// the home directory, anything else next to the importing sheet.
func resolve(dir, target string) string {
	target = strings.TrimSpace(target)
	if rest, ok := strings.CutPrefix(target, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}
	if filepath.IsAbs(target) {
		return target
	}
	return filepath.Join(dir, target)
}

// StripMedia drops `@media { … }` blocks. The notch is always dark, so a
// sheet's light (or narrow-screen) variants never apply to its palette.
func StripMedia(css string) string {
	s := css
	for {
		at := strings.Index(s, "@media")
		if at < 0 {
			return s
		}
		open := strings.IndexByte(s[at:], '{')
		if open < 0 {
			return s[:at]
		}
		end := len(s)
		depth := 0
		for i := at + open; i < len(s); i++ {
			switch s[i] {
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					end = i + 1
				}
			}
			if end != len(s) {
				break
			}
		}
		s = s[:at] + s[end:]
	}
}

// decl finds `prop: value;` in a rule body. The leading boundary keeps
// "color" from matching inside "background-color".
func decl(prop, block string) (string, bool) {
	re := regexp.MustCompile(`(?i)(?:^|[;\s])` + regexp.QuoteMeta(prop) + `\s*:\s*([^;]+);`)
	m := re.FindStringSubmatch(block)
	if m == nil {
		return "", false
	}
	return m[1], true
}
