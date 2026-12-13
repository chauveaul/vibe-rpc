package theme

import (
	"bufio"
	"math"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func hex(t *testing.T, s string) Color {
	t.Helper()
	c, ok := ParseColor(s)
	if !ok {
		t.Fatalf("ParseColor(%q) failed", s)
	}
	return c
}

func sameColor(a, b Color) bool {
	const eps = 0.002
	return math.Abs(a.R-b.R) < eps && math.Abs(a.G-b.G) < eps && math.Abs(a.B-b.B) < eps && math.Abs(a.A-b.A) < eps
}

func wantColor(t *testing.T, name string, got, want Color) {
	t.Helper()
	if !sameColor(got, want) {
		t.Errorf("%s = %s (%v), want %s (%v)", name, got.CSS(), got, want.CSS(), want)
	}
}

func TestParseColor(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want Color
	}{
		{"#fff", White(1)},
		{"#FFF", White(1)},
		{"#0008", Color{0, 0, 0, 0x88 / 255.0}},
		{"#4ade80", Color{0x4a / 255.0, 0xde / 255.0, 0x80 / 255.0, 1}},
		{"#4ade8080", Color{0x4a / 255.0, 0xde / 255.0, 0x80 / 255.0, 0x80 / 255.0}},
		{" rgb(255, 0, 51) ", Color{1, 0, 0.2, 1}},
		{"rgba(255,255,255,0.5)", White(1).Opacity(0.5)},
		{"rgba(255, 255, 255, 25%)", White(1).Opacity(0.25)},
		{"White", White(1)},
		{"black", White(0)},
		{"transparent", Color{}},
	} {
		got, ok := ParseColor(tc.in)
		if !ok || !sameColor(got, tc.want) {
			t.Errorf("ParseColor(%q) = %v, %v; want %v", tc.in, got, ok, tc.want)
		}
	}
	for _, bad := range []string{"", "#ggg", "#12345", "red", "hsl(0, 100%, 50%)", "rgb(1, 2)", "@fg"} {
		if _, ok := ParseColor(bad); ok {
			t.Errorf("ParseColor(%q) should fail", bad)
		}
	}
}

func TestColorCSS(t *testing.T) {
	if got := White(0.96).CSS(); got != "#f5f5f5" {
		t.Errorf("White(0.96) = %s", got)
	}
	if got := White(1).Opacity(0.12).CSS(); got != "rgba(255, 255, 255, 0.12)" {
		t.Errorf("12%% white = %s", got)
	}
	if got := (Color{1, 0.5, 0, 0.3333333}).CSS(); got != "rgba(255, 128, 0, 0.333)" {
		t.Errorf("translucent orange = %s", got)
	}
}

// The noren fixture uses noren's own names, so every token comes straight
// from the sheet: through an @import, past a commented-out definition and a
// @media light variant that would otherwise win.
func TestParseNorenPalette(t *testing.T) {
	path := filepath.Join("testdata", "noren", "style.css")
	res, ok := Parse(path)
	if !ok {
		t.Fatal("noren fixture did not parse")
	}
	p := res.Palette
	fg := hex(t, "#e6e9ef")
	wantColor(t, "fg", p.Fg, fg)
	wantColor(t, "fg-dim", p.FgDim, hex(t, "#a5adcb"))
	wantColor(t, "faint", p.Faint, hex(t, "#a5adcb").Opacity(0.7))
	wantColor(t, "edge", p.Edge, fg.Opacity(0.2))
	wantColor(t, "veil", p.Veil, hex(t, "rgba(230, 233, 239, 0.05)"))
	wantColor(t, "veil2", p.Veil2, hex(t, "rgba(230, 233, 239, 0.1)"))
	wantColor(t, "accent", p.Accent, hex(t, "#8aadf4"))
	wantColor(t, "on-accent", p.OnAccent, hex(t, "#0b0d12"))
	wantColor(t, "green", p.Green, hex(t, "#a6da95"))
	wantColor(t, "yellow", p.Yellow, hex(t, "#eed49f"))
	wantColor(t, "orange", p.Orange, hex(t, "#f5a97f"))
	wantColor(t, "red", p.Red, hex(t, "#ed8796"))
	wantColor(t, "blue", p.Blue, hex(t, "#7dc4e4"))
	wantColor(t, "magenta", p.Magenta, hex(t, "#c6a0f6"))
	wantColor(t, "pink", p.Pink, hex(t, "#f5bde6"))
	wantColor(t, "bg", p.Bg, hex(t, "#11131a"))
	if p.Origin != path {
		t.Errorf("origin = %q", p.Origin)
	}
	want := []string{path, filepath.Join("testdata", "noren", "palette.css")}
	if strings.Join(res.Files, "|") != strings.Join(want, "|") {
		t.Errorf("files = %v, want %v", res.Files, want)
	}
}

