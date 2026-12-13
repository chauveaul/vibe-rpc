package pause

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseDuration(t *testing.T) {
	tests := []struct {
		in     string
		want   time.Duration
		wantOK bool
	}{
		{"", DefaultDuration, true},
		{"   ", DefaultDuration, true},
		{"30", 30 * time.Minute, true},
		{" 90 ", 90 * time.Minute, true},
		{"0", 0, false},
		{"-5", 0, false},
		{"2h", 2 * time.Hour, true},
		{"45m", 45 * time.Minute, true},
		{"1h30m", 90 * time.Minute, true},
		{"1H30M", 90 * time.Minute, true},
		{"1h0m", time.Hour, true},
		{"0h0m", 0, false},
		{"0h", 0, false},
		{"h", 0, false},
		{"m", 0, false},
		{"30m1h", 0, false},
		{"1.5h", 0, false},
		{"1h 30m", 0, false},
		{"abc", 0, false},
		{"10s", 0, false},
	}
	for _, tc := range tests {
		got, ok := ParseDuration(tc.in)
		if got != tc.want || ok != tc.wantOK {
			t.Errorf("ParseDuration(%q) = (%v, %v), want (%v, %v)", tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestSetUntilClear(t *testing.T) {
	file := filepath.Join(t.TempDir(), "nested", "pause.json")

	if got := Until(file); !got.IsZero() {
		t.Fatalf("Until(missing) = %v, want zero", got)
	}
	if Clear(file) {
		t.Fatal("Clear(missing) = true, want false")
	}

	before := time.Now()
	until, err := Set(30*time.Minute, file)
	if err != nil {
		t.Fatalf("Set: %v", err)
	}
	if d := until.Sub(before); d < 30*time.Minute || d > 30*time.Minute+5*time.Second {
		t.Fatalf("Set returned until %v, %v after start", until, d)
	}
	got := Until(file)
	if got.IsZero() {
		t.Fatal("Until after Set is zero")
	}
	// Stored at millisecond precision.
	if diff := got.Sub(until); diff < -time.Millisecond || diff > time.Millisecond {
		t.Fatalf("Until = %v, want %v", got, until)
	}
	if fi, err := os.Stat(file); err != nil {
		t.Fatal(err)
	} else if fi.Mode().Perm() != 0o600 {
		t.Fatalf("pause file perm = %v, want 0600", fi.Mode().Perm())
	}

	if !Clear(file) {
		t.Fatal("Clear after Set = false")
	}
	if got := Until(file); !got.IsZero() {
		t.Fatalf("Until after Clear = %v, want zero", got)
	}
}

func TestUntilIgnoresExpiredAndInvalid(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name    string
		content string
	}{
		{"expired", `{"until": 1000}`},
		{"zero", `{"until": 0}`},
		{"negative", `{"until": -1}`},
		{"garbage", `not json`},
		{"empty object", `{}`},
	}
	for _, tc := range tests {
		f := filepath.Join(dir, tc.name+".json")
		if err := os.WriteFile(f, []byte(tc.content), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := Until(f); !got.IsZero() {
			t.Errorf("%s: Until = %v, want zero", tc.name, got)
		}
	}
}

func TestDefaultPathUsesStateDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("VIBE_RPC_STATE_DIR", dir)
	if _, err := Set(time.Minute, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "pause.json")); err != nil {
		t.Fatalf("pause.json not written to state dir: %v", err)
	}
	if Until("").IsZero() {
		t.Fatal("Until(\"\") did not read the state-dir pause file")
	}
	if !Clear("") {
		t.Fatal("Clear(\"\") = false")
	}
}
