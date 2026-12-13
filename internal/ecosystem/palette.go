package ecosystem

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// VibeNotch takes its palette from noren's style sheet (PaletteParser in
// Theme.swift): `@define-color` tokens, following `@import`s and skipping
// `@media` blocks, else `window#waybar { color }`. The rules below are the
// same ones, so doctor reports what VibeNotch actually sees.

// StyleSource is the style sheet VibeNotch reads and why that one.
type StyleSource struct {
	Path string
	// From: "noren" (its running state named it), or "file" (noren isn't
	// running, so the first of noren's and waybar's style.css that exists).
	From string
}

// FindStyle mirrors NorenProbe.run: noren's live style when it answers
// (possibly none), else ~/.config/noren/style.css, else waybar's.
func FindStyle(state *NorenState, home string) StyleSource {
	if state != nil {
		return StyleSource{Path: state.Style, From: "noren"}
	}
	for _, p := range []string{
		filepath.Join(home, ".config", "noren", "style.css"),
		filepath.Join(home, ".config", "waybar", "style.css"),
	} {
		if _, err := os.Stat(p); err == nil {
			return StyleSource{Path: p, From: "file"}
		}
	}
	return StyleSource{From: "file"}
}

// Palette is what VibeNotch would make of a style sheet.
type Palette struct {
	// Files is the sheet and every @import read, the sheet first.
	Files []string
	// Colors counts the @define-color tokens.
	Colors int
	// Foreground names where the foreground came from ("@fg",
	// "window#waybar color"); "" means VibeNotch falls back to mono.
	Foreground string
	// Problems are things VibeNotch can't read: an unreadable @import, a
	// malformed @define-color, a token it uses whose value isn't a color.
	Problems []string
}

// Usable reports whether VibeNotch gets a palette from the sheet at all.
func (p Palette) Usable() bool { return p.Foreground != "" }

var (
	reComment     = regexp.MustCompile(`/\*[\s\S]*?\*/`)
	reImport      = regexp.MustCompile(`(?i)@import\s+(?:url\()?\s*["']?([^"')]+)["']?\s*\)?\s*;`)
	reDefine      = regexp.MustCompile(`(?i)@define-color\s+([A-Za-z0-9_-]+)\s+([^;]+);`)
	reDefineStart = regexp.MustCompile(`(?i)@define-color\b`)
	reAlpha       = regexp.MustCompile(`(?i)^alpha\(\s*([^,]+?)\s*,\s*([0-9.]+)\s*\)$`)
	reRGB         = regexp.MustCompile(`(?i)^rgba?\(\s*([0-9.]+)\s*,\s*([0-9.]+)\s*,\s*([0-9.]+)\s*(?:,\s*([0-9.]+%?)\s*)?\)$`)
	reWaybar      = regexp.MustCompile(`(?i)window#waybar\s*\{([^}]*)\}`)
	reMedia       = regexp.MustCompile(`(?i)@media`)
)

// paletteTokens are the token names VibeNotch reads, each list in its order
// of preference (PaletteParser.parse).
var paletteTokens = [][]string{
	{"fg", "foreground", "text", "fg0"},
	{"fg-dim", "fg_dim", "subtext0", "subtext", "muted", "comment"},
	{"edge", "border", "outline"},
	{"veil"}, {"veil2"},
	{"accent", "primary", "active", "lavender"},
	{"on-accent", "on_accent"},
	{"green", "success", "color2"},
	{"yellow", "warning", "peach", "color3"},
	{"orange", "peach"},
	{"red", "critical", "error", "color1"},
	{"blue", "info", "sapphire", "color4"},
	{"magenta", "purple", "mauve", "color5"},
	{"pink", "flamingo", "rosewater"},
}

// ParsePalette reads a style sheet the way VibeNotch does and lists what it
// can't use. An unreadable sheet is an error.
func ParsePalette(path string) (Palette, error) {
	var p Palette
	if _, err := os.ReadFile(path); err != nil {
		return p, err
	}
	css := loadCSS(path, 0, &p)
	flat := stripMedia(css)

	defs := map[string]string{}
	starts := map[int]bool{}
	for _, m := range reDefine.FindAllStringSubmatchIndex(flat, -1) {
		starts[m[0]] = true
		name, value := flat[m[2]:m[3]], strings.TrimSpace(flat[m[4]:m[5]])
		// A value running onto the next line lost its `;`: VibeNotch (like
		// this regex) swallows everything up to the next `;` as the value.
		if strings.Contains(value, "\n") {
			p.Problems = append(p.Problems, fmt.Sprintf("malformed `@define-color %s`: missing `;` at the end of the line", name))
		}
		defs[strings.ToLower(name)] = value
	}
	p.Colors = len(defs)
	for _, m := range reDefineStart.FindAllStringIndex(flat, -1) {
		if !starts[m[0]] {
			p.Problems = append(p.Problems, fmt.Sprintf("malformed %q (expected `@define-color name value;`)", snippet(flat[m[0]:])))
		}
	}

	// A token VibeNotch would use whose value it can't read: it skips that
	// name and tries the next, or falls back to its own color.
	reported := map[string]bool{}
	for _, names := range paletteTokens {
		for _, n := range names {
			raw, ok := defs[n]
			if !ok || reported[n] {
				continue
			}
			if _, why := resolveColor(raw, defs, 0); why != "" {
				reported[n] = true
				p.Problems = append(p.Problems, fmt.Sprintf("@define-color %s %s: %s", n, raw, why))
			}
		}
	}

	for _, n := range paletteTokens[0] {
		if raw, ok := defs[n]; ok {
			if ok, _ := resolveColor(raw, defs, 0); ok {
				p.Foreground = "@" + n
				break
			}
		}
	}
	if p.Foreground == "" {
		for _, m := range reWaybar.FindAllStringSubmatch(flat, -1) {
			if v := cssDecl("color", m[1]); v != "" {
				if ok, _ := resolveColor(v, defs, 0); ok {
					p.Foreground = "window#waybar color"
				}
				break
			}
		}
	}
	if p.Foreground == "" {
		p.Problems = append(p.Problems, "no foreground: define @fg (or foreground, text, fg0) or set window#waybar { color }, else VibeNotch uses mono")
	}
	return p, nil
}

