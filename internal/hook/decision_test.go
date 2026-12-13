//go:build darwin || linux

package hook

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/decide"
	"github.com/chauveaul/vibe-rpc/internal/state"
)

// decisionEnv isolates config and state, with decisions on (timeoutSec 5,
// the minimum) and VibeNotch "running" unless uiUp is false.
func decisionEnv(t *testing.T, enabled, uiUp bool) string {
	t.Helper()
	// Short: the request socket lives under the state dir.
	dir, err := os.MkdirTemp("/tmp", "vh")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	cfg := filepath.Join(dir, "config.json")
	body := `{"decisions":{"enabled":false}}`
	if enabled {
		body = `{"decisions":{"enabled":true,"timeoutSec":5}}`
	}
	if err := os.WriteFile(cfg, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VIBE_RPC_CONFIG", cfg)
	t.Setenv("VIBE_RPC_STATE_DIR", filepath.Join(dir, "s"))
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(dir, "d"))
	t.Setenv("VIBE_RPC_NO_AUTOSTART", "1")
	t.Setenv("VIBE_RPC_DECISIONS_ANY_OS", "1")
	orig := DecisionUIUp
	DecisionUIUp = func() bool { return uiUp }
	t.Cleanup(func() { DecisionUIUp = orig })
	return dir
}

