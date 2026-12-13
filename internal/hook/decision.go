package hook

import (
	"encoding/json"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/decide"
	"github.com/chauveaul/vibe-rpc/internal/state"
)

// Answering permission prompts from VibeNotch (Allow once / Deny).
//
// Which agents' hooks can return a decision for a pending permission, and
// how (checked against each agent's hook docs, December 2026):
//
//	| Agent       | Hook event                   | Decision output                                                                                          | Used |
//	|-------------|------------------------------|----------------------------------------------------------------------------------------------------------|------|
//	| Claude Code | PermissionRequest            | {"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"allow"|"deny","message"?}}}; {} = no decision | yes  |
//	| Codex       | PermissionRequest            | same shape; only behavior (+ message on deny): updatedInput, updatedPermissions and interrupt fail closed | no*  |
//	| Copilot CLI | permissionRequest            | {"behavior":"allow"|"deny","message"?,"interrupt"?}; preToolUse also takes permissionDecision allow|deny|ask | no** |
//	| OpenCode    | plugin, not a command hook   | an in-process plugin hook / permission reply API, not stdout                                             | no   |
//	| Antigravity | PreToolUse (no permission event) | {"decision":"allow"|"deny"}; fail-closed, so every call must answer allow                            | no   |
//	| jcode       | pre_tool (no permission event)   | exit 0 + {} allows; non-zero blocks                                                                  | no   |
//
// *  Codex trusts a hook by its hash and vibe-rpc installs its
//    PermissionRequest hook with a 5 s timeout. Waiting longer needs a new
//    timeout, which would mark the hook for review again for every user, so
//    Codex waits for a follow-up that rewrites the hook only when decisions
//    are turned on. DecisionOutput already speaks its format.
// ** vibe-rpc doesn't install Copilot's permissionRequest hook, whose docs
//    say it fires before Copilot's permission service runs (not only when a
//    prompt would show), and its default timeout is 30 s.
//
// Antigravity and jcode have no event that fires only for a prompt the user
// would see; answering on their pre-tool hooks would mean holding every tool
// call, so they keep today's Jump-to-window alert.

// DecisionUIUp reports whether something can show the Allow / Deny buttons
// (VibeNotch running). Wired by cmd/vibe-rpc; nil means "assume not", so
// the hook never holds a prompt that nobody can answer.
var DecisionUIUp func() bool

// maxDecisionDetail is the longest command or input the notch shows next to
// Allow. Anything longer can't be shown in full, so it isn't offered: a user
// must see everything they approve.
const maxDecisionDetail = 300

// VibeNotch wraps the detail at decisionLineChars per line and shows the
// buttons only when it fits in decisionMaxLines (NotchFeed.Attention's
// detailLineChars and maxDetailLines in Swift). Offering a decision it
// won't draw would hold Claude's prompt for the whole timeout with nothing
// on screen, so the hook applies the same rule. Runes are at least as many
// as Swift's characters, so this never lets through what Swift refuses.
const (
	decisionLineChars = 44
	decisionMaxLines  = 6
)

func decisionLines(detail string) int {
	n := 0
	for _, line := range strings.Split(detail, "\n") {
		n += max(1, (utf8.RuneCountInString(line)+decisionLineChars-1)/decisionLineChars)
	}
	return n
}

// decisionSource reports whether an agent's permission hook can be answered.
func decisionSource(source string) bool { return source == "claude" }

// DecisionOutput is the hook stdout that hands the user's answer to the
// agent. Never called for "no decision": that stays OutputFor's {}.
func DecisionOutput(source string, d decide.Decision) map[string]any {
	decision := map[string]any{"behavior": string(d)}
	if d == decide.Deny {
		decision["message"] = "Denied from VibeNotch"
	}
	return map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName": "PermissionRequest",
			"decision":      decision,
		},
	}
}

