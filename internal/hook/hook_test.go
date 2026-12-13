package hook

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chauveaul/vibe-rpc/internal/state"
)

func TestOutputContracts(t *testing.T) {
	if got := OutputFor("PreToolUse", "antigravity"); got["decision"] != "allow" {
		t.Fatalf("Antigravity PreToolUse must be fail-closed allow, got %#v", got)
	}
	if got := OutputFor("PostToolUse", "antigravity"); len(got) != 0 {
		t.Fatalf("Antigravity PostToolUse should be empty {}, got %#v", got)
	}
	if got := OutputFor("PreToolUse", "claude"); got["continue"] != true {
		t.Fatalf("Claude Code PreToolUse must return continue:true, got %#v", got)
	}
	if got := OutputFor("Stop", "claude"); got["continue"] != true {
		t.Fatalf("Claude Code Stop must return continue:true, got %#v", got)
	}
}

func TestRunCLIAntigravityAndClaude(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("VIBE_RPC_STATE_DIR", tmp)
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	t.Setenv("VIBE_RPC_NO_AUTOSTART", "1")

	var out bytes.Buffer
	in := bytes.NewBufferString(`{"conversationId":"conv-1","workspacePaths":["/tmp/demo"],"hookEventName":"PreToolUse","toolCall":{"name":"edit_file","args":{"Path":"/tmp/demo/main.go"}}}`)
	RunCLI("PreToolUse", "antigravity", in, &out)
	if !strings.Contains(out.String(), `"decision":"allow"`) {
		t.Fatalf("unexpected stdout: %s", out.String())
	}

	st := state.Read("conv-1")
	if st.Source != "antigravity" || st.Status != "working" || st.CurrentTool != "edit_file" || st.CurrentFile != "main.go" {
		t.Fatalf("unexpected Antigravity state: %+v", st)
	}

	// Claude Code event
	out.Reset()
	inCC := bytes.NewBufferString(`{"session_id":"cc-1","cwd":"/tmp/demo2","tool_name":"Bash","tool_input":{"command":"git commit -m 'ship it'"}}`)
	RunCLI("PostToolUse", "claude", inCC, &out)
	var ack map[string]any
	if err := json.Unmarshal(out.Bytes(), &ack); err != nil || ack["continue"] != true {
		t.Fatalf("expected continue:true, got %s", out.String())
	}
	stCC := state.Read("cc-1")
	if stCC.Source != "claude" || stCC.JustShippedKind != "commit" {
		t.Fatalf("unexpected Claude state: %+v", stCC)
	}
	if _, err := os.Stat(filepath.Join(tmp, "state-conv-1.json")); err != nil {
		t.Fatalf("expected per-session state file: %v", err)
	}
}

func TestAttentionCapture(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("VIBE_RPC_STATE_DIR", tmp)
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	t.Setenv("VIBE_RPC_NO_AUTOSTART", "1")
	run := func(event, source, body string) {
		var out bytes.Buffer
		RunCLI(event, source, bytes.NewBufferString(body), &out)
	}

	run("Notification", "claude", `{"session_id":"cc-p","cwd":"/tmp/app","message":"Claude needs your permission to use Bash","notification_type":"permission_prompt"}`)
	st := state.Read("cc-p")
	if st.Status != "notification" || st.AttentionKind != "permission" || st.AttentionText != "Claude needs your permission to use Bash" {
		t.Fatalf("permission not captured: %+v", st)
	}

	// "waiting for your input" after a finished turn is not an alert.
	run("Notification", "claude", `{"session_id":"cc-i","cwd":"/tmp/app","message":"Claude is waiting for your input","notification_type":"idle_prompt"}`)
	if st := state.Read("cc-i"); st.AttentionKind != "idle" {
		t.Fatalf("idle prompt kind = %q", st.AttentionKind)
	}

	run("PreToolUse", "claude", `{"session_id":"cc-q","cwd":"/tmp/app","tool_name":"AskUserQuestion","tool_input":{"questions":[{"question":"Which database should we use?","options":[]},{"question":"Second?"}]}}`)
	st = state.Read("cc-q")
	if st.Status != "notification" || st.AttentionKind != "question" || st.AttentionText != "Which database should we use? (+1 more)" {
		t.Fatalf("Claude question not captured: %+v", st)
	}

	run("PreToolUse", "antigravity", `{"conversationId":"agy-q","workspacePaths":["/tmp/app"],"hookEventName":"PreToolUse","toolCall":{"name":"ask_question","args":{"Question":"Deploy to prod?"}}}`)
	if st := state.Read("agy-q"); st.AttentionKind != "question" || st.AttentionText != "Deploy to prod?" {
		t.Fatalf("Antigravity question not captured: %+v", st)
	}

	// Answering moves the session on, which clears the alert.
	run("PostToolUse", "claude", `{"session_id":"cc-p","cwd":"/tmp/app","tool_name":"Bash","tool_input":{"command":"ls"}}`)
	run("PreToolUse", "claude", `{"session_id":"cc-p","cwd":"/tmp/app","tool_name":"Read","tool_input":{"file_path":"/tmp/app/x.go"}}`)
	if st := state.Read("cc-p"); st.Status == "notification" {
		t.Fatalf("alert should clear once the agent continues: %+v", st)
	}
}