// Catppuccin-style names map through VibeNotch's alias lists; the tokens
// the sheet doesn't name are derived the way VibeNotch derives them.
func TestParseAliasNames(t *testing.T) {
	res, ok := Parse(filepath.Join("testdata", "catppuccin.css"))
	if !ok {
		t.Fatal("catppuccin fixture did not parse")
	}
	p := res.Palette
	fg := hex(t, "#cdd6f4")
	wantColor(t, "fg (text)", p.Fg, fg)
	wantColor(t, "fg-dim (subtext0)", p.FgDim, hex(t, "#a6adc8"))
	wantColor(t, "edge (derived)", p.Edge, fg.Opacity(0.14))
	wantColor(t, "veil (derived)", p.Veil, fg.Opacity(0.07))
	wantColor(t, "veil2 (derived)", p.Veil2, fg.Opacity(0.13))
	wantColor(t, "accent (lavender)", p.Accent, hex(t, "#b4befe"))
	wantColor(t, "on-accent (default)", p.OnAccent, White(0.06))
	wantColor(t, "yellow", p.Yellow, hex(t, "#f9e2af"))
	wantColor(t, "orange (peach)", p.Orange, hex(t, "#fab387"))
	wantColor(t, "blue (sapphire)", p.Blue, hex(t, "#74c7ec"))
	wantColor(t, "magenta (mauve)", p.Magenta, hex(t, "#cba6f7"))
	wantColor(t, "pink (flamingo)", p.Pink, hex(t, "#f2cdcd"))
	wantColor(t, "bg (base)", p.Bg, hex(t, "#1e1e2e"))
}

// A stock waybar sheet has no tokens: the bar's text color is the
// foreground, the focused workspace the accent, everything else mono.
func TestParseWaybarWithoutTokens(t *testing.T) {
	res, ok := Parse(filepath.Join("testdata", "waybar.css"))
	if !ok {
		t.Fatal("waybar fixture did not parse")
	}
	p := res.Palette
	wantColor(t, "fg", p.Fg, White(1))
	wantColor(t, "fg-dim", p.FgDim, White(1).Opacity(0.62))
	wantColor(t, "accent", p.Accent, hex(t, "#64727d"))
	wantColor(t, "green", p.Green, Mono.Green)
	wantColor(t, "red", p.Red, Mono.Red)
	wantColor(t, "orange", p.Orange, Blend(Mono.Yellow, Mono.Red))
	// The translucent bar, made opaque, is the page background.
	wantColor(t, "bg", p.Bg, hex(t, "#2b303b"))
}

func TestParseLightThemeKeepsContrast(t *testing.T) {
	res, ok := Parse(filepath.Join("testdata", "light.css"))
	if !ok {
		t.Fatal("light fixture did not parse")
	}
	p := res.Palette
	wantColor(t, "yellow (warning)", p.Yellow, hex(t, "#d08770"))
	wantColor(t, "red (critical)", p.Red, hex(t, "#bf616a"))
	wantColor(t, "orange (blend)", p.Orange, Blend(p.Yellow, p.Red))
	// The bar is dark like the text: the page falls back to a light ground.
	wantColor(t, "bg", p.Bg, MonoLight.Bg)
	if !strings.Contains(string(CSS(p, nil)), "color-scheme: light") {
		t.Error("a light palette should say color-scheme: light")
	}
}

func TestParseRejects(t *testing.T) {
	for _, name := range []string{"nofg.css", "missing.css"} {
		if _, ok := Parse(filepath.Join("testdata", name)); ok {
			t.Errorf("%s should not give a palette", name)
		}
	}
}

// Circular imports and self-referencing colors stop instead of looping.
func TestParseCycles(t *testing.T) {
	res, ok := Parse(filepath.Join("testdata", "cycle", "a.css"))
	if !ok {
		t.Fatal("cycle fixture did not parse")
	}
	wantColor(t, "fg (via @text)", res.Palette.Fg, hex(t, "#fafafa"))
	wantColor(t, "green (from the import)", res.Palette.Green, hex(t, "#00aa00"))
	wantColor(t, "accent (unresolvable, falls back to fg)", res.Palette.Accent, hex(t, "#fafafa"))
	if len(res.Files) != 2 {
		t.Errorf("files = %v", res.Files)
	}
}

func TestStripMedia(t *testing.T) {
	in := "a{}@media (x) { b { c: d; } e { } }f{}@media broken"
	if got := StripMedia(in); got != "a{}f{}" {
		t.Errorf("StripMedia = %q", got)
	}
}

