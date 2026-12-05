// Package limits records Claude Code and Antigravity CLI subscription rate limits.
//
// Both CLIs hand live quota telemetry to their status line command on stdin;
// `vibe-rpc statusline` captures it here so VibeNotch and the dashboard can
// show real 5-hour session and 7-day weekly usage bars with reset times.
//
// Claude Code (https://code.claude.com/docs/en/statusline.md):
//
//	rate_limits.five_hour.{used_percentage,resets_at}
//	rate_limits.seven_day.{used_percentage,resets_at}
//
// Antigravity CLI (`product: "antigravity"`):
//
//	quota.{gemini-5h,gemini-weekly,3p-5h,3p-weekly}.{remaining_fraction,reset_time,reset_in_seconds}
package limits

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/paths"
)

type Window struct {
	UsedPct      float64 `json:"usedPct"`
	ResetsAt     int64   `json:"resetsAt"`               // unix seconds
	PrevResetsAt int64   `json:"prevResetsAt,omitempty"` // unix seconds of previous non-zero window on rollover
	PrevUsedPct  float64 `json:"prevUsedPct,omitempty"`  // usedPct before that rollover
}

// Expired reports whether the window has already reset.
func (w *Window) Expired(now time.Time) bool {
	return w == nil || (w.ResetsAt > 0 && now.Unix() >= w.ResetsAt)
}

// ResetEvent reports whether this window reset within the last maxAge after
// non-zero usage — either because ResetsAt has passed or because a rollover
// was recorded in PrevResetsAt. Returns the reset unix timestamp (seconds)
// and the usage percentage prior to the reset.
func (w *Window) ResetEvent(now time.Time, maxAge time.Duration) (int64, float64, bool) {
	if w == nil {
		return 0, 0, false
	}
	maxSec := int64(maxAge.Seconds())
	if maxSec <= 0 {
		maxSec = 120
	}
	nowSec := now.Unix()
	if w.UsedPct > 0 && w.ResetsAt > 0 && nowSec >= w.ResetsAt && nowSec-w.ResetsAt <= maxSec {
		return w.ResetsAt, w.UsedPct, true
	}
	if w.PrevUsedPct > 0 && w.PrevResetsAt > 0 && nowSec >= w.PrevResetsAt-sameWindowSlackSec && nowSec-w.PrevResetsAt <= maxSec {
		return w.PrevResetsAt, w.PrevUsedPct, true
	}
	return 0, 0, false
}

type Claude struct {
	FiveHour  *Window `json:"fiveHour,omitempty"`
	SevenDay  *Window `json:"sevenDay,omitempty"`
	UpdatedAt int64   `json:"updatedAt"` // unix ms
}

type Antigravity struct {
	GeminiFiveHour     *Window `json:"geminiFiveHour,omitempty"`
	GeminiSevenDay     *Window `json:"geminiSevenDay,omitempty"`
	ThirdPartyFiveHour *Window `json:"thirdPartyFiveHour,omitempty"`
	ThirdPartySevenDay *Window `json:"thirdPartySevenDay,omitempty"`
	PlanTier           string  `json:"planTier,omitempty"`
	ActivePool         string  `json:"activePool,omitempty"` // "gemini" or "3p"
	UpdatedAt          int64   `json:"updatedAt"`            // unix ms
}

func Path() string    { return filepath.Join(paths.DataDir(), "claude-limits.json") }
func AgyPath() string { return filepath.Join(paths.DataDir(), "agy-limits.json") }

// PoolForModel maps a model name/ID to Antigravity's quota pool ("gemini" or "3p").
func PoolForModel(model string) string {
	m := strings.ToLower(strings.TrimSpace(model))
	if m == "" {
		return "gemini"
	}
	for _, tok := range []string{"claude", "opus", "sonnet", "haiku", "anthropic", "gpt", "openai", "o1", "o3", "o4", "3p"} {
		if strings.Contains(m, tok) {
			return "3p"
		}
	}
	return "gemini"
}