func TestQuestionTextSurvivesFollowUpPermissionNotification(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("VIBE_RPC_STATE_DIR", tmp)
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	t.Setenv("VIBE_RPC_NO_AUTOSTART", "1")
	var out bytes.Buffer
	RunCLI("PreToolUse", "claude", bytes.NewBufferString(`{"session_id":"cc-f","cwd":"/tmp/app","tool_name":"AskUserQuestion","tool_input":{"questions":[{"question":"Ship it?"}]}}`), &out)
	RunCLI("Notification", "claude", bytes.NewBufferString(`{"session_id":"cc-f","cwd":"/tmp/app","message":"Claude needs your permission","notification_type":"permission_prompt"}`), &out)
	if st := state.Read("cc-f"); st.AttentionKind != "question" || st.AttentionText != "Ship it?" {
		t.Fatalf("question text was overwritten: %+v", st)
	}
}

func TestOpenCodeEvents(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("VIBE_RPC_STATE_DIR", tmp)
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	t.Setenv("VIBE_RPC_NO_AUTOSTART", "1")
	run := func(event, body string) {
		var out bytes.Buffer
		RunCLI(event, "opencode", bytes.NewBufferString(body), &out)
	}
	run("PreToolUse", `{"session_id":"ses_1","cwd":"/w/api","model":"glm-5.3-flash-free","tool_name":"edit","tool_input":{"filePath":"/w/api/main.go"}}`)
	st := state.Read("ses_1")
	if st.Source != "opencode" || st.Status != "working" || st.CurrentFile != "main.go" || st.Model != "glm-5.3-flash-free" {
		t.Fatalf("tool event: %+v", st)
	}
	run("PreToolUse", `{"session_id":"ses_1","cwd":"/w/api","tool_name":"bash","tool_input":{"command":"go test ./..."}}`)
	if st := state.Read("ses_1"); st.CurrentTool != "bash" || st.Status != "working" {
		t.Fatalf("bash not recorded: %+v", st)
	}
	run("Notification", `{"session_id":"ses_1","cwd":"/w/api","message":"OpenCode needs permission: Run go test","notification_type":"permission_prompt"}`)
	if st := state.Read("ses_1"); st.Status != "notification" || st.AttentionKind != "permission" {
		t.Fatalf("permission: %+v", st)
	}
	run("PermissionReplied", `{"session_id":"ses_1","cwd":"/w/api"}`)
	if st := state.Read("ses_1"); st.Status == "notification" || st.AttentionKind != "" {
		t.Fatalf("permission reply should clear the alert: %+v", st)
	}
	run("PreToolUse", `{"session_id":"ses_1","cwd":"/w/api","tool_name":"question","tool_input":{"questions":[{"question":"Use Postgres?"}]}}`)
	if st := state.Read("ses_1"); st.AttentionKind != "question" || st.AttentionText != "Use Postgres?" {
		t.Fatalf("question: %+v", st)
	}
}

func TestCodexEvents(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("VIBE_RPC_STATE_DIR", tmp)
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	t.Setenv("VIBE_RPC_NO_AUTOSTART", "1")
	run := func(event, body string) string {
		var out bytes.Buffer
		RunCLI(event, "codex", bytes.NewBufferString(body), &out)
		return out.String()
	}
	// Codex must never get a decision back (an "allow" could skip its approval).
	if out := run("PreToolUse", `{"session_id":"cx1","cwd":"/w/api","model":"gpt-5.5-codex","hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"go test ./..."}}`); strings.TrimSpace(out) != "{}" {
		t.Fatalf("codex hook output = %q, want {}", out)
	}
	st := state.Read("cx1")
	if st.Source != "codex" || st.Status != "working" || st.CurrentTool != "Bash" || st.Model != "gpt-5.5-codex" {
		t.Fatalf("bash event: %+v", st)
	}
	run("PreToolUse", `{"session_id":"cx1","cwd":"/w/api","tool_name":"apply_patch","tool_input":{"input":"*** Begin Patch\n*** Update File: internal/server.go\n+x\n*** End Patch"}}`)
	if st := state.Read("cx1"); st.CurrentFile != "server.go" {
		t.Fatalf("apply_patch file = %q", st.CurrentFile)
	}
	run("PermissionRequest", `{"session_id":"cx1","cwd":"/w/api","tool_name":"Bash","tool_input":{"command":"rm -rf build","description":"Delete the build folder"}}`)
	st = state.Read("cx1")
	if st.Status != "notification" || st.AttentionKind != "permission" || st.AttentionText != "Codex needs your permission: Delete the build folder" {
		t.Fatalf("permission: %+v", st)
	}
	run("PostToolUse", `{"session_id":"cx1","cwd":"/w/api","tool_name":"Bash","tool_input":{"command":"rm -rf build"}}`)
	run("Stop", `{"session_id":"cx1","cwd":"/w/api","stop_hook_active":false}`)
	if st := state.Read("cx1"); st.Status == "notification" {
		t.Fatalf("approval should clear the alert: %+v", st)
	}
}