func snippet(s string) string {
	if i := strings.IndexAny(s, "\n;"); i >= 0 {
		s = s[:i]
	}
	if len(s) > 60 {
		s = s[:60] + "…"
	}
	return strings.TrimSpace(s)
}

// loadCSS is the sheet with its @imports before it, comments removed.
func loadCSS(path string, depth int, p *Palette) string {
	if depth >= 5 || contains(p.Files, path) {
		return ""
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if depth > 0 {
			p.Problems = append(p.Problems, fmt.Sprintf("@import %s: %v", path, unwrapPathErr(err)))
		}
		return ""
	}
	p.Files = append(p.Files, path)
	clean := reComment.ReplaceAllString(string(b), "")
	dir := filepath.Dir(path)
	var out strings.Builder
	for _, m := range reImport.FindAllStringSubmatch(clean, -1) {
		target := m[1]
		if !strings.HasPrefix(target, "/") {
			target = filepath.Join(dir, target)
		}
		out.WriteString(loadCSS(expandTilde(target), depth+1, p))
		out.WriteString("\n")
	}
	return out.String() + clean
}

func unwrapPathErr(err error) error {
	if pe, ok := err.(*os.PathError); ok {
		return pe.Err
	}
	return err
}

// expandTilde mirrors NSString.expandingTildeInPath for "~/…".
func expandTilde(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return home + p[1:]
		}
	}
	return p
}

// stripMedia drops @media blocks: the notch is always dark, so light
// variants don't apply.
func stripMedia(css string) string {
	s := css
	for {
		loc := reMedia.FindStringIndex(s)
		if loc == nil {
			return s
		}
		open := strings.IndexByte(s[loc[1]:], '{')
		if open < 0 {
			return s[:loc[0]]
		}
		depth, end := 0, len(s)
		for i := loc[1] + open; i < len(s); i++ {
			if s[i] == '{' {
				depth++
			}
			if s[i] == '}' {
				depth--
				if depth == 0 {
					end = i + 1
					break
				}
			}
		}
		s = s[:loc[0]] + s[end:]
	}
}

func cssDecl(prop, block string) string {
	re := regexp.MustCompile(`(?i)(?:^|[;\s])` + regexp.QuoteMeta(prop) + `\s*:\s*([^;]+);`)
	if m := re.FindStringSubmatch(block); m != nil {
		return m[1]
	}
	return ""
}

// resolveColor follows @references and alpha() down to a color VibeNotch
// can parse. why says what stopped it.
func resolveColor(raw string, defs map[string]string, depth int) (ok bool, why string) {
	v := strings.TrimSpace(raw)
	if depth >= 8 {
		return false, "references nest too deep (a cycle?)"
	}
	if ref, isRef := strings.CutPrefix(v, "@"); isRef {
		next, found := defs[strings.ToLower(ref)]
		if !found {
			return false, fmt.Sprintf("@%s isn't defined", ref)
		}
		return resolveColor(next, defs, depth+1)
	}
	if m := reAlpha.FindStringSubmatch(v); m != nil {
		if _, err := strconv.ParseFloat(m[2], 64); err == nil {
			return resolveColor(m[1], defs, depth+1)
		}
	}
	if parseCSSColor(v) {
		return true, ""
	}
	if i := strings.IndexByte(v, '('); i > 0 {
		fn := strings.ToLower(v[:i])
		return false, fmt.Sprintf("VibeNotch doesn't understand %s()", fn)
	}
	return false, "not a color VibeNotch reads (#hex, rgb(), rgba(), alpha() or a reference)"
}

// parseCSSColor mirrors CSSColor.parse: white, black, transparent, #rgb,
// #rgba, #rrggbb, #rrggbbaa, rgb() and rgba().
func parseCSSColor(raw string) bool {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "white", "black", "transparent":
		return true
	}
	if hex, ok := strings.CutPrefix(v, "#"); ok {
		for _, c := range hex {
			if !strings.ContainsRune("0123456789abcdef", c) {
				return false
			}
		}
		switch len(hex) {
		case 3, 4, 6, 8:
			return true
		}
		return false
	}
	if m := reRGB.FindStringSubmatch(v); m != nil {
		for _, x := range m[1:4] {
			if _, err := strconv.ParseFloat(x, 64); err != nil {
				return false
			}
		}
		return true
	}
	return false
}