// decisionDetail is exactly what the agent asked to run or touch, for the
// notch to show beside the buttons. ok is false when the request can't be
// answered from the notch: tools whose approval carries an answer
// (AskUserQuestion, ExitPlanMode need updatedInput), Monitor (an allow has
// no effect on it), or input too long to show in full.
func decisionDetail(tool string, args map[string]any) (string, bool) {
	switch tool {
	case "AskUserQuestion", "ExitPlanMode", "Monitor":
		return "", false
	}
	detail := ""
	switch tool {
	case "Bash", "PowerShell":
		detail = strArg(args, "command")
	case "Edit", "MultiEdit", "Write", "Read", "NotebookEdit":
		detail = strArg(args, "file_path", "notebook_path")
	case "WebFetch":
		detail = strArg(args, "url")
	case "WebSearch":
		detail = strArg(args, "query")
	}
	if detail == "" && len(args) > 0 {
		b, err := json.Marshal(args) // map keys come out sorted: stable text
		if err != nil {
			return "", false
		}
		detail = string(b)
	}
	if utf8.RuneCountInString(detail) > maxDecisionDetail || decisionLines(detail) > decisionMaxLines {
		return "", false
	}
	return detail, true
}

// awaitDecision holds a permission prompt open for an answer from the notch.
// ok is false for "no decision" (off, unsupported, timed out, failed), and
// then the agent shows its own prompt as if vibe-rpc weren't there.
func awaitDecision(source string, in Payload, nowMs int64) (decide.Decision, bool) {
	timeout := config.Load().Decisions.Timeout()
	if timeout <= 0 || !decisionSource(source) {
		return "", false
	}
	// Only the macOS VibeNotch has the buttons so far (the env var lets the
	// tests run on Linux CI).
	if runtime.GOOS != "darwin" && os.Getenv("VIBE_RPC_DECISIONS_ANY_OS") != "1" {
		return "", false
	}
	if DecisionUIUp == nil || !DecisionUIUp() {
		return "", false
	}
	sid := sessionIDOf(in)
	if sid == "" {
		return "", false
	}
	tool, args := extractTool(in)
	detail, ok := decisionDetail(tool, args)
	if !ok {
		return "", false
	}
	entry := decide.LogEntry{At: nowMs, Source: source, Session: sid, Tool: tool}

	p, err := decide.Listen()
	if err != nil {
		entry.Outcome, entry.Error = "error", err.Error()
		decide.Log(entry)
		return "", false
	}
	defer p.Close()
	entry.ID = p.ID

	// If the agent gives up on the hook (its own timeout, or the user quit),
	// remove the socket and the offer on the way out.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer signal.Stop(sigs)
	go func(e decide.LogEntry) {
		if _, ok := <-sigs; ok {
			p.Close()
			withdrawOffer(sid, p.ID, false)
			e.Outcome, e.At, e.Error = "error", time.Now().UnixMilli(), "hook stopped by the agent"
			decide.Log(e)
			os.Exit(0)
		}
	}(entry)

	until := nowMs + timeout.Milliseconds()
	offered := false
	_, _ = state.Update(sid, func(s *state.SessionState) {
		// ProcessEvent just raised this session's permission alert; offer
		// the buttons on it.
		if s.AttentionKind != "permission" {
			return
		}
		s.DecisionID, s.DecisionTool, s.DecisionDetail, s.DecisionUntil = p.ID, tool, detail, until
		offered = true
	})
	if !offered {
		return "", false
	}

	d, err := p.Wait(timeout)
	p.Close()
	withdrawOffer(sid, p.ID, err == nil)
	entry.At = time.Now().UnixMilli()
	if err != nil {
		entry.Outcome = "timeout"
		decide.Log(entry)
		return "", false
	}
	entry.Outcome = string(d)
	decide.Log(entry)
	return d, true
}

// withdrawOffer clears the Allow / Deny offer, if it is still ours (a newer
// prompt in the same session replaces it). When the prompt was answered the
// alert goes too, since the agent carries on; on a timeout the alert stays,
// now pointing at the agent's own prompt.
func withdrawOffer(sid, id string, answered bool) {
	_, _ = state.Update(sid, func(s *state.SessionState) {
		if s.DecisionID != id {
			return
		}
		s.DecisionID, s.DecisionTool, s.DecisionDetail, s.DecisionUntil = "", "", "", 0
		if answered && s.AttentionKind == "permission" {
			s.Status = "working"
			s.AttentionKind, s.AttentionText, s.AttentionAfter = "", "", 0
		}
	})
}

// sessionIDOf is the session id from whichever field the agent filled.
func sessionIDOf(in Payload) string {
	switch {
	case in.ConversationID != "":
		return in.ConversationID
	case in.SessionIDSnake != "":
		return in.SessionIDSnake
	}
	return in.SessionIDCamel
}