// A Claude Code session first seen after SessionStart must not inherit the
// default Antigravity model ("gemini") from a freshly created state file.
func TestClaudeSessionFirstSeenMidStreamModel(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("VIBE_RPC_STATE_DIR", tmp)
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	t.Setenv("VIBE_RPC_NO_AUTOSTART", "1")
	var out bytes.Buffer
	RunCLI("PreToolUse", "claude", bytes.NewBufferString(`{"session_id":"cc-mid","cwd":"/tmp/app","tool_name":"Bash","tool_input":{"command":"ls"}}`), &out)
	if st := state.Read("cc-mid"); st.Model != "claude" {
		t.Fatalf("model = %q, want claude", st.Model)
	}
	// Codex too: it must not show up as Gemini.
	RunCLI("UserPromptSubmit", "codex", bytes.NewBufferString(`{"session_id":"cx-mid","cwd":"/tmp/app","prompt":"hi"}`), &out)
	if st := state.Read("cx-mid"); st.Model != "codex" {
		t.Fatalf("codex model = %q, want codex", st.Model)
	}
	// An Antigravity session keeps its default.
	RunCLI("PreToolUse", "antigravity", bytes.NewBufferString(`{"conversationId":"agy-mid","workspacePaths":["/tmp/app"],"hookEventName":"PreToolUse","toolCall":{"name":"view_file","args":{}}}`), &out)
	if st := state.Read("agy-mid"); st.Model != "gemini" {
		t.Fatalf("antigravity model = %q, want gemini", st.Model)
	}
}

// Stop on a busy session records when the turn finished and how long it ran;
// a repeated Stop on an idle session, or a failed stop, doesn't.
func TestStopRecordsFinishedTurn(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("VIBE_RPC_STATE_DIR", tmp)
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	t.Setenv("VIBE_RPC_NO_AUTOSTART", "1")
	body := `{"session_id":"cc-stop","cwd":"/tmp/app"}`
	ProcessEvent("UserPromptSubmit", mustPayload(t, body), 1_000_000, "claude")
	ProcessEvent("Stop", mustPayload(t, body), 1_045_000, "claude")
	st := state.Read("cc-stop")
	if st.Status != "idle" || st.LastStop != 1_045_000 || st.LastTurnMs != 45_000 {
		t.Fatalf("after Stop: status=%q lastStop=%d turn=%d", st.Status, st.LastStop, st.LastTurnMs)
	}
	ProcessEvent("Stop", mustPayload(t, body), 1_050_000, "claude")
	if st := state.Read("cc-stop"); st.LastStop != 1_045_000 {
		t.Fatalf("repeated Stop on an idle session moved lastStop to %d", st.LastStop)
	}
	ProcessEvent("UserPromptSubmit", mustPayload(t, body), 1_060_000, "claude")
	ProcessEvent("StopFailure", mustPayload(t, body), 1_070_000, "claude")
	if st := state.Read("cc-stop"); st.LastStop != 1_045_000 {
		t.Fatalf("StopFailure counted as a finished turn: lastStop=%d", st.LastStop)
	}
}

