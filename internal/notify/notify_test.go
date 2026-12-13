package notify

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chauveaul/vibe-rpc/internal/config"
)

func TestSanitizeLabel(t *testing.T) {
	tests := []struct{ in, want string }{
		{"", ""},
		{"my-project_v1.2", "my-project_v1.2"},
		{"hello world", "hello world"},
		{`"; rm -rf / #`, " rm -rf  "},
		{"tab\there\nnewline", "tabherenewline"},
		{"Zürich 東京 123", "Zürich 東京 123"},
		{"emoji 🚀!", "emoji "},
		{"a/b\\c'd`e$f", "abcdef"},
	}
	for _, tc := range tests {
		if got := SanitizeLabel(tc.in); got != tc.want {
			t.Errorf("SanitizeLabel(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestShouldNotify(t *testing.T) {
	yes, no := true, false
	tests := []struct {
		name       string
		cfg        config.NotifyConfig
		prev, next string
		want       bool
	}{
		{"disabled", config.NotifyConfig{Enabled: false}, "working", "notification", false},
		{"default on", config.NotifyConfig{Enabled: true}, "working", "notification", true},
		{"explicit on", config.NotifyConfig{Enabled: true, OnNotification: &yes}, "idle", "notification", true},
		{"explicit off", config.NotifyConfig{Enabled: true, OnNotification: &no}, "working", "notification", false},
		{"unchanged", config.NotifyConfig{Enabled: true}, "notification", "notification", false},
		{"other status", config.NotifyConfig{Enabled: true}, "working", "idle", false},
	}
	for _, tc := range tests {
		if got := ShouldNotify(tc.cfg, tc.prev, tc.next); got != tc.want {
			t.Errorf("%s: ShouldNotify = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestShouldWebhook(t *testing.T) {
	cfg := config.WebhookConfig{URL: "http://example.invalid", On: []string{"notification", "shipped"}}
	tests := []struct {
		name       string
		cfg        config.WebhookConfig
		prev, next string
		want       bool
	}{
		{"no url", config.WebhookConfig{On: []string{"notification"}}, "working", "notification", false},
		{"matching", cfg, "working", "notification", true},
		{"second match", cfg, "working", "shipped", true},
		{"not listed", cfg, "working", "idle", false},
		{"unchanged", cfg, "shipped", "shipped", false},
		{"empty list", config.WebhookConfig{URL: "http://x"}, "working", "notification", false},
	}
	for _, tc := range tests {
		if got := ShouldWebhook(tc.cfg, tc.prev, tc.next); got != tc.want {
			t.Errorf("%s: ShouldWebhook = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestPostWebhookSync(t *testing.T) {
	var gotBody map[string]any
	var gotCT string
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCT = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer ok.Close()

	code, err := PostWebhookSync(ok.URL, map[string]any{"status": "notification"})
	if err != nil || code != http.StatusNoContent {
		t.Fatalf("PostWebhookSync = (%d, %v), want (204, nil)", code, err)
	}
	if gotCT != "application/json" {
		t.Errorf("Content-Type = %q", gotCT)
	}
	if gotBody["status"] != "notification" {
		t.Errorf("body = %v", gotBody)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer bad.Close()
	code, err = PostWebhookSync(bad.URL, struct{}{})
	if err == nil || code != http.StatusInternalServerError {
		t.Fatalf("PostWebhookSync(500) = (%d, %v), want (500, error)", code, err)
	}

	// Unmarshalable payload fails before any request.
	if code, err := PostWebhookSync(ok.URL, make(chan int)); err == nil || code != 0 {
		t.Fatalf("PostWebhookSync(chan) = (%d, %v), want (0, error)", code, err)
	}

	// Connection failure.
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()
	if code, err := PostWebhookSync(deadURL, struct{}{}); err == nil || code != 0 {
		t.Fatalf("PostWebhookSync(dead) = (%d, %v), want (0, error)", code, err)
	}
}

func TestPostWebhookEmptyURLIsNoop(t *testing.T) {
	PostWebhook("", map[string]string{"a": "b"}) // must not panic or spawn a request
}
