package scanner

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/chauveaul/vibe-rpc/internal/detect"
	"github.com/chauveaul/vibe-rpc/internal/pricing"
	"github.com/chauveaul/vibe-rpc/internal/ships"
	"github.com/chauveaul/vibe-rpc/internal/state"
)

// jcode stores one JSON snapshot per session under $JCODE_HOME/sessions/<id>.json
// (default ~/.jcode/sessions), plus an optional append-only <id>.journal.jsonl
// for messages written since the last checkpoint.
//
// Each StoredMessage carries its role ("user" | "assistant"), optional
// display_role ("system", "background_task", "file_activity" — excluded from
// user prompt counts), content blocks (text, tool_use, tool_result, ...),
// timestamp (RFC3339), and optional token_usage.

// JcodeSessionsDir is where jcode keeps its session transcripts.
func JcodeSessionsDir() string { return filepath.Join(detect.JcodeHome(), "sessions") }

// isJcodeSession reports whether fp is a jcode session snapshot (<id>.json).
func isJcodeSession(fp string) bool {
	if filepath.Dir(fp) != JcodeSessionsDir() {
		return false
	}
	base := filepath.Base(fp)
	return strings.HasSuffix(base, ".json") && !strings.HasSuffix(base, ".journal.jsonl")
}

// jcodeJournalPath returns the sibling journal path for a snapshot file.
func jcodeJournalPath(snapshotPath string) string {
	stem := strings.TrimSuffix(filepath.Base(snapshotPath), ".json")
	return filepath.Join(filepath.Dir(snapshotPath), stem+".journal.jsonl")
}

// jcodeParseVersion is part of every jcode cache signature: bump it when
// ParseJcodeSession's output changes so cached jcode sessions are re-parsed
// without invalidating every other source's cache.
// v2: token counts from prompt_tokens; tool results and auto-pokes aren't prompts.
const jcodeParseVersion = "j2"

// jcodeSessionSig combines the snapshot and optional sibling journal stat into
// one cache signature so live sessions rescan whenever the journal grows.
func jcodeSessionSig(fp string, st os.FileInfo) string {
	sig := fmt.Sprintf("%s:%d:%d", jcodeParseVersion, st.ModTime().UnixMilli(), st.Size())
	if jst, err := os.Stat(jcodeJournalPath(fp)); err == nil {
		sig += fmt.Sprintf("+%d:%d", jst.ModTime().UnixMilli(), jst.Size())
	}
	return sig
}

// listJcodeSessions returns every *.json session snapshot in JcodeSessionsDir.
func listJcodeSessions() []string {
	entries, err := os.ReadDir(JcodeSessionsDir())
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasSuffix(name, ".json") && !strings.HasPrefix(name, ".") {
			out = append(out, filepath.Join(JcodeSessionsDir(), name))
		}
	}
	return out
}

type jcodeSession struct {
	ID                 string         `json:"id"`
	ParentID           string         `json:"parent_id"`
	CreatedAt          string         `json:"created_at"`
	UpdatedAt          string         `json:"updated_at"`
	WorkingDir         string         `json:"working_dir"`
	OriginalWorkingDir string         `json:"original_working_dir"`
	Model              string         `json:"model"`
	ProviderKey        string         `json:"provider_key"`
	IsDebug            bool           `json:"is_debug"`
	Messages           []jcodeMessage `json:"messages"`
}

type jcodeJournalEntry struct {
	Meta struct {
		UpdatedAt          string `json:"updated_at"`
		WorkingDir         string `json:"working_dir"`
		OriginalWorkingDir string `json:"original_working_dir"`
		Model              string `json:"model"`
		ProviderKey        string `json:"provider_key"`
		IsDebug            bool   `json:"is_debug"`
	} `json:"meta"`
	AppendMessages []jcodeMessage `json:"append_messages"`
}

type jcodeMessage struct {
	ID          string           `json:"id"`
	Role        string           `json:"role"`
	DisplayRole string           `json:"display_role"`
	Timestamp   string           `json:"timestamp"`
	Content     []jcodeBlock     `json:"content"`
	TokenUsage  *jcodeTokenUsage `json:"token_usage"`
}