// Antigravity's loop also stops while commands it sent to the background run
// (fullyIdle false) and resumes the same prompt later: only the real end of the
// prompt is a finished turn, and a cancel isn't one.
func TestAntigravityStopOnlyFinishesWhenFullyIdle(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("VIBE_RPC_STATE_DIR", tmp)
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	t.Setenv("VIBE_RPC_NO_AUTOSTART", "1")
	body := func(extra string) Payload {
		return mustPayload(t, `{"conversationId":"agy-bg","workspacePaths":["/w/app"],"lastUserInput":"run the tests"`+extra+`}`)
	}
	ProcessEvent("PreInvocation", body(`,"invocationNum":0`), 1_000_000, "antigravity")
	ProcessEvent("Stop", body(`,"terminationReason":"NO_TOOL_CALL","fullyIdle":false`), 1_030_000, "antigravity")
	if st := state.Read("agy-bg"); st.LastStop != 0 || st.Status != "idle" {
		t.Fatalf("background pause counted as finished: status=%q lastStop=%d", st.Status, st.LastStop)
	}
	// The background command finished; the agent picks the prompt back up.
	ProcessEvent("PreInvocation", body(`,"invocationNum":3`), 1_060_000, "antigravity")
	ProcessEvent("Stop", body(`,"terminationReason":"NO_TOOL_CALL","fullyIdle":true`), 1_090_000, "antigravity")
	if st := state.Read("agy-bg"); st.LastStop != 1_090_000 || st.LastTurnMs != 90_000 {
		t.Fatalf("real end: lastStop=%d turn=%d", st.LastStop, st.LastTurnMs)
	}
	ProcessEvent("PreInvocation", mustPayload(t, `{"conversationId":"agy-bg","workspacePaths":["/w/app"],"lastUserInput":"now deploy"}`), 1_100_000, "antigravity")
	ProcessEvent("Stop", body(`,"terminationReason":"USER_CANCELED","fullyIdle":true`), 1_150_000, "antigravity")
	if st := state.Read("agy-bg"); st.LastStop != 1_090_000 || st.Status != "idle" {
		t.Fatalf("cancel counted as finished: status=%q lastStop=%d", st.Status, st.LastStop)
	}
}

// Antigravity tool calls remember what a CLI confirmation would be about,
// until the call ends.
func TestAntigravityPendingToolText(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("VIBE_RPC_STATE_DIR", tmp)
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	t.Setenv("VIBE_RPC_NO_AUTOSTART", "1")
	ProcessEvent("PreToolUse", mustPayload(t, `{"conversationId":"agy-p","workspacePaths":["/w/app"],"toolCall":{"name":"run_command","args":{"CommandLine":"cd web && npm test"}}}`), 1_000_000, "antigravity")
	if st := state.Read("agy-p"); st.PendingToolText != "Antigravity needs your permission: cd web && npm test" || st.ToolStartedAt != 1_000_000 {
		t.Fatalf("pending = %q toolStartedAt=%d", st.PendingToolText, st.ToolStartedAt)
	}
	ProcessEvent("PostToolUse", mustPayload(t, `{"conversationId":"agy-p","workspacePaths":["/w/app"],"toolCall":{"name":"run_command","args":{}}}`), 1_001_000, "antigravity")
	if st := state.Read("agy-p"); st.PendingToolText != "" {
		t.Fatalf("PostToolUse left pending text %q", st.PendingToolText)
	}
	ProcessEvent("PreToolUse", mustPayload(t, `{"conversationId":"agy-p","workspacePaths":["/w/app"],"toolCall":{"name":"call_mcp_tool","args":{"ServerName":"octopusmap","ToolName":"update_task"}}}`), 1_002_000, "antigravity")
	if st := state.Read("agy-p"); st.PendingToolText != "Antigravity needs your permission: octopusmap/update_task" {
		t.Fatalf("mcp pending = %q", st.PendingToolText)
	}
}

