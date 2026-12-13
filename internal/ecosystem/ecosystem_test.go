package ecosystem

import (
	"bufio"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// FakeServer answers one reply line per request line on a Unix socket in a
// short temp dir (macOS caps socket paths at 104 bytes, which t.TempDir can
// exceed). replies maps a request line to its reply; unknown requests get
// nothing back.
func fakeServer(t *testing.T, replies map[string]string) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "eco")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "s.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				line, err := bufio.NewReader(c).ReadString('\n')
				if err != nil {
					return
				}
				if r, ok := replies[strings.TrimSpace(line)]; ok {
					_, _ = c.Write([]byte(r + "\n"))
				}
			}(c)
		}
	}()
	return sock
}

func write(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func testEnv(home string) Env {
	return Env{
		Home:             home,
		Getenv:           func(string) string { return "" },
		Timeout:          time.Second,
		ConfigBases:      []string{filepath.Join(home, ".config")},
		IsBuiltinDisplay: LooksBuiltin,
	}
}

func TestSocketPaths(t *testing.T) {
	env := map[string]string{}
	get := func(k string) string { return env[k] }
	if p := MakiSocketPath(get); !strings.HasPrefix(p, "/tmp/makiwm-") {
		t.Errorf("default makiwm socket = %q", p)
	}
	env["NIRI_SOCKET"] = "/x/niri.sock"
	if p := MakiSocketPath(get); p != "/x/niri.sock" {
		t.Errorf("NIRI_SOCKET ignored: %q", p)
	}
	env["MAKIWM_SOCKET"] = "/x/maki.sock"
	if p := MakiSocketPath(get); p != "/x/maki.sock" {
		t.Errorf("MAKIWM_SOCKET should win: %q", p)
	}
	if p := NorenSocketPath(get, "/short/tmp/"); !strings.HasPrefix(p, "/short/tmp/noren-") {
		t.Errorf("noren socket in temp dir = %q", p)
	}
	if p := NorenSocketPath(get, "/"+strings.Repeat("x", 120)); !strings.HasPrefix(p, "/tmp/noren-") {
		t.Errorf("a too-long temp dir should fall back to /tmp: %q", p)
	}
	env["NOREN_SOCKET"] = "/x/noren.sock"
	if p := NorenSocketPath(get, "/t"); p != "/x/noren.sock" {
		t.Errorf("NOREN_SOCKET ignored: %q", p)
	}
}

func TestMakiVersionAndNorenState(t *testing.T) {
	maki := fakeServer(t, map[string]string{`"Version"`: `{"Ok":{"Version":"0.4.12"}}`})
	v, err := MakiVersion(maki, time.Second)
	if err != nil || v != "0.4.12" {
		t.Fatalf("MakiVersion = %q, %v", v, err)
	}
	noren := fakeServer(t, map[string]string{`"state"`: `{"ok":{"state":{"version":"1.0.0","protocol":3,"config":"/c","style":"/s","bars":[{"id":"main","display":"Built-in Retina Display","visible":false,"mode":"dock"}],"modules":[{"name":"custom/vibe-rpc","bars":["main"],"visible":true,"text":"x"}]}}}`})
	st, err := GetNorenState(noren, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if st.Version != "1.0.0" || st.Style != "/s" || len(st.Bars) != 1 || st.Bars[0].IsVisible() || len(st.Modules) != 1 {
		t.Fatalf("state = %+v", st)
	}
	errSrv := fakeServer(t, map[string]string{`"state"`: `{"err":"boom"}`})
	if _, err := GetNorenState(errSrv, time.Second); err == nil || err.Error() != "boom" {
		t.Fatalf("err reply = %v", err)
	}
	if _, err := MakiVersion(filepath.Join(t.TempDir(), "none.sock"), time.Second); err != ErrNoSocket {
		t.Fatalf("missing socket = %v", err)
	}
	// A socket that never replies times out instead of hanging.
	silent := fakeServer(t, nil)
	if _, err := MakiVersion(silent, 100*time.Millisecond); err == nil {
		t.Fatal("silent socket should fail")
	}
}

func TestParseJSONC(t *testing.T) {
	v, trailing, err := ParseJSONC([]byte(`// comment
{
  /* block
     comment */
  "a": "http://not-a-comment", // trailing
  "b": [1, 2,],
}
}`))
	if err != nil {
		t.Fatal(err)
	}
	if !trailing {
		t.Error("stray } after the value should be reported")
	}
	m := v.(map[string]any)
	if m["a"] != "http://not-a-comment" || len(m["b"].([]any)) != 2 {
		t.Fatalf("parsed %v", m)
	}
	_, _, err = ParseJSONC([]byte("{\n  \"a\": 1\n  \"b\": 2\n}"))
	se, ok := err.(*SyntaxError)
	if !ok || se.Line != 3 {
		t.Fatalf("want a line-3 syntax error, got %v", err)
	}
}

func TestLoadConfigIncludes(t *testing.T) {
	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config", "noren")
	write(t, filepath.Join(cfgDir, "common.jsonc"), `{
		"spacing": 8, "notch-margin": 80,
		"modules-right": ["clock"],
		"custom/vibe-rpc": {"exec": "vibe-rpc statusline --format waybar --watch", "return-type": "json"},
		"nested": {"x": 1, "y": 1}
	}`)
	main := write(t, filepath.Join(cfgDir, "config.jsonc"), `[
		{"include": ["~/.config/noren/common.jsonc", "missing.jsonc"], "name": "builtin",
		 "output": "Built-in Retina Display", "notch-margin": 64, "nested": {"x": 2},
		 "modules-right": ["group/g"], "group/g": {"modules": ["custom/vibe-rpc"]}},
		{"include": "common.jsonc", "name": "external", "output": ["!Built-in Retina Display", "*"]}
	]`)
	env := testEnv(home)
	if got := FindConfig(env); got != main {
		t.Fatalf("FindConfig = %q", got)
	}
	conf, err := LoadConfig(main, env)
	if err != nil {
		t.Fatal(err)
	}
	if len(conf.Files) != 2 {
		t.Errorf("files = %v", conf.Files)
	}
	if len(conf.Warnings) != 1 || !strings.Contains(conf.Warnings[0], "missing.jsonc") {
		t.Errorf("warnings = %v", conf.Warnings)
	}
	bars := conf.Bars()
	if len(bars) != 2 {
		t.Fatalf("bars = %d", len(bars))
	}
	b := bars[0]
	if b.NotchMargin() != 64 || b.Spacing() != 8 {
		t.Errorf("including file should win: margin %v spacing %v", b.NotchMargin(), b.Spacing())
	}
	nested := b.Raw["nested"].(map[string]any)
	if nested["x"] != 2.0 || nested["y"] != 1.0 {
		t.Errorf("objects should merge: %v", nested)
	}
	if bb := conf.BuiltinBar(nil, env); bb == nil || bb.Label != "builtin" {
		t.Errorf("BuiltinBar = %+v", bb)
	}
	// With noren running, its state names the bar on the built-in screen.
	st := &NorenState{Bars: []NorenBar{{ID: "external", Display: "LG"}, {ID: "builtin", Display: "Built-in Retina Display"}}}
	if bb := conf.BuiltinBar(st, env); bb == nil || bb.Label != "builtin" {
		t.Errorf("BuiltinBar(state) = %+v", bb)
	}
	if !bars[1].OnDisplay("LG UltraFine", nil) || bars[1].OnDisplay("Built-in Retina Display", nil) {
		t.Error("output exclusion list misread")
	}
	uses := conf.VibeModules()
	if len(uses) != 2 {
		t.Fatalf("uses = %+v", uses)
	}
	if u := uses[0]; !u.Placed || !u.Defined || !u.Watch || !u.JSON {
		t.Errorf("builtin bar module (inside a group) = %+v", u)
	}
	if u := uses[1]; u.Placed || !u.Defined {
		t.Errorf("external bar defines it without placing it: %+v", u)
	}
}

func TestLoadConfigErrors(t *testing.T) {
	dir := t.TempDir()
	bad := write(t, filepath.Join(dir, "config.jsonc"), "{\n  \"a\": 1,\n  \"b\" 2\n}")
	_, err := LoadConfig(bad, testEnv(dir))
	if err == nil || !strings.Contains(err.Error(), "config.jsonc:3:") {
		t.Fatalf("want a positioned error, got %v", err)
	}
	cyc := write(t, filepath.Join(dir, "a.jsonc"), `{"include": "a.jsonc", "spacing": 1}`)
	conf, err := LoadConfig(cyc, testEnv(dir))
	if err != nil || len(conf.Warnings) != 1 || !strings.Contains(conf.Warnings[0], "cycle") {
		t.Fatalf("cycle: %v %v", conf, err)
	}
}

func TestEarWidth(t *testing.T) {
	for _, c := range []struct{ margin, spacing, want float64 }{
		{80, 8, 60},  // plenty of room: the default width
		{80, 4, 60},  // spacing under 6 counts as 6
		{64, 8, 56},  // narrowed to end one gap before the islands
		{40, 8, 48},  // never under 48
		{200, 8, 60}, // never over the default
	} {
		if got := EarWidth(c.margin, c.spacing); got != c.want {
			t.Errorf("EarWidth(%v, %v) = %v, want %v", c.margin, c.spacing, got, c.want)
		}
	}
	if FullEarMargin(8) != 68 || FullEarMargin(2) != 66 {
		t.Error("FullEarMargin")
	}
}

func TestParsePalette(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "palette.css"), `
/* @define-color commented #000; */
@define-color base #1e1e2e;
@define-color fg #cdd6f4;
@define-color accent alpha(@fg, 0.5);
@media (prefers-color-scheme: light) { @define-color fg #000000; }
`)
	style := write(t, filepath.Join(dir, "style.css"), `@import "palette.css";
@import url("nope.css");
@define-color red shade(#f38ba8, 1.1);
@define-color blue @missing;
@define-color green #12345;
@define-color broken #fff
window#waybar { color: @fg; }
`)
	p, err := ParsePalette(style)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Usable() || p.Foreground != "@fg" {
		t.Errorf("foreground = %q", p.Foreground)
	}
	if len(p.Files) != 2 {
		t.Errorf("files = %v", p.Files)
	}
	joined := strings.Join(p.Problems, "\n")
	for _, want := range []string{"nope.css", "shade()", "@missing isn't defined", "green #12345", "malformed"} {
		if !strings.Contains(joined, want) {
			t.Errorf("problems should mention %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "accent") || strings.Contains(joined, "base") {
		t.Errorf("alpha() and unused tokens are fine:\n%s", joined)
	}

	// Without a foreground token, window#waybar's color still gives one.
	wb := write(t, filepath.Join(dir, "wb.css"), `window#waybar { background: #000; color: rgba(255, 255, 255, 0.9); }`)
	if p, _ := ParsePalette(wb); p.Foreground != "window#waybar color" || len(p.Problems) != 0 {
		t.Errorf("waybar sheet = %+v", p)
	}
	none := write(t, filepath.Join(dir, "none.css"), `* { font-family: monospace; }`)
	if p, _ := ParsePalette(none); p.Usable() || len(p.Problems) != 1 {
		t.Errorf("no-foreground sheet = %+v", p)
	}
	if _, err := ParsePalette(filepath.Join(dir, "absent.css")); err == nil {
		t.Error("absent sheet should be an error")
	}
}

func TestFindStyle(t *testing.T) {
	home := t.TempDir()
	if s := FindStyle(nil, home); s.Path != "" {
		t.Errorf("no files: %+v", s)
	}
	wb := write(t, filepath.Join(home, ".config", "waybar", "style.css"), "")
	if s := FindStyle(nil, home); s.Path != wb {
		t.Errorf("waybar fallback: %+v", s)
	}
	nr := write(t, filepath.Join(home, ".config", "noren", "style.css"), "")
	if s := FindStyle(nil, home); s.Path != nr {
		t.Errorf("noren first: %+v", s)
	}
	if s := FindStyle(&NorenState{Style: "/live.css"}, home); s.Path != "/live.css" || s.From != "noren" {
		t.Errorf("running noren wins: %+v", s)
	}
}

func TestStreamConnected(t *testing.T) {
	const sock = "/tmp/makiwm-501.sock"
	lsof := "p59767\ncmakiwm\nf4\nd0x658d\nn" + sock + "\nf11\nd0x2c7a\nn" + sock +
		"\np69106\ncVibeNotch\nf3\nd0xee06\nn->0x2c7a\n"
	if !StreamConnected([]byte(lsof), sock) {
		t.Error("VibeNotch's peer is a makiwm connection")
	}
	if StreamConnected([]byte(lsof), "/tmp/other.sock") {
		t.Error("wrong socket path")
	}
	other := "p59767\ncmakiwm\nf4\nd0x658d\nn" + sock + "\np69106\ncVibeNotch\nf3\nd0xee06\nn->0x9999\n"
	if StreamConnected([]byte(other), sock) {
		t.Error("VibeNotch connected elsewhere")
	}
}

func TestLooksBuiltin(t *testing.T) {
	for name, want := range map[string]bool{
		"Built-in Retina Display": true, "Integriertes Retina-Display": true,
		"LG UltraFine": false, "Studio Display": false,
	} {
		if LooksBuiltin(name) != want {
			t.Errorf("LooksBuiltin(%q) != %v", name, want)
		}
	}
}