// PickPool selects the 5h and 7d windows matching model (or the last active
// pool recorded from statusline), falling back to the other pool if empty.
func (a *Antigravity) PickPool(model string) (string, *Window, *Window) {
	if a == nil {
		return "", nil, nil
	}
	pool := a.ActivePool
	if strings.TrimSpace(model) != "" {
		pool = PoolForModel(model)
	}
	if pool != "3p" {
		pool = "gemini"
	}
	if pool == "3p" {
		if a.ThirdPartyFiveHour != nil || a.ThirdPartySevenDay != nil {
			return "3p", a.ThirdPartyFiveHour, a.ThirdPartySevenDay
		}
		if a.GeminiFiveHour != nil || a.GeminiSevenDay != nil {
			return "gemini", a.GeminiFiveHour, a.GeminiSevenDay
		}
		return "3p", nil, nil
	}
	if a.GeminiFiveHour != nil || a.GeminiSevenDay != nil {
		return "gemini", a.GeminiFiveHour, a.GeminiSevenDay
	}
	if a.ThirdPartyFiveHour != nil || a.ThirdPartySevenDay != nil {
		return "3p", a.ThirdPartyFiveHour, a.ThirdPartySevenDay
	}
	return "gemini", nil, nil
}

// statusInput covers the overlapping slices of Claude Code's and Antigravity CLI's
// status line JSON payloads.
type statusInput struct {
	Product    string `json:"product"`
	PlanTier   string `json:"plan_tier"`
	Model      any    `json:"model"`
	RateLimits *struct {
		FiveHour *rawWindow `json:"five_hour"`
		SevenDay *rawWindow `json:"seven_day"`
	} `json:"rate_limits"`
	Quota map[string]*rawAgyWindow `json:"quota"`
}

type rawWindow struct {
	UsedPercentage *float64 `json:"used_percentage"`
	ResetsAt       int64    `json:"resets_at"`
}

func (r *rawWindow) toWindow() *Window {
	if r == nil || r.UsedPercentage == nil {
		return nil
	}
	return &Window{UsedPct: *r.UsedPercentage, ResetsAt: r.ResetsAt}
}

type rawAgyWindow struct {
	RemainingFraction *float64 `json:"remaining_fraction"`
	ResetTime         string   `json:"reset_time"`
	ResetInSeconds    int64    `json:"reset_in_seconds"`
}

func parseResetTime(s string) int64 {
	if s == "" {
		return 0
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.Unix()
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Unix()
	}
	return 0
}

func (r *rawAgyWindow) toWindow(now time.Time) *Window {
	if r == nil || r.RemainingFraction == nil {
		return nil
	}
	rem := math.Max(0, math.Min(1, *r.RemainingFraction))
	usedPct := (1 - rem) * 100
	resetsAt := parseResetTime(r.ResetTime)
	if resetsAt == 0 && r.ResetInSeconds > 0 {
		resetsAt = now.Unix() + r.ResetInSeconds
	}
	return &Window{UsedPct: usedPct, ResetsAt: resetsAt}
}

func extractModelString(raw any) string {
	switch m := raw.(type) {
	case string:
		return m
	case map[string]any:
		if id, ok := m["id"].(string); ok && id != "" {
			return id
		}
		if dn, ok := m["display_name"].(string); ok && dn != "" {
			return dn
		}
	}
	return ""
}

// SaveFromStatusLine parses a status line payload from either Antigravity CLI
// or Claude Code and stores its rate limits. Payloads without quota/rate_limits
// leave saved files untouched. Returns whether anything was written.
func SaveFromStatusLine(payload []byte, now time.Time) (bool, error) {
	var in statusInput
	if err := json.Unmarshal(payload, &in); err != nil {
		return false, nil
	}
	if len(in.Quota) > 0 {
		incoming := &Antigravity{
			GeminiFiveHour:     in.Quota["gemini-5h"].toWindow(now),
			GeminiSevenDay:     in.Quota["gemini-weekly"].toWindow(now),
			ThirdPartyFiveHour: in.Quota["3p-5h"].toWindow(now),
			ThirdPartySevenDay: in.Quota["3p-weekly"].toWindow(now),
			PlanTier:           strings.TrimSpace(in.PlanTier),
			ActivePool:         PoolForModel(extractModelString(in.Model)),
			UpdatedAt:          now.UnixMilli(),
		}
		if incoming.GeminiFiveHour == nil && incoming.GeminiSevenDay == nil &&
			incoming.ThirdPartyFiveHour == nil && incoming.ThirdPartySevenDay == nil {
			return false, nil
		}
		merged := mergeAntigravity(loadSavedAntigravity(), incoming, now)
		b, err := json.Marshal(merged)
		if err != nil {
			return false, err
		}
		if err := paths.EnsurePrivateDir(filepath.Dir(AgyPath())); err != nil {
			return false, err
		}
		return true, paths.WriteFileAtomic(AgyPath(), b, 0o600)
	}
	if in.RateLimits == nil {
		return false, nil
	}
	incoming := &Claude{
		FiveHour:  in.RateLimits.FiveHour.toWindow(),
		SevenDay:  in.RateLimits.SevenDay.toWindow(),
		UpdatedAt: now.UnixMilli(),
	}
	if incoming.FiveHour == nil && incoming.SevenDay == nil {
		return false, nil
	}
	merged, updated := mergeClaude(loadSaved(), incoming, now)
	if !updated || merged == nil {
		return false, nil
	}
	b, err := json.Marshal(merged)
	if err != nil {
		return false, err
	}
	if err := paths.EnsurePrivateDir(filepath.Dir(Path())); err != nil {
		return false, err
	}
	return true, paths.WriteFileAtomic(Path(), b, 0o600)
}

