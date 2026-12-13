package theme

import (
	"fmt"
	"strings"
)

// lightShadow is the shadow ink on a light page: a soft grey, since black at
// the dark theme's shadow strengths would look smudged on white.
var lightShadow = RGB(139.0/255, 145.0/255, 158.0/255)

// CSS renders a palette as the `/theme.css` style sheet: VibeNotch's tokens
// as custom properties with noren's names (`--fg`, `--fg-dim`, `--edge`…),
// plus three the web pages need and the notch doesn't: `--bg`, `--shadow`
// and `color-scheme`.
//
// light, when not nil, is used under `prefers-color-scheme: light`; the
// built-in palette has one, a noren palette is used as is (it already is
// whatever the user picked). Both get an Increase Contrast variant under
// `prefers-contrast: more`, the same adjustment VibeNotch makes.
func CSS(p Palette, light *Palette) []byte {
	var b strings.Builder
	origin := strings.ReplaceAll(p.Origin, "*/", "* /")
	fmt.Fprintf(&b, "/* vibe-rpc theme: VibeNotch's design tokens (%s). Generated; edit your noren style sheet instead. */\n", origin)
	b.WriteString(":root {\n")
	writeTokens(&b, p, "  ")
	b.WriteString("}\n")
	if light != nil {
		b.WriteString("@media (prefers-color-scheme: light) {\n  :root {\n")
		writeTokens(&b, *light, "    ")
		b.WriteString("  }\n}\n")
	}
	// Stronger edges and dim text, like NotchTheme.increasedContrast(); written
	// against var(--fg) so it follows whichever palette is active.
	b.WriteString(`@media (prefers-contrast: more) {
  :root {
    --fg-dim: color-mix(in srgb, var(--fg) 85%, transparent);
    --faint: color-mix(in srgb, var(--fg) 70%, transparent);
    --edge: color-mix(in srgb, var(--fg) 45%, transparent);
    --veil: color-mix(in srgb, var(--fg) 10%, transparent);
    --veil2: color-mix(in srgb, var(--fg) 18%, transparent);
  }
}
`)
	return []byte(b.String())
}

func writeTokens(b *strings.Builder, p Palette, indent string) {
	scheme, shadow := "dark", White(0)
	if p.Bg.IsLight() {
		scheme, shadow = "light", lightShadow
	}
	line := func(name, value string) { fmt.Fprintf(b, "%s%s: %s;\n", indent, name, value) }
	line("color-scheme", scheme)
	for _, t := range []struct {
		name string
		c    Color
	}{
		{"--fg", p.Fg},
		{"--fg-dim", p.FgDim},
		{"--faint", p.Faint},
		{"--edge", p.Edge},
		{"--veil", p.Veil},
		{"--veil2", p.Veil2},
		{"--accent", p.Accent},
		{"--on-accent", p.OnAccent},
		{"--green", p.Green},
		{"--yellow", p.Yellow},
		{"--orange", p.Orange},
		{"--red", p.Red},
		{"--blue", p.Blue},
		{"--magenta", p.Magenta},
		{"--pink", p.Pink},
		{"--bg", p.Bg},
		{"--shadow", shadow},
	} {
		line(t.name, t.c.CSS())
	}
}
