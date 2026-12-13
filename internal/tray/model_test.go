package tray

import (
	"encoding/binary"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/server"
)

// feed decodes a feed the way the macOS and Linux apps receive it, since
// some of NotchFeed's element types aren't exported.
func feed(t *testing.T, js string) server.NotchFeed {
	t.Helper()
	var f server.NotchFeed
	if err := json.Unmarshal([]byte(js), &f); err != nil {
		t.Fatal(err)
	}
	return f
}

var now = time.Date(2026, 12, 13, 15, 0, 0, 0, time.Local)

func ms(t time.Time) int64 { return t.UnixMilli() }

func TestStateOf(t *testing.T) {
	cases := []struct {
		js   string
		want State
	}{
		{`{"status":"idle"}`, Idle},
		{`{"status":"working","active":true}`, Working},
		{`{"status":"thinking","active":true}`, Working},
		{`{"status":"notification","active":true}`, Waiting},
		{`{"status":"working","active":true,"paused":true}`, Paused},
		// A prompt waiting on you beats everything, pause included.
		{`{"status":"working","active":true,"paused":true,"attention":[{"id":"a"}]}`, Waiting},
		{`{"status":"idle","attention":[{"id":"a"}]}`, Waiting},
	}
	for _, c := range cases {
		if got := StateOf(feed(t, c.js)); got != c.want {
			t.Errorf("%s: state %q, want %q", c.js, got, c.want)
		}
	}
}

func TestSummarizeTooltip(t *testing.T) {
	start := ms(now.Add(-(1*time.Hour + 5*time.Minute)))
	working := feed(t, `{"daemonUp":true,"status":"working","active":true,"statusLabel":"Using Bash",
		"source":"claude","project":"vibe-rpc","sessionStart":`+itoa(start)+`,
		"today":{"hours":"2h 10m","activeMs":7800000,"prompts":34}}`)
	v := Summarize(working, now)
	want := "vibe-rpc · Using Bash\nClaude Code · vibe-rpc · 1h 05m\nToday 2h 10m · 34 prompts"
	if v.State != Working || v.Tooltip != want {
		t.Errorf("working: %q %q, want %q", v.State, v.Tooltip, want)
	}

	waiting := feed(t, `{"daemonUp":true,"status":"notification","active":true,"source":"claude",
		"attention":[{"id":"s:1","source":"codex","project":"api","kind":"permission","text":"Allow Bash: npm test?"}]}`)
	v = Summarize(waiting, now)
	want = "vibe-rpc · Waiting on you\nCodex · api\nAllow Bash: npm test?"
	if v.State != Waiting || v.Tooltip != want {
		t.Errorf("waiting: %q %q, want %q", v.State, v.Tooltip, want)
	}

	until := now.Add(30 * time.Minute)
	paused := feed(t, `{"daemonUp":true,"paused":true,"pausedUntil":`+itoa(ms(until))+`}`)
	if v := Summarize(paused, now); v.Tooltip != "vibe-rpc · Paused until 15:30" {
		t.Errorf("paused: %q", v.Tooltip)
	}

	down := feed(t, `{"daemonUp":false,"status":"idle"}`)
	if v := Summarize(down, now); v.Tooltip != "vibe-rpc · Idle\nDaemon stopped (run vibe-rpc start)" {
		t.Errorf("daemon down: %q", v.Tooltip)
	}

	dual := feed(t, `{"daemonUp":true,"status":"dual","active":true,"statusLabel":"Dual wielding","antigravity":true,"claude":true}`)
	if v := Summarize(dual, now); !strings.Contains(v.Tooltip, "Antigravity + Claude Code") {
		t.Errorf("dual: %q", v.Tooltip)
	}
}

func TestTooltipFitsWindows(t *testing.T) {
	long := strings.Repeat("très long texte ", 20)
	f := feed(t, `{"daemonUp":true,"status":"notification","attention":[{"id":"x","source":"claude","project":"p","text":"`+long+`"}],
		"today":{"hours":"1h","activeMs":1,"prompts":1}}`)
	tip := Summarize(f, now).Tooltip
	if n := utf16Len(tip); n > maxTooltip {
		t.Fatalf("tooltip is %d UTF-16 units, max %d", n, maxTooltip)
	}
	// Whole lines go first, so the status survives.
	if !strings.HasPrefix(tip, "vibe-rpc · Waiting on you\nClaude Code · p") {
		t.Errorf("tooltip lost its status line: %q", tip)
	}

	// One huge line is cut with an ellipsis, never mid surrogate pair.
	s := fitTooltip([]string{strings.Repeat("😀", 100)})
	if utf16Len(s) > maxTooltip || !strings.HasSuffix(s, "…") || strings.ContainsRune(s, '�') {
		t.Errorf("fitTooltip(emoji) = %q (%d units)", s, utf16Len(s))
	}
}