// sameWindowSlackSec tolerates minor server-side timestamp rounding/sub-second
// drift in resets_at when deciding whether two readings belong to the same
// 5-hour or 7-day window.
const sameWindowSlackSec = 120

func cloneWindow(w *Window) *Window {
	if w == nil {
		return nil
	}
	cp := *w
	return &cp
}

func cloneClaude(c *Claude) *Claude {
	if c == nil {
		return nil
	}
	return &Claude{
		FiveHour:  cloneWindow(c.FiveHour),
		SevenDay:  cloneWindow(c.SevenDay),
		UpdatedAt: c.UpdatedAt,
	}
}

func cloneAntigravity(a *Antigravity) *Antigravity {
	if a == nil {
		return nil
	}
	return &Antigravity{
		GeminiFiveHour:     cloneWindow(a.GeminiFiveHour),
		GeminiSevenDay:     cloneWindow(a.GeminiSevenDay),
		ThirdPartyFiveHour: cloneWindow(a.ThirdPartyFiveHour),
		ThirdPartySevenDay: cloneWindow(a.ThirdPartySevenDay),
		PlanTier:           a.PlanTier,
		ActivePool:         a.ActivePool,
		UpdatedAt:          a.UpdatedAt,
	}
}

func recordRollover(prev, next *Window) *Window {
	out := cloneWindow(next)
	if out == nil {
		return nil
	}
	if prev != nil && prev.UsedPct > 0 && prev.ResetsAt > 0 {
		out.PrevResetsAt = prev.ResetsAt
		out.PrevUsedPct = prev.UsedPct
	} else if prev != nil && prev.PrevResetsAt > out.PrevResetsAt {
		out.PrevResetsAt = prev.PrevResetsAt
		out.PrevUsedPct = prev.PrevUsedPct
	}
	return out
}

func preservePrevReset(picked, other *Window) *Window {
	out := cloneWindow(picked)
	if out == nil || other == nil {
		return out
	}
	if other.PrevResetsAt > out.PrevResetsAt {
		out.PrevResetsAt = other.PrevResetsAt
		out.PrevUsedPct = other.PrevUsedPct
	}
	return out
}

func mergeAgyWindow(prev, next *Window, now time.Time) *Window {
	if next == nil {
		return cloneWindow(prev)
	}
	if prev == nil {
		return cloneWindow(next)
	}
	prevExp := prev.Expired(now)
	nextExp := next.Expired(now)
	if (prevExp && !nextExp) ||
		(prev.ResetsAt > 0 && next.ResetsAt > prev.ResetsAt+sameWindowSlackSec) ||
		(prev.ResetsAt > 0 && next.ResetsAt == 0 && next.UsedPct == 0 && now.Unix() >= prev.ResetsAt-sameWindowSlackSec) {
		return recordRollover(prev, next)
	}
	if nextExp && !prevExp {
		return cloneWindow(prev)
	}
	if prev.ResetsAt > 0 && next.ResetsAt > 0 && prev.ResetsAt > next.ResetsAt+sameWindowSlackSec {
		return cloneWindow(prev)
	}
	return preservePrevReset(next, prev)
}

