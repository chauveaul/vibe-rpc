package hook

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/gitinfo"
	"github.com/chauveaul/vibe-rpc/internal/paths"
	"github.com/chauveaul/vibe-rpc/internal/proc"
	"github.com/chauveaul/vibe-rpc/internal/ships"
	"github.com/chauveaul/vibe-rpc/internal/state"
)

type ToolCall struct {
	ID   string         `json:"id"`
	Name string         `json:"name"`
	Args map[string]any `json:"args"`
}

type Payload struct {
	// Antigravity fields (camelCase)
	ConversationID        string   `json:"conversationId"`
	WorkspacePaths        []string `json:"workspacePaths"`
	TranscriptPath        string   `json:"transcriptPath"`
	ArtifactDirectoryPath string   `json:"artifactDirectoryPath"`
	ModelName             string   `json:"modelName"`
	LastUserInput         string   `json:"lastUserInput"`
	HookEventName         string   `json:"hookEventName"`
	InvocationNum         int      `json:"invocationNum"`
	ToolCall              ToolCall `json:"toolCall"`
	Error                 string   `json:"error"`
	TerminationReason     string   `json:"terminationReason"` // Stop: NO_TOOL_CALL | USER_CANCELED | ERROR | …
	// Stop: false while background commands the agent started are still
	// running; the agent picks the turn back up when they finish.
	FullyIdle *bool `json:"fullyIdle"`

	// Claude Code fields (snake_case)
	SessionIDSnake      string `json:"session_id"`
	SessionIDCamel      string `json:"sessionId"`
	TranscriptPathSnake string `json:"transcript_path"`
	Cwd                 string `json:"cwd"`
	Source              string `json:"source"`
	ToolNameSnake       string `json:"tool_name"`
	ToolNameCamel       string `json:"toolName"`
	ToolInputSnake      any    `json:"tool_input"` // object, or a string (Copilot's apply_patch)
	ToolInputCamel      any    `json:"toolInput"`
	ToolArgsCamel       any    `json:"toolArgs"` // Copilot's camelCase payload
	Trigger             string `json:"trigger"`
	Message             string `json:"message"`           // Notification
	NotificationType    string `json:"notification_type"` // Notification: permission_prompt | idle_prompt | …
	Matcher             string `json:"matcher"`
	ModelRaw            any    `json:"model"`
	DurationMs          int64  `json:"duration_ms"` // jcode turn_end
}

var (
	readTools = map[string]bool{
		"read_file": true, "view_file": true, "view_file_outline": true,
		"view_code_item": true, "Read": true, "NotebookEdit": true,
		"view": true, // Copilot CLI
		"read": true, // jcode
	}
	editTools = map[string]bool{
		"write_file": true, "edit_file": true, "replace_file_content": true,
		"multi_replace_file_content": true, "write_to_file": true,
		"Write": true, "Edit": true, "MultiEdit": true, "NotebookEdit": true,
		"edit": true, "create": true, // Copilot CLI
		"write": true, "multiedit": true, "patch": true, "apply_patch": true, // jcode
	}
)

// EnsureDaemonFn is wired by cmd/vibe-rpc so hook.go stays decoupled from daemon spawning.
var EnsureDaemonFn func(autostart bool)

func appendEvent(eventType string, ts int64) {
	p := paths.EventsLogPath()
	_ = paths.EnsurePrivateDir(filepath.Dir(p))
	if info, err := os.Stat(p); err == nil && info.Size() > 5*1024*1024 {
		_ = os.Rename(p, p+".1")
	}
	b, err := json.Marshal(struct {
		Type string `json:"type"`
		Ts   int64  `json:"ts"`
	}{Type: eventType, Ts: ts})
	if err != nil {
		return
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.Write(append(b, '\n'))
	_ = f.Close()
}

func promptSig(text string) string {
	if text == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:16])
}

func matchTrigger(shellCmd string, triggers []config.TriggerConfig) *state.TriggerFrame {
	if shellCmd == "" || len(triggers) == 0 {
		return nil
	}
	for _, t := range triggers {
		if t.Match == "" {
			continue
		}
		re, err := regexp.Compile("(?i)" + t.Match)
		if err == nil && re.MatchString(shellCmd) {
			return &state.TriggerFrame{
				Details:        t.Details,
				State:          t.State,
				LargeImageText: t.LargeImageText,
			}
		}
	}
	return nil
}