func TestElapsed(t *testing.T) {
	for d, want := range map[time.Duration]string{
		-time.Second:                 "0s",
		45 * time.Second:             "45s",
		12*time.Minute + time.Second: "12m",
		65 * time.Minute:             "1h 05m",
		26 * time.Hour:               "26h 00m",
	} {
		if got := Elapsed(d); got != want {
			t.Errorf("Elapsed(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestMenu(t *testing.T) {
	actions := func(items []MenuItem) []Action {
		var out []Action
		for _, it := range items {
			if it.Action != ActionNone {
				out = append(out, it.Action)
			}
		}
		return out
	}
	running := feed(t, `{"daemonUp":true,"status":"working","active":true,"source":"claude"}`)
	items := Menu(running, now)
	if got, want := actions(items), []Action{ActionPause, ActionDashboard, ActionSettings, ActionTurnOff}; !reflect.DeepEqual(got, want) {
		t.Errorf("actions %v, want %v", got, want)
	}
	if items[0].Label != "vibe-rpc · Working" || items[0].Action != ActionNone {
		t.Errorf("first row %+v, want the greyed-out status", items[0])
	}
	var labels []string
	for _, it := range items {
		if it.Action != ActionNone {
			labels = append(labels, it.Label)
		}
	}
	if want := []string{"Pause 30m", "Dashboard", "Settings", "Turn off"}; !reflect.DeepEqual(labels, want) {
		t.Errorf("labels %v, want %v", labels, want)
	}

	paused := feed(t, `{"paused":true}`)
	if got := actions(Menu(paused, now)); got[0] != ActionResume {
		t.Errorf("paused menu starts with %v, want resume", got[0])
	}

	two := feed(t, `{"attention":[{"id":"a","text":"x"},{"id":"b","text":"y"}]}`)
	found := false
	for _, it := range Menu(two, now) {
		found = found || it.Label == "2 prompts waiting"
	}
	if !found {
		t.Error("menu doesn't count waiting prompts")
	}
}

func TestActionCommands(t *testing.T) {
	for a, want := range map[Action][]string{
		ActionPause:     {"pause", "30m"},
		ActionResume:    {"pause", "off"},
		ActionDashboard: {"serve"},
		ActionSettings:  {"settings"},
		ActionTurnOff:   {"notch", "off"},
		ActionNone:      nil,
	} {
		if got := a.Command(); !reflect.DeepEqual(got, want) {
			t.Errorf("%q.Command() = %v, want %v", a, got, want)
		}
	}
}

func TestIconDIB(t *testing.T) {
	for _, n := range []int{16, 20, 24, 32, 48} {
		b := IconDIB(Working, n)
		mask := ((n + 31) / 32) * 4 * n
		if want := 40 + n*n*4 + mask; len(b) != want {
			t.Fatalf("%dpx: %d bytes, want %d", n, len(b), want)
		}
		le := binary.LittleEndian
		if le.Uint32(b[0:]) != 40 || int32(le.Uint32(b[4:])) != int32(n) || int32(le.Uint32(b[8:])) != int32(2*n) || le.Uint16(b[14:]) != 32 {
			t.Fatalf("%dpx: bad BITMAPINFOHEADER % x", n, b[:16])
		}
		// Corners are transparent, the middle is the opaque state colour.
		px := func(x, y int) []byte {
			row := n - 1 - y // bottom-up
			i := 40 + (row*n+x)*4
			return b[i : i+4]
		}
		if px(0, 0)[3] != 0 {
			t.Errorf("%dpx: corner alpha %d, want 0", n, px(0, 0)[3])
		}
		c := px(n/2, n/2)
		if c[3] != 0xff || c[1] != stateColors[Working].G {
			t.Errorf("%dpx: centre BGRA % x, want opaque green", n, c)
		}
	}
	if string(IconDIB(Working, 16)) == string(IconDIB(Waiting, 16)) {
		t.Error("working and waiting icons are the same")
	}
	if string(IconDIB(Idle, 16)) == string(IconDIB(Paused, 16)) {
		t.Error("paused icon has no pause bars")
	}
}

func itoa(v int64) string { b, _ := json.Marshal(v); return string(b) }