func mergeAntigravity(prev, incoming *Antigravity, now time.Time) *Antigravity {
	if incoming == nil {
		return prev
	}
	if prev == nil {
		return incoming
	}
	planTier := incoming.PlanTier
	if planTier == "" {
		planTier = prev.PlanTier
	}
	activePool := incoming.ActivePool
	if activePool == "" {
		activePool = prev.ActivePool
	}
	return &Antigravity{
		GeminiFiveHour:     mergeAgyWindow(prev.GeminiFiveHour, incoming.GeminiFiveHour, now),
		GeminiSevenDay:     mergeAgyWindow(prev.GeminiSevenDay, incoming.GeminiSevenDay, now),
		ThirdPartyFiveHour: mergeAgyWindow(prev.ThirdPartyFiveHour, incoming.ThirdPartyFiveHour, now),
		ThirdPartySevenDay: mergeAgyWindow(prev.ThirdPartySevenDay, incoming.ThirdPartySevenDay, now),
		PlanTier:           planTier,
		ActivePool:         activePool,
		UpdatedAt:          incoming.UpdatedAt,
	}
}

// pickWindow chooses the fresher observation for a rate-limit window, returning
// whether b was chosen over a. Within the same unexpired reset window, usage
// cannot decrease, so a stale refresh tick from an idle session never regresses
// a higher reading. When b rolls over to a new window, the previous window's
// reset timestamp and usage are recorded in PrevResetsAt/PrevUsedPct.
func pickWindow(a, b *Window, aAt, bAt int64, now time.Time) (*Window, bool) {
	if b == nil {
		return cloneWindow(a), false
	}
	if a == nil {
		return cloneWindow(b), true
	}
	aExp := a.Expired(now)
	bExp := b.Expired(now)
	if aExp && !bExp {
		return recordRollover(a, b), true
	}
	if bExp && !aExp {
		return cloneWindow(a), false
	}
	if a.ResetsAt > 0 && b.ResetsAt > 0 {
		if b.ResetsAt > a.ResetsAt+sameWindowSlackSec {
			return recordRollover(a, b), true
		}
		if a.ResetsAt > b.ResetsAt+sameWindowSlackSec {
			return cloneWindow(a), false
		}
		if b.UsedPct > a.UsedPct {
			return preservePrevReset(b, a), true
		}
		if a.UsedPct > b.UsedPct {
			return preservePrevReset(a, b), false
		}
		if bAt >= aAt {
			return preservePrevReset(b, a), true
		}
		return preservePrevReset(a, b), false
	}
	if a.ResetsAt > 0 && b.ResetsAt == 0 && b.UsedPct == 0 && a.UsedPct > 0 {
		if now.Unix() >= a.ResetsAt-sameWindowSlackSec {
			return recordRollover(a, b), true
		}
		return preservePrevReset(a, b), false
	}
	if b.ResetsAt > 0 && a.ResetsAt == 0 && a.UsedPct == 0 && b.UsedPct > 0 {
		if now.Unix() >= b.ResetsAt-sameWindowSlackSec {
			return recordRollover(b, a), false
		}
		return preservePrevReset(b, a), true
	}
	if bAt >= aAt {
		return preservePrevReset(b, a), true
	}
	return preservePrevReset(a, b), false
}

// mergeClaude merges two Claude rate-limit snapshots, preferring newer reset
// windows and higher monotonic usage within the same window.
func mergeClaude(a, b *Claude, now time.Time) (*Claude, bool) {
	if b == nil || (b.FiveHour == nil && b.SevenDay == nil) {
		return cloneClaude(a), false
	}
	if a == nil || (a.FiveHour == nil && a.SevenDay == nil) {
		return cloneClaude(b), true
	}
	fh, fhFromB := pickWindow(a.FiveHour, b.FiveHour, a.UpdatedAt, b.UpdatedAt, now)
	sd, sdFromB := pickWindow(a.SevenDay, b.SevenDay, a.UpdatedAt, b.UpdatedAt, now)
	updatedAt := a.UpdatedAt
	if (fhFromB || sdFromB) && b.UpdatedAt > updatedAt {
		updatedAt = b.UpdatedAt
	}
	return &Claude{
		FiveHour:  fh,
		SevenDay:  sd,
		UpdatedAt: updatedAt,
	}, fhFromB || sdFromB
}