type jcodeTokenUsage struct {
	PromptTokens             *int64 `json:"prompt_tokens"`
	InputTokens              int64  `json:"input_tokens"`
	OutputTokens             int64  `json:"output_tokens"`
	CacheReadInputTokens     int64  `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int64  `json:"cache_creation_input_tokens"`
}

type jcodeBlock struct {
	Type  string         `json:"type"`
	Text  string         `json:"text"`
	Name  string         `json:"name"`
	Input map[string]any `json:"input"`
}

// ParseJcodeSession turns a jcode session snapshot (and its optional sibling
// .journal.jsonl) into a TranscriptSummary. Debug/test sessions return (nil, nil).
func ParseJcodeSession(fp string) (*TranscriptSummary, error) {
	b, err := os.ReadFile(fp)
	if err != nil {
		return nil, err
	}
	var sess jcodeSession
	if err := json.Unmarshal(b, &sess); err != nil {
		return nil, err
	}

	// Dedupe snapshot messages and replay any sibling journal entries by message id.
	seenMsg := make(map[string]bool, len(sess.Messages))
	msgs := make([]jcodeMessage, 0, len(sess.Messages))
	for _, m := range sess.Messages {
		if m.ID != "" {
			if seenMsg[m.ID] {
				continue
			}
			seenMsg[m.ID] = true
		}
		msgs = append(msgs, m)
	}
	if jf, err := os.Open(jcodeJournalPath(fp)); err == nil {
		reader := bufio.NewReaderSize(jf, 256*1024)
		for {
			raw, rerr := reader.ReadBytes('\n')
			if len(raw) > 0 {
				var je jcodeJournalEntry
				if json.Unmarshal(raw, &je) == nil {
					if je.Meta.UpdatedAt != "" {
						sess.UpdatedAt = je.Meta.UpdatedAt
					}
					if je.Meta.WorkingDir != "" {
						sess.WorkingDir = je.Meta.WorkingDir
					}
					if je.Meta.OriginalWorkingDir != "" && sess.OriginalWorkingDir == "" {
						sess.OriginalWorkingDir = je.Meta.OriginalWorkingDir
					}
					if je.Meta.Model != "" {
						sess.Model = je.Meta.Model
					}
					if je.Meta.ProviderKey != "" {
						sess.ProviderKey = je.Meta.ProviderKey
					}
					if je.Meta.IsDebug {
						sess.IsDebug = true
					}
					for _, m := range je.AppendMessages {
						if m.ID != "" {
							if seenMsg[m.ID] {
								continue
							}
							seenMsg[m.ID] = true
						}
						msgs = append(msgs, m)
					}
				}
			}
			if rerr != nil {
				if errors.Is(rerr, io.EOF) {
					break
				}
				break
			}
		}
		_ = jf.Close()
	}

	if sess.IsDebug {
		return nil, nil
	}

	s := newSummary()
	s.Source = "jcode"
	s.SessionID = sess.ID
	if s.SessionID == "" {
		s.SessionID = strings.TrimSuffix(filepath.Base(fp), ".json")
	}
	s.Cwd = firstNonEmpty(sess.WorkingDir, sess.OriginalWorkingDir)
	s.IsSubagent = sess.ParentID != ""
	model := sess.Model
	if model == "" {
		model = "jcode"
	}
	s.Model = model

	var records []tsRec
	files := map[string]bool{}
	addTs := func(ts int64) {
		if ts > 0 {
			records = append(records, tsRec{ts: ts, day: DayKey(ts), week: WeekKey(ts), hour: HourKey(ts)})
		}
	}
	buckets := func(ts int64) []*DayBucket {
		if ts <= 0 {
			return nil
		}
		return []*DayBucket{ensureDay(s.ByDay, DayKey(ts)), ensureDay(s.ByWeek, WeekKey(ts)), ensureDay(s.ByHour, HourKey(ts))}
	}
	lines := func(ts int64, added, removed int) {
		s.LinesAdded += added
		s.LinesRemoved += removed
		if ts > 0 {
			b := ensureDay(s.ByDay, DayKey(ts))
			b.LinesAdded += added
			b.LinesRemoved += removed
		}
	}
	edited := func(path string, ts int64) {
		if path == "" {
			return
		}
		if !filepath.IsAbs(path) && s.Cwd != "" {
			path = filepath.Join(s.Cwd, path)
		}
		files[state.FileToken(path)] = true
		base := filepath.Base(path)
		s.FileEdits[base]++
		if ts > s.FileEditTs[base] {
			s.FileEditTs[base] = ts
		}
	}

	createdTs := parseCodexTs(sess.CreatedAt)
	updatedTs := parseCodexTs(sess.UpdatedAt)
	if createdTs > 0 {
		addTs(createdTs)
	}
	lastTs := createdTs
	if lastTs == 0 {
		lastTs = updatedTs
	}

	isOpenAIProvider := strings.Contains(strings.ToLower(sess.ProviderKey), "openai") ||
		strings.Contains(strings.ToLower(model), "gpt") ||
		strings.Contains(strings.ToLower(model), "codex")

	for _, m := range msgs {
		ts := parseCodexTs(m.Timestamp)
		if ts > 0 {
			addTs(ts)
			lastTs = ts
		} else {
			ts = lastTs
		}

		switch m.Role {
		case "user":
			if jcodeIsInternalDisplayRole(m.DisplayRole) {
				continue
			}
			if jcodeIsUserPrompt(m.Content) {
				s.UserMessages++
				if ts > 0 {
					ensureDay(s.ByDay, DayKey(ts)).UserMessages++
				}
			}

		case "assistant":
			if m.TokenUsage != nil {
				u := jcodeNormalizeUsage(m.TokenUsage, isOpenAIProvider)
				tot := u.InputTokens + u.OutputTokens + u.CacheReadTokens + u.CacheWriteTokens
				if tot > 0 {
					cost := pricing.CostFor(model, u)
					s.InputTokens += u.InputTokens
					s.OutputTokens += u.OutputTokens
					s.CacheReadTokens += u.CacheReadTokens
					s.CacheWriteTokens += u.CacheWriteTokens
					s.Cost += cost
					for _, b := range buckets(ts) {
						b.InputTokens += u.InputTokens
						b.OutputTokens += u.OutputTokens
						b.CacheReadTokens += u.CacheReadTokens
						b.CacheWriteTokens += u.CacheWriteTokens
						b.Cost += cost
					}
					mb := modelBucket(s, model)
					mb.Tokens += tot
					mb.Cost += cost
					mb.Turns++
					s.ModelsUsed[model]++
				}
			}
			for _, blk := range m.Content {
				if blk.Type != "tool_use" || blk.Name == "" {
					continue
				}
				s.ToolCalls++
				s.ToolBreakdown[blk.Name]++
				if ts > 0 {
					ensureDay(s.ByDay, DayKey(ts)).ToolCalls++
				}
				args := blk.Input
				switch blk.Name {
				case "bash", "bg":
					cmd := copilotStrArg(args, "command")
					if tok := firstShellToken(cmd); tok != "" {
						s.BashCommands[tok]++
					}
					if sk := ships.Classify(cmd); sk != "" {
						s.Ships++
						s.ShipKinds[sk]++
						if ts > 0 {
							ensureDay(s.ByDay, DayKey(ts)).Ships++
						}
					}
				case "read":
					if p := firstNonEmpty(copilotStrArg(args, "file_path"), copilotStrArg(args, "path")); p != "" {
						if !filepath.IsAbs(p) && s.Cwd != "" {
							p = filepath.Join(s.Cwd, p)
						}
						files[state.FileToken(p)] = true
					}
				case "write":
					edited(firstNonEmpty(copilotStrArg(args, "file_path"), copilotStrArg(args, "path")), ts)
					lines(ts, countLines(copilotStrArg(args, "content")), 0)
				case "edit":
					edited(firstNonEmpty(copilotStrArg(args, "file_path"), copilotStrArg(args, "path")), ts)
					if rawEdits, ok := args["edits"].([]any); ok && len(rawEdits) > 0 {
						for _, item := range rawEdits {
							if em, ok := item.(map[string]any); ok {
								lines(ts, countLines(copilotStrArg(em, "new_string")), countLines(copilotStrArg(em, "old_string")))
							}
						}
					} else {
						lines(ts, countLines(copilotStrArg(args, "new_string")), countLines(copilotStrArg(args, "old_string")))
					}
				case "multiedit":
					edited(firstNonEmpty(copilotStrArg(args, "file_path"), copilotStrArg(args, "path")), ts)
					if rawEdits, ok := args["edits"].([]any); ok {
						for _, item := range rawEdits {
							if em, ok := item.(map[string]any); ok {
								lines(ts, countLines(copilotStrArg(em, "new_string")), countLines(copilotStrArg(em, "old_string")))
							}
						}
					}
				case "patch", "apply_patch":
					patch := firstNonEmpty(copilotStrArg(args, "patch_text"), copilotStrArg(args, "patch"), copilotStrArg(args, "input"))
					s.recordPatch(patch, ts, files)
				case "subagent":
					s.Subagents[firstNonEmpty(copilotStrArg(args, "subagent_type"), copilotStrArg(args, "role"), "subagent")]++
				}
			}
		}
	}

	if updatedTs > 0 {
		addTs(updatedTs)
	}
	if s.Cwd != "" {
		s.Project = CleanProjectName(filepath.Base(s.Cwd))
	}
	s.Files = make([]string, 0, len(files))
	for f := range files {
		s.Files = append(s.Files, f)
	}

	if len(records) > 0 {
		sort.Slice(records, func(i, j int) bool { return records[i].ts < records[j].ts })
		s.FirstTs, s.LastTs = records[0].ts, records[len(records)-1].ts
		for i := 1; i < len(records); i++ {
			prev := records[i-1]
			gap := records[i].ts - prev.ts
			if gap > 0 && gap < ActiveGapCapMs {
				s.ActiveMs += gap
				ensureDay(s.ByDay, prev.day).ActiveMs += gap
				ensureDay(s.ByWeek, prev.week).ActiveMs += gap
				ensureDay(s.ByHour, prev.hour).ActiveMs += gap
				if n := len(s.Spans); n > 0 && s.Spans[n-1][1] == prev.ts {
					s.Spans[n-1][1] = records[i].ts
				} else {
					s.Spans = append(s.Spans, [2]int64{prev.ts, records[i].ts})
				}
			}
		}
	}
	return s, nil
}

// jcodeIsUserPrompt reports whether a user-role message is a real prompt
// typed by the user. Tool results (and the image placeholders jcode attaches
// to them) and the auto-poke jcode sends when todos remain are not.
func jcodeIsUserPrompt(content []jcodeBlock) bool {
	hasText := false
	for _, blk := range content {
		switch blk.Type {
		case "tool_result", "tool_reference":
			return false
		case "text":
			t := strings.TrimSpace(blk.Text)
			if t == "" {
				continue
			}
			if jcodeAutoPokeRe.MatchString(t) || strings.HasPrefix(t, "[Attached image associated with the preceding tool result") {
				return false
			}
			hasText = true
		}
	}
	return hasText
}

var jcodeAutoPokeRe = regexp.MustCompile(`^You have \d+ incomplete todos?\. Continue working`)

func jcodeIsInternalDisplayRole(role string) bool {
	switch role {
	case "system", "background_task", "file_activity":
		return true
	}
	return false
}

// jcodeNormalizeUsage converts jcode's provider-raw StoredTokenUsage into
// disjoint (fresh input, output, cache read, cache write) counts.
//
// prompt_tokens is always the whole prompt, but input_tokens means different
// things per message: Anthropic reports fresh input only, while other paths
// (Gemini, OpenAI, some Claude routes) report the whole prompt there too.
// When prompt_tokens is present, fresh input is prompt − cache read − cache
// write; otherwise fall back to the provider guess.
func jcodeNormalizeUsage(raw *jcodeTokenUsage, inputIncludesCacheRead bool) pricing.Usage {
	if raw == nil {
		return pricing.Usage{}
	}
	in := raw.InputTokens
	cr := raw.CacheReadInputTokens
	cw := raw.CacheCreationInputTokens
	if raw.PromptTokens != nil && *raw.PromptTokens > 0 {
		in = *raw.PromptTokens - cr - cw
		if in < 0 {
			in = 0
		}
	} else if inputIncludesCacheRead && cr > 0 {
		if in >= cr {
			in -= cr
		} else {
			in = 0
		}
	}
	return pricing.Usage{
		InputTokens:      in,
		OutputTokens:     raw.OutputTokens,
		CacheReadTokens:  cr,
		CacheWriteTokens: cw,
	}
}
