package tray

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"math"
)

// Status colours, the same as the Linux panel's palette.
var stateColors = map[State]color.NRGBA{
	Working: {0x4a, 0xde, 0x80, 0xff}, // green
	Waiting: {0xfa, 0xcc, 0x15, 0xff}, // amber
	Idle:    {0x9a, 0x9a, 0xa0, 0xff}, // grey
	Paused:  {0x9a, 0x9a, 0xa0, 0xff},
}

// IconDIB returns the tray icon for a state at n×n pixels, in the format of
// an icon resource (a 32-bit BITMAPINFOHEADER image followed by its AND
// mask), which CreateIconFromResourceEx turns into an icon handle. It's drawn
// at the exact size the taskbar asks for, so it stays sharp at any scaling.
func IconDIB(s State, n int) []byte {
	img := renderIcon(s, n)
	maskStride := ((n + 31) / 32) * 4 // 1 bit per pixel, rows padded to 32 bits
	var out bytes.Buffer
	le := binary.LittleEndian
	// BITMAPINFOHEADER. The height counts the colour image and the mask.
	_ = binary.Write(&out, le, struct {
		Size                         uint32
		Width, Height                int32
		Planes, BitCount             uint16
		Compression, SizeImage       uint32
		XPelsPerMeter, YPelsPerMeter int32
		ClrUsed, ClrImportant        uint32
	}{Size: 40, Width: int32(n), Height: int32(2 * n), Planes: 1, BitCount: 32, SizeImage: uint32(n * n * 4)}) //nolint:gosec // G115: n is a tray icon size, a few dozen pixels
	// Colour rows bottom-up, BGRA with straight alpha.
	for y := n - 1; y >= 0; y-- {
		for x := 0; x < n; x++ {
			c := img.NRGBAAt(x, y)
			out.Write([]byte{c.B, c.G, c.R, c.A})
		}
	}
	// An all-zero AND mask: transparency comes from the alpha channel.
	out.Write(make([]byte, maskStride*n))
	return out.Bytes()
}

// renderIcon draws one size, antialiased by sampling each pixel 4×4 times.
func renderIcon(s State, n int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	fill, ok := stateColors[s]
	if !ok {
		fill = stateColors[Idle]
	}
	ring := color.NRGBA{0x1c, 0x1c, 0x1e, 0xff}
	c := float64(n) / 2
	outer := c - 0.5
	inner := outer - math.Max(1, float64(n)/12)
	// Pause bars: two rounded-off rectangles in the middle of the dot.
	barW, barH, gap := float64(n)*0.14, float64(n)*0.42, float64(n)*0.12
	inBar := func(x, y float64) bool {
		if s != Paused || math.Abs(y-c) > barH/2 {
			return false
		}
		dx := math.Abs(x - c)
		return dx >= gap/2 && dx <= gap/2+barW
	}
	const ss = 4
	for py := 0; py < n; py++ {
		for px := 0; px < n; px++ {
			var r, g, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := float64(px) + (float64(sx)+0.5)/ss
					y := float64(py) + (float64(sy)+0.5)/ss
					d := math.Hypot(x-c, y-c)
					var col color.NRGBA
					switch {
					case d > outer:
						continue
					case d > inner || inBar(x, y):
						col = ring
					default:
						col = fill
					}
					r += float64(col.R)
					g += float64(col.G)
					b += float64(col.B)
					a++
				}
			}
			if a == 0 {
				continue
			}
			img.SetNRGBA(px, py, color.NRGBA{
				R: uint8(r / a), G: uint8(g / a), B: uint8(b / a),
				A: uint8(math.Round(a / (ss * ss) * 255)),
			})
		}
	}
	return img
}