func TestMonoSheet(t *testing.T) {
	css := string(MonoSheet.CSS)
	for _, want := range []string{
		"--fg: #f5f5f5;", "--fg-dim: #a8a8a8;", "--faint: #6b6b6b;",
		"--edge: rgba(255, 255, 255, 0.12);", "--veil: rgba(255, 255, 255, 0.06);",
		"--veil2: rgba(255, 255, 255, 0.11);", "--accent: #f2f2f2;", "--on-accent: #0a0a0a;",
		"--green: #4ade80;", "--yellow: #facc14;", "--orange: #fa913d;", "--red: #f77070;",
		"--blue: #8cadff;", "--magenta: #d694fa;", "--pink: #f585b8;",
		"--bg: #08090b;", "--shadow: #000000;", "color-scheme: dark;",
		"@media (prefers-color-scheme: light)", "color-scheme: light;",
		"@media (prefers-contrast: more)",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("mono sheet lacks %q", want)
		}
	}
	noren, _ := Parse(filepath.Join("testdata", "noren", "style.css"))
	if strings.Contains(string(CSS(noren.Palette, nil)), "prefers-color-scheme") {
		t.Error("a noren palette is used as is, without a light variant")
	}
}

func writeFile(t *testing.T, path, body string, mod time.Time) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mod, mod); err != nil {
		t.Fatal(err)
	}
}

func TestSourceCachesAndRereads(t *testing.T) {
	dir := t.TempDir()
	style := filepath.Join(dir, "style.css")
	colors := filepath.Join(dir, "colors.css")
	base := time.Now().Add(-time.Hour)
	writeFile(t, style, `@import "colors.css";`, base)
	writeFile(t, colors, "@define-color fg #abcdef;", base)

	finds := 0
	path := style
	clock := base
	s := &Source{
		Find:  func() string { finds++; return path },
		Every: 3 * time.Second,
		Now:   func() time.Time { return clock },
	}

	first := s.Sheet("auto")
	if !strings.Contains(string(first.CSS), "--fg: #abcdef;") {
		t.Fatalf("auto sheet lacks the palette:\n%s", first.CSS)
	}
	if s.Sheet("auto").ETag != first.ETag || finds != 1 {
		t.Fatalf("a second call within Every should reuse the sheet (finds=%d)", finds)
	}

	// Editing an import shows up straight away, without waiting for Every.
	writeFile(t, colors, "@define-color fg #123456;", base.Add(time.Minute))
	edited := s.Sheet("auto")
	if !strings.Contains(string(edited.CSS), "--fg: #123456;") || edited.ETag == first.ETag {
		t.Fatalf("edit to an imported file not picked up:\n%s", edited.CSS)
	}

	// "mono" never looks at the sheet.
	if got := s.Sheet("mono"); got.ETag != MonoSheet.ETag {
		t.Error("mono mode should serve the built-in sheet")
	}

	// The sheet going away is noticed once Every has passed.
	path = ""
	clock = clock.Add(4 * time.Second)
	if got := s.Sheet("auto"); got.ETag != MonoSheet.ETag {
		t.Error("with no style sheet, auto should fall back to mono")
	}
	if finds != 2 {
		t.Errorf("finds = %d, want 2", finds)
	}
}

func TestStylePathFallsBackToFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("NOREN_SOCKET", filepath.Join(home, "no-such.sock"))
	if got := StylePath(); got != "" {
		t.Errorf("no sheets: StylePath = %q", got)
	}
	waybar := filepath.Join(home, ".config", "waybar", "style.css")
	noren := filepath.Join(home, ".config", "noren", "style.css")
	for _, p := range []string{waybar, noren} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, waybar, "", time.Now())
	if got := StylePath(); got != waybar {
		t.Errorf("waybar only: StylePath = %q", got)
	}
	writeFile(t, noren, "", time.Now())
	if got := StylePath(); got != noren {
		t.Errorf("noren and waybar: StylePath = %q, want noren's", got)
	}
}

// A running noren's live `style` wins over the files on disk.
func TestStylePathAsksNoren(t *testing.T) {
	if os.Getuid() < 0 {
		t.Skip("no Unix sockets")
	}
	// Unix socket paths are short; t.TempDir can be too long on macOS.
	dir, err := os.MkdirTemp("/tmp", "nrn")
	if err != nil {
		t.Skip(err)
	}
	defer os.RemoveAll(dir)
	sock := filepath.Join(dir, "s")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Skip(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(c).ReadString('\n')
			if line == "\"state\"\n" {
				_, _ = c.Write([]byte(`{"ok":{"state":{"style":"/live/style.css","bars":[]}}}` + "\n"))
			}
			c.Close()
		}
	}()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("NOREN_SOCKET", sock)
	if got := StylePath(); got != "/live/style.css" {
		t.Errorf("StylePath = %q, want noren's live style", got)
	}
}