func extractCwd(in Payload) string {
	if in.Cwd != "" {
		return in.Cwd
	}
	if len(in.WorkspacePaths) > 0 && in.WorkspacePaths[0] != "" {
		return in.WorkspacePaths[0]
	}
	return ""
}

func extractModel(in Payload) string {
	raw := in.ModelName
	if raw == "" && in.ModelRaw != nil {
		switch m := in.ModelRaw.(type) {
		case string:
			raw = m
		case map[string]any:
			if id, ok := m["id"].(string); ok {
				raw = id
			}
		}
	}
	if raw == "" || strings.EqualFold(raw, "auto") {
		return ""
	}
	return raw
}

func extractTool(in Payload) (string, map[string]any) {
	name := in.ToolCall.Name
	if name == "" {
		name = in.ToolNameSnake
	}
	if name == "" {
		name = in.ToolNameCamel
	}
	if name == "" {
		name = "tool"
	}
	args := in.ToolCall.Args
	for _, raw := range []any{in.ToolInputSnake, in.ToolInputCamel, in.ToolArgsCamel} {
		if args != nil {
			break
		}
		args = toolArgsMap(raw)
	}
	if args == nil {
		args = map[string]any{}
	}
	return name, args
}

// toolArgsMap reads tool input given as an object, as a JSON-encoded object,
// or as a bare string (Copilot's apply_patch body), which becomes "input".
func toolArgsMap(raw any) map[string]any {
	switch v := raw.(type) {
	case map[string]any:
		return v
	case string:
		if v == "" {
			return nil
		}
		var m map[string]any
		if json.Unmarshal([]byte(v), &m) == nil && m != nil {
			return m
		}
		return map[string]any{"input": v}
	}
	return nil
}