func loadSaved() *Claude {
	b, err := os.ReadFile(Path())
	if err != nil {
		return nil
	}
	var c Claude
	if json.Unmarshal(b, &c) != nil {
		return nil
	}
	return &c
}

type claudeConfigUsage struct {
	CachedUsageUtilization *struct {
		FetchedAtMs int64 `json:"fetchedAtMs"`
		Utilization *struct {
			FiveHour *rawCachedWindow `json:"five_hour"`
			SevenDay *rawCachedWindow `json:"seven_day"`
			Limits   []struct {
				Kind     string   `json:"kind"`
				Percent  *float64 `json:"percent"`
				ResetsAt string   `json:"resets_at"`
			} `json:"limits"`
		} `json:"utilization"`
	} `json:"cachedUsageUtilization"`
}

type rawCachedWindow struct {
	Utilization *float64 `json:"utilization"`
	ResetsAt    string   `json:"resets_at"`
}

func (r *rawCachedWindow) toWindow() *Window {
	if r == nil || r.Utilization == nil {
		return nil
	}
	return &Window{
		UsedPct:  *r.Utilization,
		ResetsAt: parseResetTime(r.ResetsAt),
	}
}

var claudeConfigCache struct {
	mu      sync.Mutex
	path    string
	modNano int64
	size    int64
	limits  *Claude
}

// loadClaudeConfigCache reads Claude Code's cachedUsageUtilization from
// ~/.claude.json (updated by /usage and Claude Code's own usage fetches),
// caching the parsed snapshot by file mtime+size so 1s notch-feed polls only
// pay an os.Stat when the file hasn't changed.
func loadClaudeConfigCache() *Claude {
	p := paths.ClaudeConfigPath()
	fi, err := os.Stat(p)
	if err != nil {
		return nil
	}
	modNano := fi.ModTime().UnixNano()
	size := fi.Size()

	claudeConfigCache.mu.Lock()
	var prevCached *Claude
	if claudeConfigCache.path == p {
		if claudeConfigCache.modNano == modNano && claudeConfigCache.size == size {
			cached := cloneClaude(claudeConfigCache.limits)
			claudeConfigCache.mu.Unlock()
			return cached
		}
		prevCached = cloneClaude(claudeConfigCache.limits)
	}
	claudeConfigCache.mu.Unlock()

	parsed := parseClaudeConfigFile(p, fi.ModTime().UnixMilli())
	if prevCached != nil && parsed != nil {
		parsed, _ = mergeClaude(prevCached, parsed, time.Now())
	}

	claudeConfigCache.mu.Lock()
	claudeConfigCache.path = p
	claudeConfigCache.modNano = modNano
	claudeConfigCache.size = size
	claudeConfigCache.limits = cloneClaude(parsed)
	claudeConfigCache.mu.Unlock()

	return parsed
}

func parseClaudeConfigFile(path string, fallbackMs int64) *Claude {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var cfg claudeConfigUsage
	if json.Unmarshal(b, &cfg) != nil || cfg.CachedUsageUtilization == nil || cfg.CachedUsageUtilization.Utilization == nil {
		return nil
	}
	u := cfg.CachedUsageUtilization.Utilization
	fh := u.FiveHour.toWindow()
	sd := u.SevenDay.toWindow()
	for _, lim := range u.Limits {
		if lim.Percent == nil {
			continue
		}
		switch lim.Kind {
		case "session":
			if fh == nil {
				fh = &Window{UsedPct: *lim.Percent, ResetsAt: parseResetTime(lim.ResetsAt)}
			}
		case "weekly_all":
			if sd == nil {
				sd = &Window{UsedPct: *lim.Percent, ResetsAt: parseResetTime(lim.ResetsAt)}
			}
		}
	}
	if fh == nil && sd == nil {
		return nil
	}
	updatedAt := cfg.CachedUsageUtilization.FetchedAtMs
	if updatedAt <= 0 {
		updatedAt = fallbackMs
	}
	return &Claude{
		FiveHour:  fh,
		SevenDay:  sd,
		UpdatedAt: updatedAt,
	}
}

// Load returns the freshest Claude Code limits for tracked agents, or nil if
// neither Claude Code nor jcode is tracked or no limits were recorded.
func Load() *Claude {
	return LoadFor(config.Load())
}

