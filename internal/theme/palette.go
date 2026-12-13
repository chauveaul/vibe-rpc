// Package theme gives the dashboard, settings and wrapped pages the same
// design tokens as VibeNotch: the built-in monochrome palette, or the
// @define-color palette of the user's noren (or waybar) style sheet when the
// notch theme is "auto". The parsing mirrors VibeNotch's Theme.swift and the
// discovery its Ecosystem.swift, so the notch and the pages always agree.
package theme

// Palette holds VibeNotch's design tokens. The names follow noren's palette
// (`@define-color fg`, `fg-dim`, `edge`, `veil`, `accent`…), so a noren style
// sheet maps onto them one to one.
type Palette struct {
	Fg       Color
	FgDim    Color
	Faint    Color
	Edge     Color
	Veil     Color
	Veil2    Color
	Accent   Color
	OnAccent Color
	Green    Color
	Yellow   Color
	Orange   Color
	Red      Color
	Blue     Color
	Magenta  Color
	Pink     Color

	// Bg is the page background. The notch has no such token (its silhouette
	// is always black, to melt into the hardware notch), but a web page needs
	// one: the sheet's own `bg` when it has one, else a near-black or
	// near-white that suits Fg.
	Bg Color

	// Origin says where the palette came from: "mono", "mono-light", or the
	// style sheet's path.
	Origin string
}

// Mono is the built-in monochrome glass: VibeNotch's NotchTheme.mono, plus
// the dashboard's long-standing near-black background.
var Mono = Palette{
	Fg:       White(0.96),
	FgDim:    White(0.66),
	Faint:    White(0.42),
	Edge:     White(1).Opacity(0.12),
	Veil:     White(1).Opacity(0.06),
	Veil2:    White(1).Opacity(0.11),
	Accent:   White(0.95),
	OnAccent: White(0.04),
	Green:    RGB(0.29, 0.87, 0.50),
	Yellow:   RGB(0.98, 0.80, 0.08),
	Orange:   RGB(0.98, 0.57, 0.24),
	Red:      RGB(0.97, 0.44, 0.44),
	Blue:     RGB(0.55, 0.68, 1.00),
	Magenta:  RGB(0.84, 0.58, 0.98),
	Pink:     RGB(0.96, 0.52, 0.72),
	Bg:       RGB(8.0/255, 9.0/255, 11.0/255),
	Origin:   "mono",
}

// MonoLight is Mono turned inside out for pages viewed in light mode: the
// same structure (ink, dimmer ink, hairline edges, faint veils, ink accent),
// with the status colors darkened enough to read on white. The notch itself
// has no light variant, so this exists only for the web pages.
var MonoLight = Palette{
	Fg:       White(0.08),
	FgDim:    White(0.36),
	Faint:    White(0.54),
	Edge:     White(0).Opacity(0.12),
	Veil:     White(0).Opacity(0.045),
	Veil2:    White(0).Opacity(0.085),
	Accent:   White(0.10),
	OnAccent: White(0.97),
	Green:    RGB(0.09, 0.56, 0.27),
	Yellow:   RGB(0.70, 0.50, 0.02),
	Orange:   RGB(0.85, 0.37, 0.05),
	Red:      RGB(0.82, 0.18, 0.18),
	Blue:     RGB(0.16, 0.38, 0.88),
	Magenta:  RGB(0.55, 0.22, 0.82),
	Pink:     RGB(0.80, 0.20, 0.47),
	Bg:       RGB(244.0/255, 245.0/255, 247.0/255),
	Origin:   "mono-light",
}

// defaultBg is the background for a sheet that names no `bg`: the mono page
// background under light text, MonoLight's under dark text.
func defaultBg(fg Color) Color {
	if fg.IsLight() {
		return Mono.Bg
	}
	return MonoLight.Bg
}
