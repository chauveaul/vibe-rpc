package install

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/chauveaul/vibe-rpc/internal/detect"
	"github.com/chauveaul/vibe-rpc/internal/paths"
)

// jcode reads user-configurable lifecycle hooks from [hooks] in
// $JCODE_HOME/config.toml (default ~/.jcode/config.toml). Each key accepts
// either a single command string or an array of command strings, executed
// directly (no shell) after POSIX-style word splitting.
//
// Observers (session_start, turn_start, post_tool, turn_end, session_end) run
// detached and pass event metadata in JCODE_HOOK_* environment variables.
// pre_tool runs synchronously with the full tool input JSON on stdin; exit 0
// with {} allows the tool call.

var jcodeEvents = []struct {
	Key   string // key under [hooks] in config.toml
	Event string // passed to `vibe-rpc hook`
}{
	{"session_start", "SessionStart"},
	{"turn_start", "UserPromptSubmit"},
	{"pre_tool", "PreToolUse"},
	{"post_tool", "PostToolUse"},
	{"turn_end", "Stop"},
	{"session_end", "SessionEnd"},
}

// JcodeConfigPath is jcode's config.toml ($JCODE_HOME/config.toml, default
// ~/.jcode/config.toml).
func JcodeConfigPath() string {
	return filepath.Join(detect.JcodeHome(), "config.toml")
}

// jcodeQuoteArg quotes a binary path for jcode's POSIX-style hook command
// parser (which runs without a shell and treats \ as an escape).
func jcodeQuoteArg(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\r\n'\"\\") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		if r == '\\' || r == '"' {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	b.WriteByte('"')
	return b.String()
}

func jcodeHookCommand(binPath, event string) string {
	return fmt.Sprintf("%s hook %s --source jcode", jcodeQuoteArg(binPath), event)
}

func isVibeRPCJcodeHook(cmd string) bool {
	return strings.Contains(cmd, "--source jcode") &&
		(strings.Contains(cmd, "vibe-rpc") || strings.Contains(cmd, "hook "))
}

// InstallJcodeHooks wires vibe-rpc into [hooks] in $JCODE_HOME/config.toml,
// preserving all other settings, comments, and any existing user hooks.
func InstallJcodeHooks(binPath string) (bool, error) {
	if binPath == "" {
		binPath = ResolveBinary()
	}
	p := JcodeConfigPath()
	origBytes, err := os.ReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	orig := string(origBytes)
	desired := make(map[string]string, len(jcodeEvents))
	for _, ev := range jcodeEvents {
		desired[ev.Key] = jcodeHookCommand(binPath, ev.Event)
	}
	updated := upsertJcodeHooksTOML(orig, desired)
	if updated == orig && err == nil {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil { //nolint:gosec // G301: the agent's own config dir, with the mode it would use
		return false, err
	}
	return true, paths.WriteFileAtomic(p, []byte(updated), 0o644)
}

// UninstallJcodeHooks removes only vibe-rpc's hook commands from [hooks] in
// $JCODE_HOME/config.toml, leaving user hooks and all other config intact.
func UninstallJcodeHooks() (bool, error) {
	p := JcodeConfigPath()
	origBytes, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	orig := string(origBytes)
	updated := removeJcodeHooksTOML(orig)
	if updated == orig {
		return false, nil
	}
	return true, paths.WriteFileAtomic(p, []byte(updated), 0o644)
}

// JcodeHooksInstalled reports whether $JCODE_HOME/config.toml has vibe-rpc's
// jcode hooks wired under [hooks].
func JcodeHooksInstalled() bool {
	b, err := os.ReadFile(JcodeConfigPath())
	if err != nil {
		return false
	}
	secStart, secEnd := findTOMLSection(splitLines(string(b)), "hooks")
	if secStart < 0 {
		return false
	}
	lines := splitLines(string(b))
	entries := parseHookEntries(lines[secStart+1 : secEnd])
	for _, e := range entries {
		if e.key == "pre_tool" || e.key == "turn_end" {
			for _, cmd := range e.values {
				if isVibeRPCJcodeHook(cmd) {
					return true
				}
			}
		}
	}
	return false
}

// --- Comment-preserving TOML [hooks] section editor ---

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	return strings.Split(s, "\n")
}

func joinLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

