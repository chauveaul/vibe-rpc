package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/chauveaul/vibe-rpc/internal/theme"
)

// themeEnv isolates config and the noren lookup: no socket, a fresh home,
// and a fresh theme cache so an earlier test's sheet doesn't linger.
func themeEnv(t *testing.T, notchTheme string) (home string) {
	t.Helper()
	tmp := t.TempDir()
	home = filepath.Join(tmp, "home")
	cfg := filepath.Join(tmp, "config.json")
	body := `{}`
	if notchTheme != "" {
		body = `{"notch":{"theme":"` + notchTheme + `"}}`
	}
	if err := os.WriteFile(cfg, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VIBE_RPC_CONFIG", cfg)
	t.Setenv("VIBE_RPC_STATE_DIR", filepath.Join(tmp, "state"))
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	t.Setenv("HOME", home)
	t.Setenv("NOREN_SOCKET", filepath.Join(tmp, "no-noren.sock"))
	old := themeSource
	themeSource = theme.NewSource()
	t.Cleanup(func() { themeSource = old })
	return home
}

func getTheme(t *testing.T, h http.Handler, etag string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:47475/theme.css", nil)
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func writeNorenSheet(t *testing.T, home string) {
	t.Helper()
	p := filepath.Join(home, ".config", "noren", "style.css")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	sheet := "@define-color bg #11131a;\n@define-color fg #e6e9ef;\n@define-color accent #8aadf4;\n"
	if err := os.WriteFile(p, []byte(sheet), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestThemeCSSMonoAndRevalidation(t *testing.T) {
	themeEnv(t, "")
	h := NewHandler()

	rec := getTheme(t, h, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /theme.css = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/css") {
		t.Errorf("Content-Type = %q", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{"--fg: #f5f5f5;", "--accent: #f2f2f2;", "--bg: #08090b;", "prefers-color-scheme: light"} {
		if !strings.Contains(body, want) {
			t.Errorf("no sheet found: /theme.css lacks %q", want)
		}
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("no ETag")
	}
	if again := getTheme(t, h, etag); again.Code != http.StatusNotModified || again.Body.Len() != 0 {
		t.Errorf("revalidation = %d with %d bytes, want 304 and none", again.Code, again.Body.Len())
	}
}

func TestThemeCSSFollowsNorenWhenAuto(t *testing.T) {
	home := themeEnv(t, "auto")
	writeNorenSheet(t, home)
	body := getTheme(t, NewHandler(), "").Body.String()
	for _, want := range []string{"--fg: #e6e9ef;", "--accent: #8aadf4;", "--bg: #11131a;"} {
		if !strings.Contains(body, want) {
			t.Errorf("auto with a noren sheet: /theme.css lacks %q", want)
		}
	}
	if strings.Contains(body, "prefers-color-scheme") {
		t.Error("a noren palette is used as is, without a light variant")
	}
}

func TestThemeCSSMonoIgnoresNoren(t *testing.T) {
	home := themeEnv(t, "mono")
	writeNorenSheet(t, home)
	body := getTheme(t, NewHandler(), "").Body.String()
	if !strings.Contains(body, "--fg: #f5f5f5;") || strings.Contains(body, "#e6e9ef") {
		t.Errorf("mono theme should ignore the noren sheet:\n%s", body)
	}
}

// The pages load the theme before their own sheets, which only derive from it.
func TestPagesLinkThemeFirst(t *testing.T) {
	themeEnv(t, "")
	h := NewHandler()
	for _, route := range []string{"/", "/settings", "/wrapped"} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:47475"+route, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		body := rec.Body.String()
		themeAt := strings.Index(body, `href="/theme.css"`)
		assetAt := strings.Index(body, `href="/assets/`)
		if themeAt < 0 || assetAt < 0 || themeAt > assetAt {
			t.Errorf("%s: theme.css must be linked before the page's own sheets", route)
		}
	}
}

// The LAN handler for the Android app is untouched: no theme there, and the
// languages it sends keep their hex colors.
func TestMobileHandlerHasNoTheme(t *testing.T) {
	themeEnv(t, "")
	h := NewMobileHandler("tok")
	req := httptest.NewRequest(http.MethodGet, "/theme.css", nil)
	req.Header.Set("Authorization", "Bearer tok")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code == http.StatusOK {
		t.Error("the mobile handler should not serve /theme.css")
	}
	if len(langPalette) != 6 || !strings.HasPrefix(langPalette[0], "#") {
		t.Error("mobile language colors must stay hex")
	}
}

// Every custom property the page sheets use is defined, by the theme or by
// the sheets themselves, so a token rename can't silently blank a color.
func TestAssetCSSVariablesAreDefined(t *testing.T) {
	defRe := regexp.MustCompile(`(--[a-z0-9-]+)\s*:`)
	useRe := regexp.MustCompile(`var\((--[a-z0-9-]+)`)
	// --weeks is set inline by dashboard.html on the heatmap.
	defined := map[string]bool{"--weeks": true}
	for _, m := range defRe.FindAllStringSubmatch(string(theme.MonoSheet.CSS), -1) {
		defined[m[1]] = true
	}
	sheets := map[string]string{}
	for _, f := range []string{"dashboard.css", "settings.css", "wrapped.css"} {
		b, err := assetFS.ReadFile("assets/" + f)
		if err != nil {
			t.Fatal(err)
		}
		sheets[f] = string(b)
	}
	// settings.html loads dashboard.css too; wrapped.html only its own sheet.
	scopes := map[string][]string{
		"dashboard.css": {"dashboard.css"},
		"settings.css":  {"dashboard.css", "settings.css"},
		"wrapped.css":   {"wrapped.css"},
	}
	for f, scope := range scopes {
		local := map[string]bool{}
		for _, s := range scope {
			for _, m := range defRe.FindAllStringSubmatch(sheets[s], -1) {
				local[m[1]] = true
			}
		}
		for _, m := range useRe.FindAllStringSubmatch(sheets[f], -1) {
			if !defined[m[1]] && !local[m[1]] {
				t.Errorf("%s uses %s, which nothing defines", f, m[1])
			}
		}
	}
}