// LoadFor returns the freshest Claude Code limits allowed by cfg.Sources, only
// reading ~/.claude.json when Claude Code is tracked and jcode's Anthropic
// usage cache when jcode is tracked.
func LoadFor(cfg config.Config) *Claude {
	wantClaude := cfg.Sources.WantClaude()
	wantJcode := cfg.Sources.WantJcode()
	if !wantClaude && !wantJcode {
		return nil
	}
	now := time.Now()
	var merged *Claude
	if wantClaude {
		merged, _ = mergeClaude(loadSaved(), loadClaudeConfigCache(), now)
	}
	if wantJcode {
		merged, _ = mergeClaude(merged, loadJcodeAnthropicUsageCache(), now)
	}
	return merged
}

type jcodeUsageEntry struct {
	LastGood *jcodeUsageSnapshot `json:"last_good"`
}

type jcodeUsageSnapshot struct {
	FetchedUnixMs    int64    `json:"fetched_unix_ms"`
	FiveHour         *float64 `json:"five_hour"`
	FiveHourResetsAt string   `json:"five_hour_resets_at"`
	SevenDay         *float64 `json:"seven_day"`
	SevenDayResetsAt string   `json:"seven_day_resets_at"`
}

func jcodeRatioWindow(ratio *float64, resetsAt string) *Window {
	if ratio == nil || math.IsNaN(*ratio) || math.IsInf(*ratio, 0) || *ratio < 0 || *ratio > 1 {
		return nil
	}
	res := parseResetTime(resetsAt)
	if res == 0 && *ratio == 0 {
		return nil
	}
	return &Window{
		UsedPct:  *ratio * 100,
		ResetsAt: res,
	}
}

var jcodeUsageCache struct {
	mu      sync.Mutex
	path    string
	modNano int64
	size    int64
	limits  *Claude
}

// loadJcodeAnthropicUsageCache reads jcode's cross-process Anthropic OAuth
// usage cache ($JCODE_HOME/anthropic_usage_cache.json, default ~/.jcode/...),
// updated on every Anthropic OAuth response header and /usage fetch.
func loadJcodeAnthropicUsageCache() *Claude {
	p := paths.JcodeAnthropicUsageCachePath()
	fi, err := os.Stat(p)
	if err != nil {
		return nil
	}
	modNano := fi.ModTime().UnixNano()
	size := fi.Size()

	jcodeUsageCache.mu.Lock()
	var prevCached *Claude
	if jcodeUsageCache.path == p {
		if jcodeUsageCache.modNano == modNano && jcodeUsageCache.size == size {
			cached := cloneClaude(jcodeUsageCache.limits)
			jcodeUsageCache.mu.Unlock()
			return cached
		}
		prevCached = cloneClaude(jcodeUsageCache.limits)
	}
	jcodeUsageCache.mu.Unlock()

	parsed := parseJcodeAnthropicUsageFile(p, fi.ModTime().UnixMilli())
	if prevCached != nil && parsed != nil {
		parsed, _ = mergeClaude(prevCached, parsed, time.Now())
	}

	jcodeUsageCache.mu.Lock()
	jcodeUsageCache.path = p
	jcodeUsageCache.modNano = modNano
	jcodeUsageCache.size = size
	jcodeUsageCache.limits = cloneClaude(parsed)
	jcodeUsageCache.mu.Unlock()

	return parsed
}

func parseJcodeAnthropicUsageFile(path string, fallbackMs int64) *Claude {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var entries map[string]jcodeUsageEntry
	if json.Unmarshal(b, &entries) != nil || len(entries) == 0 {
		return nil
	}
	var best *Claude
	bestKey := ""
	for k, e := range entries {
		if e.LastGood == nil {
			continue
		}
		fh := jcodeRatioWindow(e.LastGood.FiveHour, e.LastGood.FiveHourResetsAt)
		sd := jcodeRatioWindow(e.LastGood.SevenDay, e.LastGood.SevenDayResetsAt)
		if fh == nil && sd == nil {
			continue
		}
		updatedAt := e.LastGood.FetchedUnixMs
		if updatedAt <= 0 {
			updatedAt = fallbackMs
		}
		cand := &Claude{FiveHour: fh, SevenDay: sd, UpdatedAt: updatedAt}
		if best == nil || cand.UpdatedAt > best.UpdatedAt || (cand.UpdatedAt == best.UpdatedAt && k < bestKey) {
			best = cand
			bestKey = k
		}
	}
	return best
}