// findTOMLSection returns the header line index and the exclusive end index
// (the next [section] header or len(lines)) for a top-level [name] table.
func findTOMLSection(lines []string, name string) (int, int) {
	header := "[" + name + "]"
	start := -1
	for i, ln := range lines {
		t := strings.TrimSpace(stripTOMLComment(ln))
		if t == header {
			start = i
			continue
		}
		if start >= 0 && strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			return start, i
		}
	}
	if start >= 0 {
		return start, len(lines)
	}
	return -1, -1
}

type hookEntry struct {
	key        string
	startLine  int // relative to section body
	endLine    int // exclusive, relative to section body
	values     []string
	parseError bool
}

func parseHookEntries(body []string) []hookEntry {
	var out []hookEntry
	for i := 0; i < len(body); {
		trimmed := strings.TrimSpace(body[i])
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			i++
			continue
		}
		eq := strings.IndexByte(body[i], '=')
		if eq < 0 {
			i++
			continue
		}
		key := strings.TrimSpace(body[i][:eq])
		valPart := strings.TrimSpace(body[i][eq+1:])
		end := i + 1

		// Collect multi-line array if the value starts with '[' and isn't closed yet.
		rawVal := stripTOMLComment(valPart)
		if strings.HasPrefix(strings.TrimSpace(rawVal), "[") && !tomlArrayClosed(rawVal) {
			var combined strings.Builder
			combined.WriteString(rawVal)
			for end < len(body) {
				combined.WriteByte('\n')
				combined.WriteString(stripTOMLComment(body[end]))
				end++
				if tomlArrayClosed(combined.String()) {
					break
				}
			}
			rawVal = combined.String()
		}

		vals, ok := parseTOMLStringOrArray(strings.TrimSpace(rawVal))
		out = append(out, hookEntry{
			key:        key,
			startLine:  i,
			endLine:    end,
			values:     vals,
			parseError: !ok,
		})
		i = end
	}
	return out
}

func stripTOMLComment(s string) string {
	inDouble := false
	inSingle := false
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inDouble {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inDouble = false
			}
			continue
		}
		if inSingle {
			if c == '\'' {
				inSingle = false
			}
			continue
		}
		switch c {
		case '"':
			inDouble = true
		case '\'':
			inSingle = true
		case '#':
			return s[:i]
		}
	}
	return s
}

func tomlArrayClosed(s string) bool {
	depth := 0
	inDouble := false
	inSingle := false
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inDouble {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inDouble = false
			}
			continue
		}
		if inSingle {
			if c == '\'' {
				inSingle = false
			}
			continue
		}
		switch c {
		case '"':
			inDouble = true
		case '\'':
			inSingle = true
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return true
			}
		}
	}
	return false
}

func parseTOMLStringOrArray(s string) ([]string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, false
	}
	if s[0] == '"' || s[0] == '\'' {
		v, rest, ok := consumeTOMLString(s)
		if !ok || strings.TrimSpace(rest) != "" {
			return nil, false
		}
		return []string{v}, true
	}
	if s[0] != '[' || !strings.HasSuffix(s, "]") {
		return nil, false
	}
	inner := strings.TrimSpace(s[1 : len(s)-1])
	var vals []string
	for inner != "" {
		v, rest, ok := consumeTOMLString(inner)
		if !ok {
			return nil, false
		}
		vals = append(vals, v)
		rest = strings.TrimSpace(rest)
		if rest == "" {
			break
		}
		if rest[0] != ',' {
			return nil, false
		}
		inner = strings.TrimSpace(rest[1:])
	}
	return vals, true
}

func consumeTOMLString(s string) (string, string, bool) {
	if len(s) < 2 {
		return "", "", false
	}
	if s[0] == '\'' {
		end := strings.IndexByte(s[1:], '\'')
		if end < 0 {
			return "", "", false
		}
		return s[1 : 1+end], s[2+end:], true
	}
	if s[0] != '"' {
		return "", "", false
	}
	escaped := false
	for i := 1; i < len(s); i++ {
		if escaped {
			escaped = false
			continue
		}
		if s[i] == '\\' {
			escaped = true
			continue
		}
		if s[i] == '"' {
			raw := s[:i+1]
			unq, err := strconv.Unquote(raw)
			if err != nil {
				return "", "", false
			}
			return unq, s[i+1:], true
		}
	}
	return "", "", false
}