func strArg(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

func maybeAutostart() {
	if os.Getenv("VIBE_RPC_NO_AUTOSTART") == "1" || EnsureDaemonFn == nil {
		return
	}
	cfg := config.Load()
	EnsureDaemonFn(cfg.IsAutostart())
}

// OutputFor returns the exact JSON stdout payload required by the calling host.
// It never approves a permission prompt: answers from VibeNotch replace it
// with DecisionOutput (decision.go, which also tabulates each agent's
// decision format).
//   - Claude Code expects {"continue":true}.
//   - Antigravity PreToolUse is fail-closed and REQUIRES {"decision":"allow"}.
//   - All other Antigravity events expect {}.
func OutputFor(event, source string) map[string]any {
	if source == "claude" {
		// PermissionRequest expects {} for a neutral pass-through so Claude Code
		// always shows the interactive prompt rather than inferring a decision.
		if event == "PermissionRequest" {
			return map[string]any{}
		}
		return map[string]any{"continue": true}
	}
	// Codex reads decisions from hook output (an "allow" could skip its
	// approval prompt), and OpenCode's plugin ignores output: stay a no-op.
	// Copilot CLI and jcode read decisions from PreToolUse output: same.
	if source == "codex" || source == "opencode" || source == "copilot" || source == "jcode" {
		return map[string]any{}
	}
	if event == "PreToolUse" {
		return map[string]any{"decision": "allow"}
	}
	return map[string]any{}
}

func ProcessEvent(event string, in Payload, nowMs int64, explicitSource string) {
	if nowMs == 0 {
		nowMs = time.Now().UnixMilli()
	}
	sid := in.ConversationID
	if sid == "" {
		sid = in.SessionIDSnake
	}
	if sid == "" {
		sid = in.SessionIDCamel
	}
	source := explicitSource
	if source == "" {
		if in.ConversationID != "" {
			source = "antigravity"
		} else if in.SessionIDSnake != "" {
			source = "claude"
		} else {
			source = "antigravity"
		}
	}

	cwd := extractCwd(in)
	model := extractModel(in)
	tpath := in.TranscriptPath
	if tpath == "" {
		tpath = in.TranscriptPathSnake
	}

	if sid != "" && cwd != "" {
		state.RecordSessionCwd(sid, cwd, "")
	}

	update := func(fn func(s *state.SessionState, stale bool)) {
		_, _ = state.Update(sid, func(s *state.SessionState) {
			stale := nowMs < s.LastEventAt
			if !stale {
				s.LastEventAt = nowMs
			}
			if cwd != "" {
				s.Cwd = cwd
			}
			if tpath != "" {
				s.TranscriptPath = tpath
			}
			if model != "" {
				s.Model = model
			} else if s.Model == "gemini" && source != "antigravity" {
				// A session first seen mid-stream (resumed, or its state file
				// was cleaned up) starts from DefaultState's Antigravity model;
				// most agents only report their model at SessionStart.
				s.Model = placeholderModel(source)
			}
			s.Source = source
			s.SessionID = sid
			// Drop expired transient commit/trigger metadata so it does not linger on disk.
			if s.JustShipped > 0 && nowMs-s.JustShipped > 5*60*1000 {
				s.JustShippedSubject = ""
				s.JustShippedBranch = ""
			}
			if s.MatchedTriggerAt > 0 && nowMs-s.MatchedTriggerAt > 5*60*1000 {
				s.MatchedTrigger = nil
				s.MatchedTriggerAt = 0
			}
			fn(s, stale)
		})
	}

	switch event {
	case "SessionStart":
		if in.Source == "compact" {
			update(func(s *state.SessionState, _ bool) {
				s.CompactStartedAt = 0
				s.CompactTrigger = ""
				s.Status = "working"
				s.LastActivity = nowMs
				s.AgentClosed = false
				s.ClaudeClosed = false
				if s.SessionStart == 0 {
					s.SessionStart = nowMs
				}
			})
			return
		}
		_, _ = state.Update(sid, func(s *state.SessionState) {
			// jcode runs session_start and turn_start as detached observers in
			// the same millisecond, so the turn can land first. Merge into a
			// session that is already live instead of wiping its turn.
			if !sessionJustActive(s, nowMs) {
				*s = state.DefaultState()
				s.SessionID = sid
				s.SessionStart = nowMs
				s.Status = "idle"
				s.TranscriptPath = tpath
			} else if s.SessionStart == 0 || s.SessionStart > nowMs {
				s.SessionStart = nowMs
			}
			s.Source = source
			if nowMs > s.LastEventAt {
				s.LastEventAt = nowMs
			}
			if nowMs > s.LastActivity {
				s.LastActivity = nowMs
			}
			if cwd != "" {
				s.Cwd = cwd
			}
			if tpath != "" {
				s.TranscriptPath = tpath
			}
			if model != "" {
				s.Model = model
			} else if s.Model == "" || s.Model == "gemini" {
				s.Model = placeholderModel(source)
			}
		})
		maybeAutostart()

	case "PreInvocation":
		sig := promptSig(in.LastUserInput)
		update(func(s *state.SessionState, _ bool) {
			isNew := (sig != "" && sig != s.LastUserInputSig) || (in.InvocationNum == 1 && s.LastUserInputSig == "") || s.Messages == 0
			if isNew {
				s.Messages++
				s.LastUserPrompt = nowMs
				if sig != "" {
					s.LastUserInputSig = sig
				}
			}
			s.LastActivity = nowMs
			s.Status = "thinking"
			s.CurrentTool = ""
			s.ToolStartedAt = 0
			s.PendingToolText = ""
			s.AttentionKind, s.AttentionText, s.AttentionAfter = "", "", 0
			s.AgentClosed = false
			s.ClaudeClosed = false
			if s.SessionStart == 0 {
				s.SessionStart = nowMs
			}
		})
		maybeAutostart()

	case "PostInvocation", "SubagentStop":
		update(func(s *state.SessionState, stale bool) {
			if stale || closedJustNow(s, nowMs) {
				return
			}
			s.LastActivity = nowMs
			s.AgentClosed = false
			s.ClaudeClosed = false
			if s.SessionStart == 0 {
				s.SessionStart = nowMs
			}
		})

	case "UserPromptSubmit":
		update(func(s *state.SessionState, _ bool) {
			s.Messages++
			s.LastUserPrompt = nowMs
			s.LastActivity = nowMs
			s.Status = "thinking"
			s.AttentionKind, s.AttentionText, s.AttentionAfter = "", "", 0
			s.AgentClosed = false
			s.ClaudeClosed = false
			if s.SessionStart == 0 {
				s.SessionStart = nowMs
			}
		})

	case "PreToolUse":
		toolName, toolArgs := extractTool(in)
		file := strArg(toolArgs, "Path", "AbsolutePath", "TargetFile", "file_path", "filePath", "path", "notebook_path")
		if file == "" && (toolName == "apply_patch" || toolName == "patch") { // Codex / jcode: files live in the patch text
			file = firstPatchFile(strArg(toolArgs, "input", "patch", "patch_text", "command"))
		}
		var matchedTrigger *state.TriggerFrame
		if toolName == "run_command" || toolName == "Bash" || toolName == "bash" {
			if shellCmd := strArg(toolArgs, "CommandLine", "command"); shellCmd != "" {
				// Match triggers in memory so raw shell commands (which may
				// contain tokens or secrets) are never written to disk.
				matchedTrigger = matchTrigger(shellCmd, config.Load().Triggers)
			}
		}
		// Antigravity's ask_question, Claude Code's AskUserQuestion, OpenCode's question.
		// Copilot CLI's ask_user.
		isAsk := toolName == "ask_question" || toolName == "AskUserQuestion" || (toolName == "question" && source == "opencode") || (toolName == "ask_user" && source == "copilot")
		askText := ""
		if isAsk {
			askText = questionText(toolArgs)
		}
		// Antigravity has no PermissionRequest/Notification hook; detect
		// run_command calls that bypass the sandbox (CLI) or set
		// SafeToAutoRun=false (IDE) and raise a permission alert if the tool
		// hasn't finished after a short grace window (so always-allowed fast
		// commands don't flash).
		agyNeedsConfirm, agyConfirmText := false, ""
		if !isAsk && source == "antigravity" && toolName == "run_command" {
			bypass, _ := toolArgs["BypassSandbox"].(bool)
			safeVal, hasSafe := toolArgs["SafeToAutoRun"].(bool)
			if bypass || (hasSafe && !safeVal) {
				agyNeedsConfirm = true
				what := strArg(toolArgs, "CommandLine", "command", "toolSummary")
				agyConfirmText = "Antigravity needs your permission"
				if what != "" {
					agyConfirmText += ": " + what
				}
				if len(agyConfirmText) > 200 {
					agyConfirmText = agyConfirmText[:200]
				}
			}
		}
		// What an Antigravity CLI confirmation for this call would be about.
		agyPending := ""
		if !isAsk && source == "antigravity" {
			what := ""
			switch toolName {
			case "run_command":
				what = strArg(toolArgs, "CommandLine", "command", "toolSummary")
			case "call_mcp_tool":
				if srv, tn := strArg(toolArgs, "ServerName"), strArg(toolArgs, "ToolName"); srv != "" && tn != "" {
					what = srv + "/" + tn
				}
			}
			if what == "" && file != "" {
				what = toolName + " " + state.ShortFile(file)
			}
			if what == "" {
				what = toolName
			}
			agyPending = "Antigravity needs your permission: " + what
			if len(agyPending) > 200 {
				agyPending = agyPending[:200]
			}
		}
		fileTok := state.FileToken(file)
		update(func(s *state.SessionState, stale bool) {
			s.Tools++
			s.ToolBreakdown[toolName]++
			if s.SessionStart == 0 {
				s.SessionStart = nowMs
			}
			if !stale {
				if isAsk {
					s.Status = "notification"
					s.LastNotification = nowMs
					s.AttentionKind, s.AttentionText, s.AttentionAfter = "question", askText, 0
					refreshHostApp(s)
					s.CurrentTool = ""
					s.CurrentFile = ""
					s.ToolStartedAt = 0
				} else {
					displayTool := toolName
					if toolName == "call_mcp_tool" {
						if srv, tn := strArg(toolArgs, "ServerName"), strArg(toolArgs, "ToolName"); srv != "" && tn != "" {
							displayTool = "mcp__" + srv + "__" + tn
						}
					}
					s.CurrentTool = displayTool
					s.CurrentFile = state.ShortFile(file)
					s.ToolStartedAt = nowMs
					s.PendingToolText = agyPending
					if agyPending != "" {
						refreshHostApp(s) // so a confirmation alert can focus the terminal
					}
					// Do not let a late-arriving async PreToolUse wipe a fresh
					// permission prompt that PermissionRequest/Notification just raised.
					keepPerm := s.Status == "notification" && s.AttentionKind == "permission" &&
						s.AttentionAfter == 0 && nowMs-s.LastNotification < 3_000
					if agyNeedsConfirm {
						s.Status = "working"
						s.LastNotification = nowMs
						s.AttentionKind = "permission"
						s.AttentionText = agyConfirmText
						s.AttentionAfter = nowMs + 2_000
						refreshHostApp(s)
					} else if !keepPerm {
						s.Status = "working"
						s.AttentionKind, s.AttentionText, s.AttentionAfter = "", "", 0
					}
				}
				s.LastActivity = nowMs
				s.AgentClosed = false
				s.ClaudeClosed = false
				if matchedTrigger != nil {
					s.MatchedTrigger = matchedTrigger
					s.MatchedTriggerAt = nowMs
				}
			}
			if fileTok != "" && readTools[toolName] {
				s.FilesOpened = state.PushUnique(s.FilesOpened, fileTok, 50)
				if toolName == "read_file" || toolName == "view_file" || toolName == "Read" || toolName == "view" || toolName == "read" {
					s.FilesRead = state.PushUnique(s.FilesRead, fileTok, 50)
				}
			}
		})
		if isAsk {
			appendEvent("notification", nowMs)
		}

	case "PostToolUse", "PostToolUseFailure":
		failed := event == "PostToolUseFailure" || in.Error != ""
		toolName, toolArgs := extractTool(in)
		file := strArg(toolArgs, "Path", "AbsolutePath", "TargetFile", "file_path", "filePath", "path", "notebook_path")
		if file == "" && (toolName == "apply_patch" || toolName == "patch") {
			file = firstPatchFile(strArg(toolArgs, "input", "patch", "patch_text", "command"))
		}
		shellCmd := ""
		if toolName == "run_command" || toolName == "Bash" || toolName == "bash" {
			shellCmd = strArg(toolArgs, "CommandLine", "command")
		}
		shipKind, shipBranch, shipSubject := "", "", ""
		if shellCmd != "" && !failed {
			if sk := ships.Classify(shellCmd); sk != "" {
				shipKind = sk
				shipCwd := cwd
				if shipCwd == "" {
					shipCwd, _ = os.Getwd()
				}
				shipBranch = gitinfo.Branch(shipCwd)
				if sk == "commit" || sk == "push" {
					shipSubject = gitinfo.LastCommitSubject(shipCwd, 80)
				}
			}
		}
		fileTok := state.FileToken(file)
		update(func(s *state.SessionState, stale bool) {
			if !stale && !closedJustNow(s, nowMs) {
				s.CurrentTool = ""
				s.ToolStartedAt = 0
				s.PendingToolText = ""
				s.LastActivity = nowMs
				if s.Status == "notification" {
					s.Status = "working"
				}
				s.AttentionKind, s.AttentionText, s.AttentionAfter = "", "", 0
				s.AgentClosed = false
				s.ClaudeClosed = false
			}
			if s.SessionStart == 0 {
				s.SessionStart = nowMs
			}
			if fileTok != "" && editTools[toolName] {
				s.FilesEdited = state.PushUnique(s.FilesEdited, fileTok, 50)
				s.FilesOpened = state.PushUnique(s.FilesOpened, fileTok, 50)
			}
			if shipKind != "" {
				s.JustShipped = nowMs
				s.JustShippedKind = shipKind
				s.JustShippedSubject = shipSubject
				s.JustShippedBranch = shipBranch
			}
		})

	case "Notification":
		kind, text := attentionFromNotification(in.NotificationType, in.Message)
		if source == "copilot" {
			kind, text = copilotAttention(in.NotificationType, in.Message)
			if kind == "idle" { // shell finished, agent idle…: Stop covers the turn ending
				break
			}
		}
		update(func(s *state.SessionState, _ bool) {
			// Claude Code follows a question or PermissionRequest with a generic
			// "needs your permission" notification; keep the more specific text
			// and original timestamp so an already-shown/dismissed alert stays stable.
			keepQuestion := s.Status == "notification" && s.AttentionKind == "question" &&
				s.AttentionText != "" && nowMs-s.LastNotification < 15_000 && kind != "idle"
			keepPermission := s.Status == "notification" && s.AttentionKind == "permission" &&
				s.AttentionText != "" && nowMs-s.LastNotification < 30_000 && kind == "permission"
			s.Status = "notification"
			if !keepQuestion && !keepPermission {
				s.LastNotification = nowMs
				s.AttentionKind, s.AttentionText, s.AttentionAfter = kind, text, 0
			}
			if kind != "idle" {
				refreshHostApp(s)
			}
			s.LastActivity = nowMs
			s.AgentClosed = false
			s.ClaudeClosed = false
			s.CurrentTool = ""
			s.CurrentFile = ""
			if s.SessionStart == 0 {
				s.SessionStart = nowMs
			}
		})
		appendEvent("notification", nowMs)

	case "PreCompact":
		trig := in.Trigger
		if trig == "" {
			trig = in.Matcher
		}
		update(func(s *state.SessionState, _ bool) {
			s.Status = "compacting"
			s.CompactStartedAt = nowMs
			s.CompactTrigger = trig
			s.CurrentTool = ""
			s.CurrentFile = ""
			s.LastActivity = nowMs
			s.AgentClosed = false
			s.ClaudeClosed = false
			if s.SessionStart == 0 {
				s.SessionStart = nowMs
			}
		})
		appendEvent("precompact", nowMs)

	case "PostCompact":
		update(func(s *state.SessionState, _ bool) {
			manual := in.Trigger == "manual" || s.CompactTrigger == "manual"
			s.CompactStartedAt = 0
			s.CompactTrigger = ""
			if manual {
				s.Status = "idle"
			} else {
				s.Status = "working"
			}
			s.LastActivity = nowMs
			s.AgentClosed = false
			s.ClaudeClosed = false
		})

	case "PermissionRequest": // Claude Code & Codex: waiting on an approval
		toolName, toolArgs := extractTool(in)
		what := strArg(toolArgs, "description")
		if what == "" {
			what = strArg(toolArgs, "command", "cmd", "CommandLine", "file_path", "filePath", "path", "Path")
		}
		if what == "" {
			what = toolName
		}
		agent := config.AgentName(source)
		if source == "claude" {
			agent = "Claude"
		}
		msg := agent + " needs your permission"
		if what != "" {
			msg += ": " + what
		}
		if len(msg) > 200 {
			msg = msg[:200]
		}
		update(func(s *state.SessionState, _ bool) {
			s.Status = "notification"
			s.LastNotification = nowMs
			s.LastActivity = nowMs
			s.AttentionKind, s.AttentionText, s.AttentionAfter = "permission", msg, 0
			refreshHostApp(s)
			s.AgentClosed = false
			s.ClaudeClosed = false
		})
		appendEvent("notification", nowMs)

	case "PermissionReplied": // OpenCode: the user answered a permission prompt
		update(func(s *state.SessionState, _ bool) {
			if s.Status == "notification" && s.AttentionKind == "permission" {
				s.Status = "working"
				s.AttentionKind, s.AttentionText, s.AttentionAfter = "", "", 0
			}
			s.LastActivity = nowMs
		})

	case "SessionEnd":
		update(func(s *state.SessionState, _ bool) {
			s.Status = "stale"
			s.AgentClosed = true
			s.ClaudeClosed = true
			s.Cwd = ""
			s.TranscriptPath = ""
			s.CurrentTool = ""
			s.CurrentFile = ""
			s.PendingToolText = ""
			s.AttentionKind, s.AttentionText, s.AttentionAfter = "", "", 0
			s.JustShipped = 0
			s.JustShippedKind = ""
			s.JustShippedSubject = ""
			s.JustShippedBranch = ""
			s.MatchedTrigger = nil
			s.MatchedTriggerAt = 0
			s.FilesOpened = nil
			s.FilesEdited = nil
			s.FilesRead = nil
			s.LastUserInputSig = ""
			s.HostApp = ""
			s.HostAppPID = 0
			s.LastActivity = nowMs
		})

	default: // Stop, StopFailure
		update(func(s *state.SessionState, stale bool) {
			// Detached observers (jcode) can arrive out of order: a Stop older
			// than the latest event belongs to a turn that already moved on
			// (an auto-poke started the next one, or the session ended).
			if stale || closedJustNow(s, nowMs) {
				return
			}
			// A turn that was in progress just ended: remember when and how
			// long it ran, for the notch's "finished" banner. Repeated Stops
			// on an idle session don't count again.
			if event == "Stop" && busyStatus(s.Status) && turnFinished(source, in) {
				s.LastStop = nowMs
				s.LastTurnMs = 0
				if s.LastUserPrompt > 0 && s.LastUserPrompt < nowMs {
					s.LastTurnMs = nowMs - s.LastUserPrompt
				} else if in.DurationMs > 0 {
					s.LastTurnMs = in.DurationMs
				}
				refreshHostApp(s)
			}
			s.Status = "idle"
			s.CurrentTool = ""
			s.CurrentFile = ""
			s.PendingToolText = ""
			s.AttentionKind, s.AttentionText, s.AttentionAfter = "", "", 0
			s.LastActivity = nowMs
			s.AgentClosed = false
			s.ClaudeClosed = false
			if s.SessionStart == 0 {
				s.SessionStart = nowMs
			}
		})
	}
}

// turnFinished reports whether a Stop ends the prompt's work, so it earns a
// "finished" banner. Antigravity's execution loop also stops while commands
// it sent to the background run (fullyIdle false), then resumes the same
// prompt when they finish; and a cancel or an error isn't a finished task.
func turnFinished(source string, in Payload) bool {
	if source != "antigravity" {
		return true
	}
	if in.FullyIdle != nil && !*in.FullyIdle {
		return false
	}
	switch in.TerminationReason {
	case "USER_CANCELED", "ERROR":
		return false
	}
	return true
}

// placeholderModel stands in until an agent reports its model: the agent's
// own name ("Claude", "Codex", "OpenCode", "Copilot", "jcode"), or Gemini for
// Antigravity.
func placeholderModel(source string) string {
	switch source {
	case "claude", "codex", "opencode", "copilot", "jcode":
		return source
	}
	return "gemini"
}

// sessionJustActive reports whether a session's state was touched moments
// ago and is still open: a SessionStart racing a turn should merge, not reset.
func sessionJustActive(s *state.SessionState, nowMs int64) bool {
	if s.AgentClosed || s.ClaudeClosed || s.LastEventAt == 0 {
		return false
	}
	return s.LastEventAt > nowMs || nowMs-s.LastEventAt < 10_000
}

// closedJustNow reports whether SessionEnd closed this session moments ago,
// so a straggling observer event must not reopen it as an idle zombie.
func closedJustNow(s *state.SessionState, nowMs int64) bool {
	return (s.AgentClosed || s.ClaudeClosed) && nowMs-s.LastActivity < 10_000
}

// busyStatus reports whether a session was mid-turn.
func busyStatus(s string) bool {
	switch s {
	case "working", "thinking", "compacting", "notification":
		return true
	}
	return false
}

// RunCLI reads JSON from stdin (or JCODE_HOOK_* env vars for jcode), processes
// the hook event, and ALWAYS prints the host-required JSON ack on stdout.
func RunCLI(event, sourceFlag string, stdin io.Reader, stdout io.Writer) {
	source := sourceFlag
	var in Payload
	raw, _ := io.ReadAll(stdin)
	if source == "jcode" {
		event, in = jcodePayloadFromEnv(event, raw)
	} else if len(raw) > 0 {
		_ = json.Unmarshal(raw, &in)
	}
	if source == "" {
		if in.ConversationID != "" {
			source = "antigravity"
		} else if in.SessionIDSnake != "" {
			source = "claude"
		} else {
			source = "antigravity"
		}
	}
	resolvedEvent := event
	if resolvedEvent == "" || resolvedEvent == "unknown" {
		if in.HookEventName != "" {
			resolvedEvent = in.HookEventName
		}
	}
	now := time.Now().UnixMilli()
	ProcessEvent(resolvedEvent, in, now, source)
	reply := OutputFor(resolvedEvent, source)
	if resolvedEvent == "PermissionRequest" {
		// Opt-in: hold the prompt for an Allow / Deny from VibeNotch. Any
		// failure or timeout keeps the neutral reply (see decision.go).
		if d, ok := awaitDecision(source, in, now); ok {
			reply = DecisionOutput(source, d)
		}
	}
	out, _ := json.Marshal(reply)
	_, _ = stdout.Write(out)
}

// jcodePayloadFromEnv builds a Payload from jcode's JCODE_HOOK_* environment
// variables. Observers receive null stdin; pre_tool receives the raw tool input
// JSON on stdin (also truncated in JCODE_HOOK_TOOL_INPUT).
func jcodePayloadFromEnv(event string, stdin []byte) (string, Payload) {
	var in Payload
	if rawPayload := os.Getenv("JCODE_HOOK_PAYLOAD"); rawPayload != "" {
		_ = json.Unmarshal([]byte(rawPayload), &in)
	}
	if v := os.Getenv("JCODE_HOOK_SESSION_ID"); v != "" {
		in.SessionIDSnake = v
	}
	if v := os.Getenv("JCODE_HOOK_CWD"); v != "" {
		in.Cwd = v
	}
	if v := os.Getenv("JCODE_HOOK_MODEL"); v != "" {
		in.ModelName = v
	}
	if v := os.Getenv("JCODE_HOOK_SOURCE"); v != "" {
		in.Source = v
	}
	if v := os.Getenv("JCODE_HOOK_TOOL_NAME"); v != "" {
		in.ToolNameSnake = v
	}
	if v := os.Getenv("JCODE_HOOK_ERROR"); v != "" {
		in.Error = v
	}
	if v := os.Getenv("JCODE_HOOK_DURATION_MS"); v != "" {
		if ms, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && ms > 0 {
			in.DurationMs = ms
		}
	}
	if event == "PreToolUse" && len(strings.TrimSpace(string(stdin))) > 0 {
		in.ToolInputSnake = string(stdin)
	} else if v := os.Getenv("JCODE_HOOK_TOOL_INPUT"); v != "" {
		in.ToolInputSnake = v
	}
	if touched := strings.TrimSpace(os.Getenv("JCODE_HOOK_TOUCHED_PATHS")); touched != "" {
		first := strings.TrimSpace(strings.SplitN(touched, "\n", 2)[0])
		if first != "" {
			args := toolArgsMap(in.ToolInputSnake)
			if args == nil {
				args = map[string]any{}
			}
			if strArg(args, "Path", "AbsolutePath", "TargetFile", "file_path", "filePath", "path", "notebook_path") == "" {
				args["file_path"] = first
				in.ToolInputSnake = args
			}
		}
	}
	if strings.EqualFold(os.Getenv("JCODE_HOOK_STATUS"), "error") {
		switch event {
		case "PostToolUse":
			event = "PostToolUseFailure"
		case "Stop":
			event = "StopFailure"
		}
	}
	return event, in
}

// attentionFromNotification classifies Claude Code's Notification hook.
// "idle_prompt" fires after every finished turn ("waiting for your input"),
// so it's kept for Discord's Waiting status but not raised in the notch.
func attentionFromNotification(typ, msg string) (string, string) {
	msg = strings.TrimSpace(msg)
	switch {
	case typ == "idle_prompt":
		return "idle", msg
	case typ == "permission_prompt" || strings.Contains(strings.ToLower(msg), "permission"):
		return "permission", msg
	case typ == "auth_success":
		return "idle", msg
	default: // elicitation dialogs and anything new
		if msg == "" {
			msg = "Needs your input"
		}
		return "question", msg
	}
}

// copilotAttention classifies Copilot CLI's notification hook. It also fires
// for finished shell commands and agents going idle, so only permission and
// input prompts raise the notch; ProcessEvent ignores the rest ("idle").
func copilotAttention(typ, msg string) (string, string) {
	msg = strings.TrimSpace(msg)
	t := strings.ToLower(typ)
	m := strings.ToLower(msg)
	switch {
	case strings.Contains(t, "permission") || strings.Contains(t, "approval") || strings.Contains(t, "confirm") ||
		strings.Contains(m, "permission") || strings.Contains(m, "approval") || strings.Contains(m, "confirm"):
		if msg == "" {
			msg = "Copilot needs your permission"
		}
		return "permission", msg
	case strings.Contains(t, "elicitation") || strings.Contains(t, "input") || strings.Contains(t, "question"):
		if msg == "" {
			msg = "Needs your input"
		}
		return "question", msg
	}
	return "idle", msg
}

// questionText pulls the question out of Antigravity's ask_question args or
// Claude Code's AskUserQuestion input ({"questions":[{"question":…}]}).
func questionText(args map[string]any) string {
	if qs, ok := args["questions"].([]any); ok && len(qs) > 0 {
		if q, ok := qs[0].(map[string]any); ok {
			if t, _ := q["question"].(string); t != "" {
				if len(qs) > 1 {
					return fmt.Sprintf("%s (+%d more)", t, len(qs)-1)
				}
				return t
			}
		}
	}
	if t := strArg(args, "Question", "question", "Prompt", "prompt", "Message", "message", "Text", "text"); t != "" {
		return t
	}
	return "Has a question for you"
}

// refreshHostApp records which GUI app hosts this agent (once, or again if
// that app has quit). The hook's parent is the agent process.
func refreshHostApp(s *state.SessionState) {
	if s.HostAppPID > 0 && proc.Alive(s.HostAppPID) {
		return
	}
	s.HostApp, s.HostAppPID = proc.HostApp(int32(os.Getppid())) //nolint:gosec // G115: pids fit in int32 on every OS we support
}

// firstPatchFile returns the first file named in a Codex apply_patch body.
func firstPatchFile(patch string) string {
	for _, line := range strings.Split(patch, "\n") {
		for _, p := range []string{"*** Update File: ", "*** Add File: ", "*** Delete File: "} {
			if strings.HasPrefix(line, p) {
				return strings.TrimSpace(strings.TrimPrefix(line, p))
			}
		}
	}
	return ""
}