func mustPayload(t *testing.T, s string) Payload {
	t.Helper()
	var p Payload
	if err := json.Unmarshal([]byte(s), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCopilotEvents(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("VIBE_RPC_STATE_DIR", tmp)
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	t.Setenv("VIBE_RPC_NO_AUTOSTART", "1")
	run := func(event, body string) string {
		var out bytes.Buffer
		RunCLI(event, "copilot", bytes.NewBufferString(body), &out)
		return out.String()
	}
	run("SessionStart", `{"hook_event_name":"SessionStart","session_id":"cp1","timestamp":"2026-11-28T15:00:00.000Z","cwd":"/w/web","source":"new"}`)
	if st := state.Read("cp1"); st.Source != "copilot" || st.Model != "copilot" {
		t.Fatalf("start: %+v", st)
	}
	run("UserPromptSubmit", `{"session_id":"cp1","cwd":"/w/web","prompt":"fix it"}`)
	// Copilot reads permissionDecision from PreToolUse output: stay a no-op.
	if out := run("PreToolUse", `{"session_id":"cp1","cwd":"/w/web","tool_name":"bash","tool_input":{"command":"npm test","description":"Run tests"}}`); strings.TrimSpace(out) != "{}" {
		t.Fatalf("copilot hook output = %q, want {}", out)
	}
	st := state.Read("cp1")
	if st.Status != "working" || st.CurrentTool != "bash" || st.Messages != 1 {
		t.Fatalf("bash: %+v", st)
	}
	// Tool input may arrive JSON-encoded, or as apply_patch's bare patch text.
	run("PreToolUse", `{"session_id":"cp1","cwd":"/w/web","tool_name":"view","tool_input":"{\"path\":\"/w/web/src/app.ts\"}"}`)
	if st := state.Read("cp1"); st.CurrentFile != "app.ts" || len(st.FilesRead) != 1 {
		t.Fatalf("view: %+v", st)
	}
	run("PreToolUse", `{"session_id":"cp1","cwd":"/w/web","tool_name":"apply_patch","tool_input":"*** Begin Patch\n*** Update File: src/server.ts\n+x\n*** End Patch"}`)
	if st := state.Read("cp1"); st.CurrentFile != "server.ts" {
		t.Fatalf("apply_patch file = %q", st.CurrentFile)
	}
	run("PostToolUse", `{"session_id":"cp1","cwd":"/w/web","tool_name":"edit","tool_input":{"path":"/w/web/src/app.ts","old_str":"a","new_str":"b"}}`)
	if st := state.Read("cp1"); len(st.FilesEdited) != 1 || st.CurrentTool != "" {
		t.Fatalf("edit: %+v", st)
	}

	// A finished shell command isn't a reason to raise the notch.
	run("Notification", `{"session_id":"cp1","cwd":"/w/web","message":"Shell command completed","notification_type":"shell_completion"}`)
	if st := state.Read("cp1"); st.Status == "notification" {
		t.Fatalf("shell completion raised an alert: %+v", st)
	}
	run("Notification", `{"session_id":"cp1","cwd":"/w/web","message":"Allow bash: rm -rf dist?","notification_type":"permission_prompt"}`)
	st = state.Read("cp1")
	if st.Status != "notification" || st.AttentionKind != "permission" || st.AttentionText != "Allow bash: rm -rf dist?" {
		t.Fatalf("permission: %+v", st)
	}
	run("PreToolUse", `{"session_id":"cp1","cwd":"/w/web","tool_name":"ask_user","tool_input":{"question":"Which port?","choices":["3000","8080"]}}`)
	if st := state.Read("cp1"); st.AttentionKind != "question" || st.AttentionText != "Which port?" {
		t.Fatalf("ask_user: %+v", st)
	}
	run("Stop", `{"session_id":"cp1","cwd":"/w/web","stopReason":"end_turn"}`)
	if st := state.Read("cp1"); st.Status != "idle" || st.LastStop == 0 {
		t.Fatalf("stop: %+v", st)
	}
	run("SessionEnd", `{"session_id":"cp1","cwd":"/w/web","reason":"user_exit"}`)
	if st := state.Read("cp1"); st.Status != "stale" || !st.AgentClosed {
		t.Fatalf("end: %+v", st)
	}
}

func TestJcodeEvents(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("VIBE_RPC_STATE_DIR", tmp)
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	t.Setenv("VIBE_RPC_NO_AUTOSTART", "1")

	run := func(event, stdin string, env map[string]string) string {
		for _, k := range []string{
			"JCODE_HOOK_EVENT", "JCODE_HOOK_SESSION_ID", "JCODE_HOOK_CWD",
			"JCODE_HOOK_MODEL", "JCODE_HOOK_SOURCE", "JCODE_HOOK_TOOL_NAME",
			"JCODE_HOOK_TOOL_INPUT", "JCODE_HOOK_TOUCHED_PATHS", "JCODE_HOOK_STATUS",
			"JCODE_HOOK_ERROR", "JCODE_HOOK_DURATION_MS", "JCODE_HOOK_PAYLOAD",
		} {
			t.Setenv(k, env[k])
		}
		var out bytes.Buffer
		RunCLI(event, "jcode", bytes.NewBufferString(stdin), &out)
		return out.String()
	}

	run("SessionStart", "", map[string]string{
		"JCODE_HOOK_SESSION_ID": "jc1",
		"JCODE_HOOK_CWD":        "/w/rust-app",
		"JCODE_HOOK_MODEL":      "claude-opus-4-6",
		"JCODE_HOOK_SOURCE":     "create",
	})
	if st := state.Read("jc1"); st.Source != "jcode" || st.Model != "claude-opus-4-6" || st.Cwd != "/w/rust-app" {
		t.Fatalf("start: %+v", st)
	}

	run("UserPromptSubmit", "", map[string]string{
		"JCODE_HOOK_SESSION_ID": "jc1",
		"JCODE_HOOK_CWD":        "/w/rust-app",
		"JCODE_HOOK_MODEL":      "claude-opus-4-6",
		"JCODE_HOOK_SOURCE":     "chat",
	})
	if st := state.Read("jc1"); st.Status != "thinking" || st.Messages != 1 {
		t.Fatalf("turn_start: %+v", st)
	}

	// pre_tool passes full tool input JSON on stdin and reads {} as allow.
	out := run("PreToolUse", `{"file_path":"/w/rust-app/src/main.rs"}`, map[string]string{
		"JCODE_HOOK_SESSION_ID": "jc1",
		"JCODE_HOOK_CWD":        "/w/rust-app",
		"JCODE_HOOK_TOOL_NAME":  "read",
	})
	if strings.TrimSpace(out) != "{}" {
		t.Fatalf("jcode pre_tool output = %q, want {}", out)
	}
	if st := state.Read("jc1"); st.Status != "working" || st.CurrentFile != "main.rs" || len(st.FilesRead) != 1 {
		t.Fatalf("read: %+v", st)
	}

	// post_tool carries touched_paths and bash command in env.
	run("PostToolUse", "", map[string]string{
		"JCODE_HOOK_SESSION_ID":    "jc1",
		"JCODE_HOOK_CWD":           "/w/rust-app",
		"JCODE_HOOK_TOOL_NAME":     "edit",
		"JCODE_HOOK_TOUCHED_PATHS": "/w/rust-app/src/lib.rs\n/w/rust-app/src/other.rs",
		"JCODE_HOOK_STATUS":        "ok",
	})
	if st := state.Read("jc1"); len(st.FilesEdited) != 1 || st.FilesEdited[0] != state.FileToken("/w/rust-app/src/lib.rs") {
		t.Fatalf("edit: %+v", st)
	}

	// turn_end with STATUS=ok records LastStop and idle status.
	run("Stop", "", map[string]string{
		"JCODE_HOOK_SESSION_ID":  "jc1",
		"JCODE_HOOK_CWD":         "/w/rust-app",
		"JCODE_HOOK_STATUS":      "ok",
		"JCODE_HOOK_DURATION_MS": "15000",
	})
	if st := state.Read("jc1"); st.Status != "idle" || st.LastStop == 0 {
		t.Fatalf("turn_end ok: %+v", st)
	}

	// turn_end with STATUS=error promotes to StopFailure and does not record a finished turn.
	prevStop := state.Read("jc1").LastStop
	run("UserPromptSubmit", "", map[string]string{"JCODE_HOOK_SESSION_ID": "jc1", "JCODE_HOOK_CWD": "/w/rust-app"})
	run("Stop", "", map[string]string{
		"JCODE_HOOK_SESSION_ID": "jc1",
		"JCODE_HOOK_CWD":        "/w/rust-app",
		"JCODE_HOOK_STATUS":     "error",
	})
	if st := state.Read("jc1"); st.Status != "idle" || st.LastStop != prevStop {
		t.Fatalf("turn_end error updated lastStop: %+v", st)
	}

	run("SessionEnd", "", map[string]string{
		"JCODE_HOOK_SESSION_ID": "jc1",
		"JCODE_HOOK_CWD":        "/w/rust-app",
	})
	if st := state.Read("jc1"); st.Status != "stale" || !st.AgentClosed {
		t.Fatalf("session_end: %+v", st)
	}
}

func TestHookPrivacyMinimization(t *testing.T) {
	tmp := t.TempDir()
	stateDir := filepath.Join(tmp, "state")
	cfgPath := filepath.Join(tmp, "config.json")
	t.Setenv("VIBE_RPC_STATE_DIR", stateDir)
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	t.Setenv("VIBE_RPC_CONFIG", cfgPath)
	t.Setenv("VIBE_RPC_NO_AUTOSTART", "1")

	if err := os.WriteFile(cfgPath, []byte(`{"triggers":[{"match":"go test","details":"Running tests","state":"{project}"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}

	run := func(event, body string) {
		var out bytes.Buffer
		RunCLI(event, "claude", bytes.NewBufferString(body), &out)
	}

	run("PreToolUse", `{"session_id":"priv1","cwd":"/Users/alice/secret-client","transcript_path":"/Users/alice/.claude/t.jsonl","tool_name":"Bash","tool_input":{"command":"API_KEY=hunter2 go test ./..."}}`)
	st := state.Read("priv1")
	if st.MatchedTrigger == nil || st.MatchedTrigger.Details != "Running tests" {
		t.Fatalf("expected in-memory trigger match, got %+v", st.MatchedTrigger)
	}

	rawState, err := os.ReadFile(filepath.Join(stateDir, "state-priv1.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"API_KEY", "hunter2", "go test"} {
		if strings.Contains(string(rawState), secret) {
			t.Fatalf("state file leaked raw command fragment %q: %s", secret, rawState)
		}
	}

	// File paths in FilesEdited are hashed tokens, not plaintext paths.
	run("PostToolUse", `{"session_id":"priv1","cwd":"/Users/alice/secret-client","tool_name":"Edit","tool_input":{"file_path":"/Users/alice/secret-client/internal/secret.go"}}`)
	rawState, _ = os.ReadFile(filepath.Join(stateDir, "state-priv1.json"))
	if strings.Contains(string(rawState), "secret.go") && strings.Contains(string(rawState), "/Users/alice/secret-client/internal/secret.go") {
		t.Fatalf("state file leaked full edited path: %s", rawState)
	}

	// AttentionText clears when the turn finishes.
	run("Notification", `{"session_id":"priv1","cwd":"/Users/alice/secret-client","message":"Allow secret command?","notification_type":"permission_prompt"}`)
	if st := state.Read("priv1"); st.AttentionText == "" {
		t.Fatal("expected attention text to be set")
	}
	run("PreCompact", `{"session_id":"priv1","cwd":"/Users/alice/secret-client","trigger":"auto"}`)

	// events.jsonl records only event type and timestamp (no cwd or trigger).
	eventsPath := filepath.Join(tmp, "data", "events.jsonl")
	rawEvents, err := os.ReadFile(eventsPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawEvents), "secret-client") || strings.Contains(string(rawEvents), `"cwd"`) || strings.Contains(string(rawEvents), `"trigger"`) {
		t.Fatalf("events.jsonl leaked cwd/trigger: %s", rawEvents)
	}

	run("Stop", `{"session_id":"priv1","cwd":"/Users/alice/secret-client"}`)
	if st := state.Read("priv1"); st.AttentionText != "" || st.AttentionKind != "" {
		t.Fatalf("expected attention cleared on Stop, got kind=%q text=%q", st.AttentionKind, st.AttentionText)
	}

	// SessionEnd wipes transient metadata.
	run("SessionEnd", `{"session_id":"priv1","cwd":"/Users/alice/secret-client"}`)
	st = state.Read("priv1")
	if st.Cwd != "" || st.TranscriptPath != "" || len(st.FilesEdited) != 0 || st.MatchedTrigger != nil {
		t.Fatalf("expected SessionEnd to wipe transient fields, got %+v", st)
	}

	// Permissions are owner-only (0700 dir, 0600 files).
	if info, err := os.Stat(stateDir); err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("state dir perm = %v (err=%v), want 0700", info.Mode().Perm(), err)
	}
	if info, err := os.Stat(filepath.Join(stateDir, "state-priv1.json")); err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("state file perm = %v (err=%v), want 0600", info.Mode().Perm(), err)
	}
	if info, err := os.Stat(eventsPath); err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("events file perm = %v (err=%v), want 0600", info.Mode().Perm(), err)
	}
}

func TestPermissionConfirmationAlerts(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("VIBE_RPC_STATE_DIR", filepath.Join(tmp, "state"))
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	t.Setenv("VIBE_RPC_NO_AUTOSTART", "1")

	run := func(event, source, body string) string {
		var out bytes.Buffer
		RunCLI(event, source, bytes.NewBufferString(body), &out)
		return strings.TrimSpace(out.String())
	}

	// Claude Code PermissionRequest returns {} (neutral pass-through) and raises permission alert.
	out := run("PermissionRequest", "claude", `{"session_id":"cc-perm","cwd":"/w/app","tool_name":"Bash","tool_input":{"command":"git push origin main"}}`)
	if out != "{}" {
		t.Fatalf("claude PermissionRequest output = %q, want {}", out)
	}
	st := state.Read("cc-perm")
	if st.Status != "notification" || st.AttentionKind != "permission" || !strings.Contains(st.AttentionText, "git push origin main") || st.AttentionAfter != 0 {
		t.Fatalf("claude PermissionRequest state = %+v", st)
	}
	origTs := st.LastNotification

	// Generic Notification right after PermissionRequest must preserve the richer command text & timestamp.
	run("Notification", "claude", `{"session_id":"cc-perm","cwd":"/w/app","notification_type":"permission_prompt","message":"Claude needs your permission to use Bash"}`)
	st = state.Read("cc-perm")
	if st.AttentionText != "Claude needs your permission: git push origin main" || st.LastNotification != origTs {
		t.Fatalf("Notification clobbered PermissionRequest: text=%q ts=%d (want %d)", st.AttentionText, st.LastNotification, origTs)
	}

	// A late-arriving PreToolUse right after PermissionRequest must not wipe the fresh permission alert.
	run("PreToolUse", "claude", `{"session_id":"cc-perm","cwd":"/w/app","tool_name":"Bash","tool_input":{"command":"git push origin main"}}`)
	st = state.Read("cc-perm")
	if st.Status != "notification" || st.AttentionKind != "permission" {
		t.Fatalf("late PreToolUse wiped permission alert: %+v", st)
	}

	// PostToolUse clears the alert and returns status from notification to working.
	run("PostToolUse", "claude", `{"session_id":"cc-perm","cwd":"/w/app","tool_name":"Bash","tool_input":{"command":"git push origin main"}}`)
	st = state.Read("cc-perm")
	if st.Status != "working" || st.AttentionKind != "" || st.AttentionText != "" || st.AttentionAfter != 0 {
		t.Fatalf("PostToolUse did not clear permission alert: %+v", st)
	}

	// Antigravity run_command with BypassSandbox sets a delayed permission alert.
	out = run("PreToolUse", "antigravity", `{"conversationId":"agy-perm","workspacePaths":["/w/app"],"toolCall":{"name":"run_command","args":{"CommandLine":"brew upgrade vibe-rpc","BypassSandbox":true}}}`)
	if !strings.Contains(out, `"decision":"allow"`) {
		t.Fatalf("antigravity PreToolUse output = %q", out)
	}
	st = state.Read("agy-perm")
	if st.Status != "working" || st.AttentionKind != "permission" || !strings.Contains(st.AttentionText, "brew upgrade vibe-rpc") || st.AttentionAfter <= st.LastNotification {
		t.Fatalf("antigravity BypassSandbox state = %+v", st)
	}
	run("PostToolUse", "antigravity", `{"conversationId":"agy-perm","workspacePaths":["/w/app"],"toolCall":{"name":"run_command","args":{"CommandLine":"brew upgrade vibe-rpc"}}}`)
	st = state.Read("agy-perm")
	if st.AttentionKind != "" || st.AttentionAfter != 0 {
		t.Fatalf("antigravity PostToolUse did not clear heuristic alert: %+v", st)
	}

	// Copilot notification matching approval/confirm in message raises permission alert.
	run("Notification", "copilot", `{"session_id":"cp-perm","cwd":"/w/app","notification_type":"tool_event","message":"Please confirm running deploy.sh"}`)
	st = state.Read("cp-perm")
	if st.Status != "notification" || st.AttentionKind != "permission" {
		t.Fatalf("copilot confirmation state = %+v", st)
	}
}

// jcode runs its observers detached, so events can be processed out of order.
func TestJcodeOutOfOrderObservers(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("VIBE_RPC_STATE_DIR", tmp)
	t.Setenv("VIBE_RPC_DATA_DIR", filepath.Join(tmp, "data"))
	t.Setenv("VIBE_RPC_NO_AUTOSTART", "1")

	const sid = "session_dromedary_1"
	in := Payload{SessionIDSnake: sid, Cwd: "/w/app", ModelName: "claude-opus-5-5"}
	t0 := int64(1_796_462_887_471)

	// turn_start lands before session_start (same millisecond): keep the turn.
	ProcessEvent("UserPromptSubmit", in, t0, "jcode")
	ProcessEvent("SessionStart", in, t0, "jcode")
	s := state.Read(sid)
	if s.Status != "thinking" || s.Messages != 1 || s.SessionStart != t0 || s.Model != "claude-opus-5-5" {
		t.Fatalf("SessionStart wiped the racing turn: %+v", s)
	}

	// A late Stop from before the next (auto-poke) turn must not idle it.
	ProcessEvent("UserPromptSubmit", in, t0+5_000, "jcode")
	ProcessEvent("Stop", in, t0+4_999, "jcode")
	if s = state.Read(sid); s.Status != "thinking" || s.LastStop != 0 {
		t.Fatalf("stale Stop idled a newer turn: %+v", s)
	}

	// SessionEnd then a straggling Stop/PostToolUse: stay closed, no zombie.
	ProcessEvent("SessionEnd", in, t0+9_000, "jcode")
	ProcessEvent("Stop", in, t0+9_001, "jcode")
	ProcessEvent("PostToolUse", Payload{SessionIDSnake: sid, ToolNameSnake: "bash"}, t0+9_002, "jcode")
	if s = state.Read(sid); !s.AgentClosed || s.Status != "stale" {
		t.Fatalf("straggler reopened a closed session: %+v", s)
	}

	// A real new session start later still resets cleanly.
	ProcessEvent("SessionStart", in, t0+60_000, "jcode")
	if s = state.Read(sid); s.AgentClosed || s.Status != "idle" || s.Messages != 0 || s.SessionStart != t0+60_000 {
		t.Fatalf("resume after close did not reset: %+v", s)
	}
}
