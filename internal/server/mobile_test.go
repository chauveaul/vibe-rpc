package server

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMobileHandlerAuthAndReadOnlyIsolation(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("VIBE_RPC_STATE_DIR", filepath.Join(tmp, "state"))
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	t.Setenv("VIBE_RPC_CONFIG", filepath.Join(tmp, "config.json"))

	h := NewMobileHandler("secret-token-123")

	// Missing Authorization header must return 401.
	req := httptest.NewRequest(http.MethodGet, "/api/mobile/ping", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing auth status = %d, want 401", rec.Code)
	}

	// Wrong token must return 401.
	req = httptest.NewRequest(http.MethodGet, "/api/mobile/feed", nil)
	req.Header.Set("Authorization", "Bearer wrong-token")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong auth status = %d, want 401", rec.Code)
	}

	// Settings and write endpoints must NOT be exposed on the mobile LAN handler.
	for _, tc := range []struct {
		method, path string
	}{
		{http.MethodGet, "/settings"},
		{http.MethodPost, "/settings/save"},
		{http.MethodGet, "/api/settings"},
		{http.MethodGet, "/api/log"},
	} {
		req = httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("Authorization", "Bearer secret-token-123")
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s %s unexpectedly exposed on mobile handler: %d", tc.method, tc.path, rec.Code)
		}
	}

	// Valid bearer token returns ping, feed, and dashboard JSON.
	req = httptest.NewRequest(http.MethodGet, "/api/mobile/ping", nil)
	req.Header.Set("Authorization", "Bearer secret-token-123")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("ping status = %d, want 200", rec.Code)
	}
	var ping map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &ping); err != nil || ping["ok"] != true {
		t.Fatalf("ping body = %s", rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/mobile/feed", nil)
	req.Header.Set("Authorization", "Bearer secret-token-123")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("feed status = %d, want 200", rec.Code)
	}
	var feed NotchFeed
	if err := json.Unmarshal(rec.Body.Bytes(), &feed); err != nil {
		t.Fatalf("decode feed: %v", err)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/mobile/dashboard?range=7d", nil)
	req.Header.Set("Authorization", "Bearer secret-token-123")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("dashboard status = %d, want 200", rec.Code)
	}
	var dash MobileDashboard
	if err := json.Unmarshal(rec.Body.Bytes(), &dash); err != nil {
		t.Fatalf("decode dashboard: %v", err)
	}
	if dash.Range != "7d" || dash.RangeTitle != "Last 7 days" {
		t.Fatalf("dashboard range = %q / %q", dash.Range, dash.RangeTitle)
	}
	if len(dash.Heatmap.Weeks) != heatWeeks+1 || len(dash.Heatmap.Weeks[0]) != 7 {
		t.Fatalf("expected %dx7 heatmap grid, got %d weeks", heatWeeks+1, len(dash.Heatmap.Weeks))
	}
}

func TestMobileStreamEmitsInitialSSEFeed(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("VIBE_RPC_STATE_DIR", filepath.Join(tmp, "state"))
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	t.Setenv("VIBE_RPC_CONFIG", filepath.Join(tmp, "config.json"))

	h := NewMobileHandler("tok")
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/api/mobile/stream", nil).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer tok")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", ct)
	}
	sc := bufio.NewScanner(strings.NewReader(rec.Body.String()))
	sawEvent, sawData := false, false
	for sc.Scan() {
		line := sc.Text()
		if line == "event: feed" {
			sawEvent = true
		}
		if strings.HasPrefix(line, "data: {") {
			sawData = true
			var feed NotchFeed
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &feed); err != nil {
				t.Fatalf("invalid SSE JSON payload: %v", err)
			}
		}
	}
	if !sawEvent || !sawData {
		t.Fatalf("expected SSE event + data lines, got:\n%s", rec.Body.String())
	}
}

func TestMobilePairingURI(t *testing.T) {
	fp := strings.Repeat("0123456789abcdef", 4)
	got := MobilePairingURI("192.168.1.42", 47476, "abc123", fp, "My Mac")
	// The app parses this exact link in PairingLinkTest.kt. Change both.
	want := "viberpc://pair?auth=abc123&fp=" + fp + "&host=192.168.1.42&name=My+Mac&port=47476&v=2"
	if got != want {
		t.Fatalf("pairing URI = %s\nwant %s", got, want)
	}
	// Apps from before TLS need "token" and would send it over plain HTTP.
	if strings.Contains(got, "token=") {
		t.Errorf("an app that only speaks plain HTTP could use this link: %s", got)
	}
}

func TestMobileFeedDropsDecisionOffer(t *testing.T) {
	f := NotchFeed{Attention: []notchAttention{{ID: "a", Decidable: true, RequestID: "r", Tool: "Bash", Detail: "rm -rf x", DecideBy: 1}}}
	stripDecisions(&f)
	a := f.Attention[0]
	if a.Decidable || a.RequestID != "" || a.Tool != "" || a.Detail != "" || a.DecideBy != 0 {
		t.Errorf("decision offer leaked to the phone: %+v", a)
	}
}