// answerWhenOffered plays VibeNotch: it waits for the hook to publish the
// offer in session state, then sends d (or nothing when d is "").
func answerWhenOffered(t *testing.T, sid string, d decide.Decision) chan state.SessionState {
	ch := make(chan state.SessionState, 1)
	go func() {
		deadline := time.Now().Add(4 * time.Second)
		for time.Now().Before(deadline) {
			st := state.Read(sid)
			if st.DecisionID != "" {
				ch <- st
				if d != "" {
					_ = decide.Send(st.DecisionID, d)
				}
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		ch <- state.SessionState{}
	}()
	return ch
}

func runPermission(sid, tool, input string) map[string]any {
	var out bytes.Buffer
	body := `{"session_id":"` + sid + `","cwd":"/w/app","tool_name":"` + tool + `","tool_input":` + input + `}`
	RunCLI("PermissionRequest", "claude", strings.NewReader(body), &out)
	var m map[string]any
	_ = json.Unmarshal(out.Bytes(), &m)
	return m
}

func behavior(m map[string]any) string {
	hso, _ := m["hookSpecificOutput"].(map[string]any)
	if hso == nil || hso["hookEventName"] != "PermissionRequest" {
		return ""
	}
	d, _ := hso["decision"].(map[string]any)
	b, _ := d["behavior"].(string)
	return b
}

func TestDecisionAllowFromNotch(t *testing.T) {
	decisionEnv(t, true, true)
	offered := answerWhenOffered(t, "dec-allow", decide.Allow)
	out := runPermission("dec-allow", "Bash", `{"command":"git push origin main","description":"Push"}`)
	if behavior(out) != "allow" {
		t.Fatalf("output = %v, want allow", out)
	}
	st := <-offered
	if st.DecisionTool != "Bash" || st.DecisionDetail != "git push origin main" || st.DecisionUntil == 0 {
		t.Fatalf("offer = %+v", st)
	}
	// Answered: the offer and the alert are gone, the agent is working again.
	after := state.Read("dec-allow")
	if after.DecisionID != "" || after.AttentionKind != "" || after.Status != "working" {
		t.Fatalf("state after allow = %+v", after)
	}
	if _, err := os.Stat(decide.SocketPath(st.DecisionID)); !os.IsNotExist(err) {
		t.Error("socket left behind")
	}
	b, _ := os.ReadFile(decide.LogPath())
	if !strings.Contains(string(b), `"outcome":"allow"`) || strings.Contains(string(b), "git push") {
		t.Errorf("decision log = %s", b)
	}
}

func TestDecisionDenyFromNotch(t *testing.T) {
	decisionEnv(t, true, true)
	answerWhenOffered(t, "dec-deny", decide.Deny)
	out := runPermission("dec-deny", "Edit", `{"file_path":"/w/app/main.go","old_string":"a","new_string":"b"}`)
	if behavior(out) != "deny" {
		t.Fatalf("output = %v, want deny", out)
	}
	d := out["hookSpecificOutput"].(map[string]any)["decision"].(map[string]any)
	if d["message"] == "" {
		t.Error("deny should tell Claude why")
	}
}

func TestDecisionTimeoutIsNoDecision(t *testing.T) {
	if testing.Short() {
		t.Skip("waits for the 5 s minimum timeout")
	}
	decisionEnv(t, true, true)
	offered := answerWhenOffered(t, "dec-late", "")
	start := time.Now()
	out := runPermission("dec-late", "Bash", `{"command":"make deploy"}`)
	if len(out) != 0 {
		t.Fatalf("output after timeout = %v, want {}", out)
	}
	if el := time.Since(start); el < 4*time.Second || el > 9*time.Second {
		t.Fatalf("waited %v, want about 5 s", el)
	}
	st := <-offered
	// Late answers find nothing to talk to.
	if err := decide.Send(st.DecisionID, decide.Allow); err == nil {
		t.Fatal("an answer after the timeout was accepted")
	}
	// The alert stays (the agent's own prompt is up now); the offer is gone.
	after := state.Read("dec-late")
	if after.DecisionID != "" || after.AttentionKind != "permission" {
		t.Fatalf("state after timeout = %+v", after)
	}
}

func TestDecisionNeverWaitsWhenItShouldNot(t *testing.T) {
	cases := []struct {
		name          string
		enabled, uiUp bool
		tool, input   string
	}{
		{"off by default", false, true, "Bash", `{"command":"ls"}`},
		{"VibeNotch not running", true, false, "Bash", `{"command":"ls"}`},
		{"question tool", true, true, "AskUserQuestion", `{"questions":[{"question":"Which?"}]}`},
		{"plan approval", true, true, "ExitPlanMode", `{"plan":"x"}`},
		{"too long to show", true, true, "Bash", `{"command":"` + strings.Repeat("x", maxDecisionDetail+1) + `"}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			decisionEnv(t, c.enabled, c.uiUp)
			start := time.Now()
			out := runPermission("dec-skip", c.tool, c.input)
			if len(out) != 0 {
				t.Fatalf("output = %v, want {}", out)
			}
			if time.Since(start) > 2*time.Second {
				t.Fatal("the hook waited")
			}
			if st := state.Read("dec-skip"); st.DecisionID != "" {
				t.Fatalf("offered a decision: %+v", st)
			}
		})
	}
}

func TestOtherAgentsNeverWait(t *testing.T) {
	decisionEnv(t, true, true)
	var out bytes.Buffer
	RunCLI("PermissionRequest", "codex", strings.NewReader(`{"session_id":"cx-dec","tool_name":"Bash","tool_input":{"command":"ls"}}`), &out)
	if strings.TrimSpace(out.String()) != "{}" {
		t.Fatalf("codex output = %q, want {}", out.String())
	}
}

func TestDecisionDetail(t *testing.T) {
	cases := []struct {
		tool string
		args map[string]any
		want string
		ok   bool
	}{
		{"Bash", map[string]any{"command": "rm -rf build", "description": "Clean"}, "rm -rf build", true},
		{"Write", map[string]any{"file_path": "/a/b.go", "content": "package b"}, "/a/b.go", true},
		{"WebFetch", map[string]any{"url": "https://example.com", "prompt": "x"}, "https://example.com", true},
		{"mcp__gh__create_issue", map[string]any{"title": "t", "body": "b"}, `{"body":"b","title":"t"}`, true},
		{"Monitor", map[string]any{"command": "tail -f x"}, "", false},
		// 6 lines of 44 fit VibeNotch's row; 265 characters need a 7th line,
		// and so do 7 short lines: no buttons, so no decision.
		{"Bash", map[string]any{"command": strings.Repeat("a", 264)}, strings.Repeat("a", 264), true},
		{"Bash", map[string]any{"command": strings.Repeat("a", 265)}, "", false},
		{"Bash", map[string]any{"command": "a\nb\nc\nd\ne\nf\ng"}, "", false},
	}
	for _, c := range cases {
		got, ok := decisionDetail(c.tool, c.args)
		if got != c.want || ok != c.ok {
			t.Errorf("decisionDetail(%s) = %q, %v; want %q, %v", c.tool, got, ok, c.want, c.ok)
		}
	}
}