func formatTOMLHookLine(key string, vals []string) string {
	if len(vals) == 1 {
		return fmt.Sprintf("%s = %s", key, strconv.Quote(vals[0]))
	}
	quoted := make([]string, len(vals))
	for i, v := range vals {
		quoted[i] = strconv.Quote(v)
	}
	return fmt.Sprintf("%s = [%s]", key, strings.Join(quoted, ", "))
}

func upsertJcodeHooksTOML(content string, desired map[string]string) string {
	lines := splitLines(content)
	secStart, secEnd := findTOMLSection(lines, "hooks")
	if secStart < 0 {
		if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
			lines = append(lines, "")
		}
		lines = append(lines, "[hooks]")
		for _, ev := range jcodeEvents {
			lines = append(lines, formatTOMLHookLine(ev.Key, []string{desired[ev.Key]}))
		}
		return joinLines(lines)
	}

	body := append([]string(nil), lines[secStart+1:secEnd]...)
	entries := parseHookEntries(body)
	byKey := map[string]hookEntry{}
	for _, e := range entries {
		byKey[e.key] = e
	}

	// Replace existing keys (in reverse line order so earlier indices stay valid).
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		cmd, want := desired[e.key]
		if !want || e.parseError {
			continue
		}
		nextVals := make([]string, 0, len(e.values)+1)
		replaced := false
		for _, v := range e.values {
			if isVibeRPCJcodeHook(v) {
				if !replaced {
					nextVals = append(nextVals, cmd)
					replaced = true
				}
				continue
			}
			nextVals = append(nextVals, v)
		}
		if !replaced {
			nextVals = append(nextVals, cmd)
		}
		replacement := formatTOMLHookLine(e.key, nextVals)
		body = append(body[:e.startLine], append([]string{replacement}, body[e.endLine:]...)...)
	}

	// Append any missing vibe-rpc hook keys right before trailing blank lines.
	insertAt := len(body)
	for insertAt > 0 && strings.TrimSpace(body[insertAt-1]) == "" {
		insertAt--
	}
	var toAdd []string
	for _, ev := range jcodeEvents {
		if _, exists := byKey[ev.Key]; !exists {
			toAdd = append(toAdd, formatTOMLHookLine(ev.Key, []string{desired[ev.Key]}))
		}
	}
	if len(toAdd) > 0 {
		body = append(body[:insertAt], append(toAdd, body[insertAt:]...)...)
	}

	out := make([]string, 0, len(lines)+len(toAdd))
	out = append(out, lines[:secStart+1]...)
	out = append(out, body...)
	out = append(out, lines[secEnd:]...)
	return joinLines(out)
}

func removeJcodeHooksTOML(content string) string {
	lines := splitLines(content)
	secStart, secEnd := findTOMLSection(lines, "hooks")
	if secStart < 0 {
		return content
	}
	body := append([]string(nil), lines[secStart+1:secEnd]...)
	entries := parseHookEntries(body)
	changed := false
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if e.parseError {
			continue
		}
		kept := make([]string, 0, len(e.values))
		removedHere := false
		for _, v := range e.values {
			if isVibeRPCJcodeHook(v) {
				removedHere = true
				continue
			}
			kept = append(kept, v)
		}
		if !removedHere {
			continue
		}
		changed = true
		if len(kept) == 0 {
			body = append(body[:e.startLine], body[e.endLine:]...)
		} else {
			replacement := formatTOMLHookLine(e.key, kept)
			body = append(body[:e.startLine], append([]string{replacement}, body[e.endLine:]...)...)
		}
	}
	if !changed {
		return content
	}

	// If [hooks] now has no keys or comments left, drop the header too.
	hasBody := false
	for _, ln := range body {
		if strings.TrimSpace(ln) != "" {
			hasBody = true
			break
		}
	}
	var out []string
	if hasBody {
		out = append(out, lines[:secStart+1]...)
		out = append(out, body...)
		out = append(out, lines[secEnd:]...)
	} else {
		before := lines[:secStart]
		for len(before) > 0 && strings.TrimSpace(before[len(before)-1]) == "" {
			before = before[:len(before)-1]
		}
		after := lines[secEnd:]
		out = append(out, before...)
		if len(before) > 0 && len(after) > 0 {
			out = append(out, "")
		}
		out = append(out, after...)
	}
	return joinLines(out)
}
