package theme

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Color is an sRGB color with straight (not premultiplied) alpha, every
// channel from 0 to 1, like SwiftUI's Color(.sRGB, red:green:blue:opacity:).
type Color struct {
	R, G, B, A float64
}

// White is a grey of the given lightness, like SwiftUI's Color(white:).
func White(w float64) Color { return Color{w, w, w, 1} }

// RGB is an opaque color from 0–1 channels.
func RGB(r, g, b float64) Color { return Color{r, g, b, 1} }

// Opacity multiplies the alpha, like SwiftUI's Color.opacity: a color that is
// already translucent gets more so.
func (c Color) Opacity(a float64) Color {
	c.A *= a
	return c
}

// Opaque drops the alpha.
func (c Color) Opaque() Color {
	c.A = 1
	return c
}

// Blend is the plain average of two colors' RGB, fully opaque. VibeNotch uses
// it for the orange between a palette's yellow and red.
func Blend(a, b Color) Color {
	return Color{(a.R + b.R) / 2, (a.G + b.G) / 2, (a.B + b.B) / 2, 1}
}

// Luminance is the WCAG relative luminance, ignoring alpha.
func (c Color) Luminance() float64 {
	lin := func(v float64) float64 {
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

// IsLight reports whether text in this color reads as dark-on-light.
func (c Color) IsLight() bool { return c.Luminance() > 0.35 }

// CSS writes the color as #rrggbb when opaque, else rgba().
func (c Color) CSS() string {
	r, g, b := byteOf(c.R), byteOf(c.G), byteOf(c.B)
	if c.A >= 0.9995 {
		return fmt.Sprintf("#%02x%02x%02x", r, g, b)
	}
	a := strconv.FormatFloat(math.Round(clamp01(c.A)*1000)/1000, 'f', -1, 64)
	return fmt.Sprintf("rgba(%d, %d, %d, %s)", r, g, b, a)
}

func byteOf(v float64) int { return int(math.Round(clamp01(v) * 255)) }

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

var rgbaRe = regexp.MustCompile(`(?i)^rgba?\(\s*([0-9.]+)\s*,\s*([0-9.]+)\s*,\s*([0-9.]+)\s*(?:,\s*([0-9.]+%?)\s*)?\)$`)

// ParseColor reads the CSS colors a GTK / waybar style sheet uses for its
// palette: a few names, #rgb, #rgba, #rrggbb, #rrggbbaa, rgb() and rgba().
// It mirrors VibeNotch's CSSColor.parse, so both read a sheet the same way.
func ParseColor(raw string) (Color, bool) {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "white":
		return White(1), true
	case "black":
		return White(0), true
	case "transparent":
		return Color{}, true
	}
	if hex, ok := strings.CutPrefix(v, "#"); ok {
		for _, ch := range hex {
			if !strings.ContainsRune("0123456789abcdef", ch) {
				return Color{}, false
			}
		}
		var full string
		switch len(hex) {
		case 3, 4:
			var b strings.Builder
			for _, ch := range hex {
				b.WriteRune(ch)
				b.WriteRune(ch)
			}
			full = b.String()
		case 6, 8:
			full = hex
		default:
			return Color{}, false
		}
		n, err := strconv.ParseUint(full, 16, 64)
		if err != nil {
			return Color{}, false
		}
		hasAlpha := len(full) == 8
		shift := func(s uint) float64 { return float64((n>>s)&0xff) / 255 }
		if hasAlpha {
			return Color{shift(24), shift(16), shift(8), shift(0)}, true
		}
		return Color{shift(16), shift(8), shift(0), 1}, true
	}
	if m := rgbaRe.FindStringSubmatch(v); m != nil {
		r, err1 := strconv.ParseFloat(m[1], 64)
		g, err2 := strconv.ParseFloat(m[2], 64)
		b, err3 := strconv.ParseFloat(m[3], 64)
		if err1 != nil || err2 != nil || err3 != nil {
			return Color{}, false
		}
		a := 1.0
		if m[4] != "" {
			if pct, ok := strings.CutSuffix(m[4], "%"); ok {
				a = 1
				if p, err := strconv.ParseFloat(pct, 64); err == nil {
					a = p / 100
				}
			} else if f, err := strconv.ParseFloat(m[4], 64); err == nil {
				a = f
			}
		}
		return Color{r / 255, g / 255, b / 255, a}, true
	}
	return Color{}, false
}