// LoadAntigravity returns the freshest Antigravity limits for tracked agents,
// or nil if neither Antigravity nor jcode is tracked or no limits were recorded.
func LoadAntigravity() *Antigravity {
	return LoadAntigravityFor(config.Load())
}

func loadSavedAntigravity() *Antigravity {
	b, err := os.ReadFile(AgyPath())
	if err != nil {
		return nil
	}
	var a Antigravity
	if json.Unmarshal(b, &a) != nil {
		return nil
	}
	return &a
}

// mergeAntigravityReadings merges two Antigravity quota snapshots (e.g.
// agy-limits.json from Antigravity CLI and jcode's antigravity_models_cache.json),
// preferring newer reset windows and higher monotonic usage within the same window.
func mergeAntigravityReadings(a, b *Antigravity, now time.Time) *Antigravity {
	if b == nil {
		return cloneAntigravity(a)
	}
	if a == nil {
		return cloneAntigravity(b)
	}
	g5, g5B := pickWindow(a.GeminiFiveHour, b.GeminiFiveHour, a.UpdatedAt, b.UpdatedAt, now)
	g7, g7B := pickWindow(a.GeminiSevenDay, b.GeminiSevenDay, a.UpdatedAt, b.UpdatedAt, now)
	p5, p5B := pickWindow(a.ThirdPartyFiveHour, b.ThirdPartyFiveHour, a.UpdatedAt, b.UpdatedAt, now)
	p7, p7B := pickWindow(a.ThirdPartySevenDay, b.ThirdPartySevenDay, a.UpdatedAt, b.UpdatedAt, now)

	updatedAt := a.UpdatedAt
	if (g5B || g7B || p5B || p7B) && b.UpdatedAt > updatedAt {
		updatedAt = b.UpdatedAt
	}
	planTier := a.PlanTier
	if b.PlanTier != "" && (planTier == "" || b.UpdatedAt >= a.UpdatedAt) {
		planTier = b.PlanTier
	}
	activePool := a.ActivePool
	if b.ActivePool != "" && (activePool == "" || b.UpdatedAt > a.UpdatedAt) {
		activePool = b.ActivePool
	}
	return &Antigravity{
		GeminiFiveHour:     g5,
		GeminiSevenDay:     g7,
		ThirdPartyFiveHour: p5,
		ThirdPartySevenDay: p7,
		PlanTier:           planTier,
		ActivePool:         activePool,
		UpdatedAt:          updatedAt,
	}
}

type jcodeAgyModelsCache struct {
	Models         []jcodeAgyModel `json:"models"`
	FetchedAt      string          `json:"fetched_at_rfc3339"`
	DefaultModelID string          `json:"default_model_id"`
}

type jcodeAgyModel struct {
	ID                     string `json:"id"`
	ResetTime              string `json:"reset_time"`
	ModelProvider          string `json:"model_provider"`
	Recommended            bool   `json:"recommended"`
	RemainingFractionMilli *int   `json:"remaining_fraction_milli"`
}

func jcodeAgyModelPool(id, provider string) string {
	switch strings.ToUpper(strings.TrimSpace(provider)) {
	case "MODEL_PROVIDER_GOOGLE":
		return "gemini"
	case "MODEL_PROVIDER_ANTHROPIC", "MODEL_PROVIDER_OPENAI":
		return "3p"
	}
	return PoolForModel(id)
}

func parseRFC3339Ms(s string) int64 {
	if s == "" {
		return 0
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UnixMilli()
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UnixMilli()
	}
	return 0
}

var jcodeAgyCache struct {
	mu      sync.Mutex
	path    string
	modNano int64
	size    int64
	limits  *Antigravity
}

// loadJcodeAntigravityCache reads jcode's persisted Antigravity model catalog
// cache (antigravity_models_cache.json), which carries per-model 5-hour quota
// readings from /v1internal:fetchAvailableModels.
func loadJcodeAntigravityCache() *Antigravity {
	p := paths.JcodeAntigravityModelsCachePath()
	fi, err := os.Stat(p)
	if err != nil {
		return nil
	}
	modNano := fi.ModTime().UnixNano()
	size := fi.Size()

	jcodeAgyCache.mu.Lock()
	var prevCached *Antigravity
	if jcodeAgyCache.path == p {
		if jcodeAgyCache.modNano == modNano && jcodeAgyCache.size == size {
			cached := cloneAntigravity(jcodeAgyCache.limits)
			jcodeAgyCache.mu.Unlock()
			return cached
		}
		prevCached = cloneAntigravity(jcodeAgyCache.limits)
	}
	jcodeAgyCache.mu.Unlock()

	parsed := parseJcodeAntigravityModelsFile(p, fi.ModTime().UnixMilli())
	if prevCached != nil && parsed != nil {
		parsed = mergeAntigravityReadings(prevCached, parsed, time.Now())
	}

	jcodeAgyCache.mu.Lock()
	jcodeAgyCache.path = p
	jcodeAgyCache.modNano = modNano
	jcodeAgyCache.size = size
	jcodeAgyCache.limits = cloneAntigravity(parsed)
	jcodeAgyCache.mu.Unlock()

	return parsed
}

func parseJcodeAntigravityModelsFile(path string, fallbackMs int64) *Antigravity {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var cache jcodeAgyModelsCache
	if json.Unmarshal(b, &cache) != nil || len(cache.Models) == 0 {
		return nil
	}

	pickPoolWindow := func(wantPool string) *Window {
		hasRec := false
		for _, m := range cache.Models {
			if m.RemainingFractionMilli == nil || strings.HasPrefix(strings.ToLower(strings.TrimSpace(m.ID)), "tab_") {
				continue
			}
			if jcodeAgyModelPool(m.ID, m.ModelProvider) == wantPool && m.Recommended {
				hasRec = true
				break
			}
		}
		var best *Window
		for _, m := range cache.Models {
			if m.RemainingFractionMilli == nil || strings.HasPrefix(strings.ToLower(strings.TrimSpace(m.ID)), "tab_") {
				continue
			}
			if jcodeAgyModelPool(m.ID, m.ModelProvider) != wantPool {
				continue
			}
			if hasRec && !m.Recommended {
				continue
			}
			milli := *m.RemainingFractionMilli
			if milli < 0 {
				milli = 0
			} else if milli > 1000 {
				milli = 1000
			}
			usedPct := float64(1000-milli) / 10.0
			resetsAt := parseResetTime(m.ResetTime)
			if usedPct == 0 {
				// Google's fetchAvailableModels returns a synthetic now+5h
				// reset_time for untouched pools; match agy CLI's 0-reset form.
				resetsAt = 0
			}
			cand := &Window{UsedPct: usedPct, ResetsAt: resetsAt}
			if best == nil ||
				cand.UsedPct > best.UsedPct ||
				(cand.UsedPct == best.UsedPct && cand.ResetsAt > 0 && (best.ResetsAt == 0 || cand.ResetsAt < best.ResetsAt)) {
				best = cand
			}
		}
		return best
	}

	g5 := pickPoolWindow("gemini")
	p5 := pickPoolWindow("3p")
	if g5 == nil && p5 == nil {
		return nil
	}
	updatedAt := parseRFC3339Ms(cache.FetchedAt)
	if updatedAt <= 0 {
		updatedAt = fallbackMs
	}
	activePool := ""
	if strings.TrimSpace(cache.DefaultModelID) != "" {
		activePool = PoolForModel(cache.DefaultModelID)
	}
	return &Antigravity{
		GeminiFiveHour:     g5,
		ThirdPartyFiveHour: p5,
		ActivePool:         activePool,
		UpdatedAt:          updatedAt,
	}
}

// LoadAntigravityFor returns the freshest Antigravity limits allowed by
// cfg.Sources, merging Antigravity CLI's saved statusline quotas with jcode's
// Antigravity model catalog cache when jcode is tracked.
func LoadAntigravityFor(cfg config.Config) *Antigravity {
	wantAgy := cfg.Sources.WantAntigravity()
	wantJcode := cfg.Sources.WantJcode()
	if !wantAgy && !wantJcode {
		return nil
	}
	now := time.Now()
	var merged *Antigravity
	if wantAgy {
		merged = loadSavedAntigravity()
	}
	if wantJcode {
		merged = mergeAntigravityReadings(merged, loadJcodeAntigravityCache(), now)
	}
	return merged
}
