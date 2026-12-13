package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/paths"
)

type SourcesConfig struct {
	Antigravity *bool `json:"antigravity,omitempty"`
	Claude      *bool `json:"claude,omitempty"`
	OpenCode    *bool `json:"opencode,omitempty"`
	Codex       *bool `json:"codex,omitempty"`
	Copilot     *bool `json:"copilot,omitempty"`
	Jcode       *bool `json:"jcode,omitempty"`
}

func (s SourcesConfig) WantAntigravity() bool {
	return s.Antigravity == nil || *s.Antigravity
}

func (s SourcesConfig) WantClaude() bool {
	return s.Claude == nil || *s.Claude
}

func (s SourcesConfig) WantOpenCode() bool {
	return s.OpenCode == nil || *s.OpenCode
}

func (s SourcesConfig) WantCodex() bool {
	return s.Codex == nil || *s.Codex
}

func (s SourcesConfig) WantCopilot() bool {
	return s.Copilot == nil || *s.Copilot
}

func (s SourcesConfig) WantJcode() bool {
	return s.Jcode == nil || *s.Jcode
}

// Agents are the coding agents vibe-rpc knows, in display order.
var Agents = []string{"antigravity", "claude", "opencode", "codex", "copilot", "jcode"}

// AgentName is an agent's display name.
func AgentName(key string) string {
	switch key {
	case "claude":
		return "Claude Code"
	case "opencode":
		return "OpenCode"
	case "codex":
		return "Codex"
	case "copilot":
		return "Copilot"
	case "jcode":
		return "jcode"
	}
	return "Antigravity"
}

// JoinAgentNames lists agents' display names as prose: "A", "A or B",
// "A, B or C" (conj is "or" / "and"). Empty when keys is empty.
func JoinAgentNames(keys []string, conj string) string {
	names := make([]string, len(keys))
	for i, k := range keys {
		names[i] = AgentName(k)
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " " + conj + " " + names[len(names)-1]
}

// Tracks reports whether vibe-rpc records an agent at all (stats, dashboard,
// notch). Unknown sources fall under Antigravity, the original default.
func (s SourcesConfig) Tracks(agent string) bool {
	switch agent {
	case "claude":
		return s.WantClaude()
	case "opencode":
		return s.WantOpenCode()
	case "codex":
		return s.WantCodex()
	case "copilot":
		return s.WantCopilot()
	case "jcode":
		return s.WantJcode()
	}
	return s.WantAntigravity()
}

// DiscordSourcesConfig picks which tracked agents may appear in Discord Rich
// Presence. A hidden agent is still tracked; it just never drives the card.
type DiscordSourcesConfig struct {
	Antigravity *bool `json:"antigravity,omitempty"`
	Claude      *bool `json:"claude,omitempty"`
	OpenCode    *bool `json:"opencode,omitempty"`
	Codex       *bool `json:"codex,omitempty"`
	Copilot     *bool `json:"copilot,omitempty"`
	Jcode       *bool `json:"jcode,omitempty"`
}

func (d DiscordSourcesConfig) allows(agent string) bool {
	var b *bool
	switch agent {
	case "claude":
		b = d.Claude
	case "opencode":
		b = d.OpenCode
	case "codex":
		b = d.Codex
	case "copilot":
		b = d.Copilot
	case "jcode":
		b = d.Jcode
	default:
		b = d.Antigravity
	}
	return b == nil || *b
}

// ShowOnDiscord reports whether agent may appear in Rich Presence: it must be
// tracked and not hidden from Discord.
func (c Config) ShowOnDiscord(agent string) bool {
	return c.Sources.Tracks(agent) && c.DiscordSources.allows(agent)
}

type GoalsConfig struct {
	DailyHours   float64 `json:"dailyHours,omitempty"`
	DailyPrompts int     `json:"dailyPrompts,omitempty"`
	WeeklyHours  float64 `json:"weeklyHours,omitempty"`
}

type BudgetConfig struct {
	Monthly   float64 `json:"monthly,omitempty"`
	WarnAtPct int     `json:"warnAtPct,omitempty"`
	// CopilotPremiumRequests is the Copilot plan's monthly premium-request
	// allowance (e.g. 300 on Pro). Copilot CLI doesn't store it locally, so
	// the Copilot limit bar needs it to show a percentage; 0 shows a count.
	CopilotPremiumRequests int `json:"copilotPremiumRequests,omitempty"`
}

type WebhookConfig struct {
	URL string   `json:"url,omitempty"`
	On  []string `json:"on,omitempty"`
}

type NotifyConfig struct {
	Enabled        bool  `json:"enabled"`
	OnNotification *bool `json:"onNotification,omitempty"`
}

type TriggerConfig struct {
	Match          string `json:"match"`
	Details        string `json:"details"`
	State          string `json:"state"`
	LargeImageText string `json:"largeImageText,omitempty"`
}

// NotchConfig controls VibeNotch, the macOS notch companion app.
type NotchConfig struct {
	// Enabled keeps VibeNotch running: the daemon launches it (and so it
	// returns at login via the daemon's autostart); disabling quits it.
	Enabled bool `json:"enabled"`
	// FinishAlerts shows a short banner when an agent finishes a turn.
	// Unset means on.
	FinishAlerts *bool `json:"finishAlerts,omitempty"`
	// LimitResetAlerts shows a short banner when a 5-hour or weekly usage
	// limit resets after non-zero usage. Unset means on.
	LimitResetAlerts *bool `json:"limitResetAlerts,omitempty"`
	// Edge is the screen edge VibeNotch docks to on Linux: "top" (the
	// default), "bottom", "left" or "right". macOS always uses the notch.
	Edge string `json:"edge,omitempty"`
	// Offset is where along that edge it sits, from 0 (left or top) to 1
	// (right or bottom). Unset means centred.
	Offset *float64 `json:"offset,omitempty"`
	// Theme is VibeNotch's palette: "auto" (the default) uses the
	// @define-color palette of noren's sheet on macOS or waybar's on Linux
	// when there is one, else "mono"; "mono" always uses the built-in
	// monochrome glass.
	Theme string `json:"theme,omitempty"`
	// Display is the screen VibeNotch uses on macOS: "builtin" (the default:
	// the notched built-in display, else the main one, e.g. with the lid
	// closed), "main" (the display with the menu bar) or "focused" (follows
	// makiwm's focused output).
	Display string `json:"display,omitempty"`
	// QuietDuringFocus holds "finished" and "limit reset" banners while a
	// macOS Focus (Do Not Disturb, Work, …) is on. Unset means on.
	QuietDuringFocus *bool `json:"quietDuringFocus,omitempty"`
}

// DefaultMobilePort is the LAN port the daemon listens on when the Android
// companion server is enabled. Separate from the localhost-only dashboard port.
const DefaultMobilePort = 47476

// MobileConfig controls the direct PC-to-Android companion HTTP/SSE server.
// Off by default; when enabled, the background daemon serves read-only
// dashboard and notch-feed endpoints authenticated by Token.
type MobileConfig struct {
	Enabled bool   `json:"enabled"`
	Port    int    `json:"port,omitempty"`
	Token   string `json:"token,omitempty"`
}

// ListenPort returns the configured mobile port, or DefaultMobilePort.
func (m MobileConfig) ListenPort() int {
	if m.Port > 0 && m.Port < 65536 {
		return m.Port
	}
	return DefaultMobilePort
}

// GenerateMobileToken returns a fresh 256-bit random hex bearer token.
func GenerateMobileToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// DefaultReadmeSyncBranch is the orphan branch used for GitHub README widgets
// so main branch history and contribution graphs stay clean.
const (
	DefaultReadmeSyncBranch      = "vibe-rpc-stats"
	DefaultReadmeSyncIntervalMin = 60
	MinReadmeSyncIntervalMin     = 5
	DefaultReadmeSyncScale       = 2.0
)

// ReadmeSyncConfig controls automatic GitHub README stats image syncing.
// When enabled, the daemon periodically renders configured PNG cards and
// force-pushes them to a single-commit orphan branch.
type ReadmeSyncConfig struct {
	Enabled     bool     `json:"enabled"`
	Remote      string   `json:"remote,omitempty"`
	Branch      string   `json:"branch,omitempty"`
	IntervalMin int      `json:"intervalMin,omitempty"`
	Scale       float64  `json:"scale,omitempty"`
	Cards       []string `json:"cards,omitempty"`
}

func (r ReadmeSyncConfig) EffectiveBranch() string {
	b := strings.TrimSpace(r.Branch)
	if b == "" {
		return DefaultReadmeSyncBranch
	}
	return b
}

func (r ReadmeSyncConfig) EffectiveIntervalMin() int {
	if r.IntervalMin <= 0 {
		return DefaultReadmeSyncIntervalMin
	}
	if r.IntervalMin < MinReadmeSyncIntervalMin {
		return MinReadmeSyncIntervalMin
	}
	return r.IntervalMin
}

func (r ReadmeSyncConfig) EffectiveScale() float64 {
	if r.Scale < 1 || r.Scale > 4 || math.IsNaN(r.Scale) {
		return DefaultReadmeSyncScale
	}
	return r.Scale
}

func (r ReadmeSyncConfig) EffectiveCards() []string {
	if len(r.Cards) == 0 {
		return []string{"activity"}
	}
	out := make([]string, 0, len(r.Cards))
	for _, c := range r.Cards {
		c = strings.ToLower(strings.TrimSpace(c))
		if c != "" {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return []string{"activity"}
	}
	return out
}

var githubSlugRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// ResolveRemote expands an "owner/repo" shorthand into an SSH GitHub URL, or
// returns the trimmed remote URL/path as-is.
func (r ReadmeSyncConfig) ResolveRemote() string {
	rem := strings.TrimSpace(r.Remote)
	if rem == "" {
		return ""
	}
	if githubSlugRe.MatchString(rem) {
		return "git@github.com:" + rem + ".git"
	}
	return rem
}

// GitHubSlug extracts "owner/repo" when Remote points at GitHub (or uses
// owner/repo shorthand), returning "" for non-GitHub remotes.
func (r ReadmeSyncConfig) GitHubSlug() string {
	rem := strings.TrimSpace(r.Remote)
	if rem == "" {
		return ""
	}
	if githubSlugRe.MatchString(rem) {
		return rem
	}
	for _, prefix := range []string{"git@github.com:", "https://github.com/", "http://github.com/", "ssh://git@github.com/"} {
		if strings.HasPrefix(rem, prefix) {
			slug := strings.TrimPrefix(rem, prefix)
			slug = strings.TrimSuffix(slug, ".git")
			slug = strings.TrimSuffix(slug, "/")
			if githubSlugRe.MatchString(slug) {
				return slug
			}
		}
	}
	return ""
}

// RawURL returns the raw.githubusercontent.com URL for a synced file if Remote
// points at GitHub, or "" otherwise.
func (r ReadmeSyncConfig) RawURL(filename string) string {
	slug := r.GitHubSlug()
	if slug == "" {
		return ""
	}
	return fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s", slug, r.EffectiveBranch(), filename)
}

// NotchEdges are the screen edges VibeNotch can dock to on Linux.
var NotchEdges = []string{"top", "bottom", "left", "right"}

// ValidNotchEdge reports whether e is one of NotchEdges.
func ValidNotchEdge(e string) bool {
	for _, x := range NotchEdges {
		if e == x {
			return true
		}
	}
	return false
}

// NotchThemes are the palettes VibeNotch can use.
var NotchThemes = []string{"auto", "mono"}

// ValidNotchTheme reports whether t is one of NotchThemes.
func ValidNotchTheme(t string) bool {
	for _, x := range NotchThemes {
		if t == x {
			return true
		}
	}
	return false
}

// ThemeName is VibeNotch's palette ("auto" unless set).
func (n NotchConfig) ThemeName() string {
	if ValidNotchTheme(n.Theme) {
		return n.Theme
	}
	return "auto"
}

// NotchDisplays are the screens VibeNotch can pick on macOS.
var NotchDisplays = []string{"builtin", "main", "focused"}

// ValidNotchDisplay reports whether d is one of NotchDisplays.
func ValidNotchDisplay(d string) bool {
	for _, x := range NotchDisplays {
		if d == x {
			return true
		}
	}
	return false
}

// DisplayName is the screen VibeNotch uses on macOS ("builtin" unless set).
func (n NotchConfig) DisplayName() string {
	if ValidNotchDisplay(n.Display) {
		return n.Display
	}
	return "builtin"
}

// WantsQuietDuringFocus reports whether banners wait out a macOS Focus
// (default on).
func (n NotchConfig) WantsQuietDuringFocus() bool {
	return n.QuietDuringFocus == nil || *n.QuietDuringFocus
}

// DockEdge is the edge VibeNotch docks to on Linux ("top" unless set).
func (n NotchConfig) DockEdge() string {
	if ValidNotchEdge(n.Edge) {
		return n.Edge
	}
	return "top"
}

// DockOffset is the position along DockEdge, 0–1 (0.5 unless set).
func (n NotchConfig) DockOffset() float64 {
	if n.Offset == nil || math.IsNaN(*n.Offset) {
		return 0.5
	}
	return math.Max(0, math.Min(1, *n.Offset))
}

// WantsFinishAlerts reports whether the "finished" banner is on (default on).
func (n NotchConfig) WantsFinishAlerts() bool { return n.FinishAlerts == nil || *n.FinishAlerts }

// WantsLimitResetAlerts reports whether limit-reset banners are on (default on).
func (n NotchConfig) WantsLimitResetAlerts() bool {
	return n.LimitResetAlerts == nil || *n.LimitResetAlerts
}

// DecisionsConfig lets VibeNotch answer an agent's permission prompt (Allow
// once / Deny). Off by default: while it is on, the agent's hook holds the
// prompt for up to TimeoutSec waiting for an answer from the notch, then
// falls back to the agent's own prompt. Nothing is ever allowed on a timeout.
type DecisionsConfig struct {
	Enabled bool `json:"enabled"`
	// TimeoutSec is how long the hook waits for an answer; 0 means
	// DefaultDecisionTimeoutSec.
	TimeoutSec int `json:"timeoutSec,omitempty"`
}

const (
	DefaultDecisionTimeoutSec = 30
	MinDecisionTimeoutSec     = 5
	// MaxDecisionTimeoutSec stays well under the agents' own hook timeouts
	// (Claude Code allows a command hook 600 s), and the terminal prompt
	// waits behind the hook, so a long wait only delays it.
	MaxDecisionTimeoutSec = 120
)

// Timeout is how long a hook waits for a decision; 0 when decisions are off.
func (d DecisionsConfig) Timeout() time.Duration {
	if !d.Enabled {
		return 0
	}
	sec := d.TimeoutSec
	switch {
	case sec <= 0:
		sec = DefaultDecisionTimeoutSec
	case sec < MinDecisionTimeoutSec:
		sec = MinDecisionTimeoutSec
	case sec > MaxDecisionTimeoutSec:
		sec = MaxDecisionTimeoutSec
	}
	return time.Duration(sec) * time.Second
}

// EffectiveTimeoutSec is the wait shown in Settings (the default when unset).
func (d DecisionsConfig) EffectiveTimeoutSec() int {
	if d.TimeoutSec <= 0 {
		return DefaultDecisionTimeoutSec
	}
	return d.TimeoutSec
}

type PrivacyConfig struct {
	Patterns                []string `json:"patterns,omitempty"`
	Mode                    string   `json:"mode,omitempty"`
	AutoDetectGithubPrivate *bool    `json:"autoDetectGithubPrivate,omitempty"`
	GithubPrivateMode       string   `json:"githubPrivateMode,omitempty"`
}

type Frame struct {
	Details        string   `json:"details,omitempty"`
	State          string   `json:"state,omitempty"`
	LargeImageText string   `json:"largeImageText,omitempty"`
	Requires       Requires `json:"requires,omitempty"`
}

// Requires unmarshals either a single JSON string or a JSON array of strings.
type Requires []string

func (r *Requires) UnmarshalJSON(data []byte) error {
	var single string
	if err := json.Unmarshal(data, &single); err == nil {
		if single != "" {
			*r = []string{single}
		} else {
			*r = nil
		}
		return nil
	}
	var list []string
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	*r = list
	return nil
}

type StatusTemplate struct {
	Details        string  `json:"details,omitempty"`
	State          string  `json:"state,omitempty"`
	LargeImageText string  `json:"largeImageText,omitempty"`
	Rotation       []Frame `json:"rotation,omitempty"`
}

type Button struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type PresenceConfig struct {
	LargeImageKey  string                    `json:"largeImageKey,omitempty"`
	LargeImageText string                    `json:"largeImageText,omitempty"`
	SmallImageKey  string                    `json:"smallImageKey,omitempty"`
	SmallImageText string                    `json:"smallImageText,omitempty"`
	ByStatus       map[string]StatusTemplate `json:"byStatus,omitempty"`
	Rotation       []Frame                   `json:"rotation,omitempty"`
	Details        string                    `json:"details,omitempty"`
	State          string                    `json:"state,omitempty"`
	GithubButton   *bool                     `json:"githubButton,omitempty"`
	Buttons        []Button                  `json:"buttons,omitempty"`
}

type Config struct {
	ClientID                string               `json:"clientId"`
	AppName                 string               `json:"appName"`
	Sources                 SourcesConfig        `json:"sources"`
	DiscordSources          DiscordSourcesConfig `json:"discordSources"`
	DynamicAppName          *bool                `json:"dynamicAppName,omitempty"`
	UpdateIntervalMs        int                  `json:"updateIntervalMs"`
	RotationIntervalMs      int                  `json:"rotationIntervalMs"`
	Autostart               *bool                `json:"autostart,omitempty"`
	MinActivityGapMs        int                  `json:"minActivityGapMs"`
	MaxActivityWrites       int                  `json:"maxActivityWrites"`
	ActivityWindowMs        int                  `json:"activityWindowMs"`
	PresenceKeepaliveSec    *int                 `json:"presenceKeepaliveSec,omitempty"`
	RescanIntervalSec       int                  `json:"rescanIntervalSec"`
	IdleThresholdSec        int                  `json:"idleThresholdSec"`
	StaleSessionMin         int                  `json:"staleSessionMin"`
	LiveSessionThresholdSec int                  `json:"liveSessionThresholdSec,omitempty"`
	IdleWhenOpen            bool                 `json:"idleWhenOpen"`
	ProcessDetection        *bool                `json:"processDetection,omitempty"`
	HideWhenStale           *bool                `json:"hideWhenStale,omitempty"`
	NotificationWindowSec   int                  `json:"notificationWindowSec"`
	ShippedFrameSec         int                  `json:"shippedFrameSec"`
	Goals                   GoalsConfig          `json:"goals"`
	Budget                  BudgetConfig         `json:"budget"`
	Webhook                 WebhookConfig        `json:"webhook"`
	Notify                  NotifyConfig         `json:"notify"`
	Triggers                []TriggerConfig      `json:"triggers,omitempty"`
	TriggerFrameSec         int                  `json:"triggerFrameSec"`
	Privacy                 PrivacyConfig        `json:"privacy"`
	Notch                   NotchConfig          `json:"notch"`
	Decisions               DecisionsConfig      `json:"decisions"`
	Mobile                  MobileConfig         `json:"mobile"`
	ReadmeSync              ReadmeSyncConfig     `json:"readmeSync,omitempty"`
	ShowElapsed             *bool                `json:"showElapsed,omitempty"`
	ShowPartySize           *bool                `json:"showPartySize,omitempty"`
	ActivityType            int                  `json:"activityType"`
	GifBaseURL              string               `json:"gifBaseUrl,omitempty"`
	StatusAssets            map[string]string    `json:"statusAssets"`
	ClaudeStatusAssets      map[string]string    `json:"claudeStatusAssets,omitempty"`
	// OpenCodeStatusAssets is the status art for OpenCode sessions.
	OpenCodeStatusAssets map[string]string `json:"openCodeStatusAssets,omitempty"`
	// CodexStatusAssets is the status art for Codex sessions.
	CodexStatusAssets map[string]string `json:"codexStatusAssets,omitempty"`
	// CopilotStatusAssets is the status art for Copilot CLI sessions.
	CopilotStatusAssets map[string]string `json:"copilotStatusAssets,omitempty"`
	// JcodeStatusAssets is the status art for jcode sessions.
	JcodeStatusAssets map[string]string `json:"jcodeStatusAssets,omitempty"`
	ModelAssets       map[string]string `json:"modelAssets,omitempty"`
	Presence          PresenceConfig    `json:"presence"`
	StatusIcons       map[string]string `json:"statusIcons"`
}

func BoolPtr(v bool) *bool { return &v }

func (c Config) IsAutostart() bool        { return c.Autostart == nil || *c.Autostart }
func (c Config) IsDynamicAppName() bool   { return c.DynamicAppName == nil || *c.DynamicAppName }
func (c Config) IsProcessDetection() bool { return c.ProcessDetection == nil || *c.ProcessDetection }
func (c Config) IsHideWhenStale() bool    { return c.HideWhenStale == nil || *c.HideWhenStale }
func (c Config) IsShowElapsed() bool      { return c.ShowElapsed == nil || *c.ShowElapsed }
func (c Config) IsShowPartySize() bool    { return c.ShowPartySize == nil || *c.ShowPartySize }
func (c Config) IsGithubButton() bool {
	return c.Presence.GithubButton == nil || *c.Presence.GithubButton
}

// Clone returns a deep copy of Config so mutations never alias nested maps or slices.
func (c Config) Clone() Config {
	b, err := json.Marshal(c)
	if err != nil {
		return c
	}
	var out Config
	if err := json.Unmarshal(b, &out); err != nil {
		return c
	}
	return out
}

const (
	DefaultClientID = "1575595772760559656"
	LegacyClientID  = "1506443909406920948"
	// GifAssetVersion is appended as ?v= to hosted GIF URLs; bump it whenever the
	// GIFs change or Discord caches a broken fetch.
	GifAssetVersion   = "3"
	DefaultGifBaseURL = "https://cdn.jsdelivr.net/gh/chauveaul/vibe-rpc@main/internal/server/assets/gifs"
)

var Statuses = []string{"working", "thinking", "compacting", "shipped", "notification", "idle", "dual"}

func Default() Config {
	return Config{
		ClientID:              DefaultClientID,
		AppName:               "Antigravity",
		GifBaseURL:            DefaultGifBaseURL,
		Sources:               SourcesConfig{Antigravity: BoolPtr(true), Claude: BoolPtr(true)},
		DynamicAppName:        BoolPtr(true),
		UpdateIntervalMs:      4000,
		RotationIntervalMs:    12000,
		Autostart:             BoolPtr(true),
		MinActivityGapMs:      4000,
		MaxActivityWrites:     4,
		ActivityWindowMs:      20000,
		RescanIntervalSec:     300,
		IdleThresholdSec:      60,
		StaleSessionMin:       5,
		IdleWhenOpen:          false,
		ProcessDetection:      BoolPtr(true),
		HideWhenStale:         BoolPtr(true),
		NotificationWindowSec: 8,
		ShippedFrameSec:       60,
		Budget:                BudgetConfig{WarnAtPct: 80},
		Webhook:               WebhookConfig{On: []string{"shipped", "notification"}},
		Notify:                NotifyConfig{Enabled: false, OnNotification: BoolPtr(true)},
		TriggerFrameSec:       20,
		Privacy:               PrivacyConfig{AutoDetectGithubPrivate: BoolPtr(false), GithubPrivateMode: "hidden", Mode: "hidden"},
		ShowElapsed:           BoolPtr(true),
		ShowPartySize:         BoolPtr(true),
		ActivityType:          0,
		StatusAssets: map[string]string{
			"working":      "/assets/gifs/agy-working.gif",
			"thinking":     "/assets/gifs/agy-thinking.gif",
			"compacting":   "/assets/gifs/agy-compacting.gif",
			"shipped":      "/assets/gifs/agy-shipped.gif",
			"idle":         "/assets/gifs/agy-idle.gif",
			"stale":        "/assets/gifs/agy-stale.gif",
			"notification": "/assets/gifs/agy-notification.gif",
			"dual":         "/assets/gifs/agy-dual.gif",
		},
		ClaudeStatusAssets: map[string]string{
			"working":      "/assets/gifs/claude-working.gif",
			"thinking":     "/assets/gifs/claude-thinking.gif",
			"compacting":   "/assets/gifs/claude-compacting.gif",
			"shipped":      "/assets/gifs/claude-shipped.gif",
			"idle":         "/assets/gifs/claude-idle.gif",
			"stale":        "/assets/gifs/claude-stale.gif",
			"notification": "/assets/gifs/claude-notification.gif",
		},
		OpenCodeStatusAssets: map[string]string{
			"working":      "/assets/gifs/opencode-working.gif",
			"thinking":     "/assets/gifs/opencode-thinking.gif",
			"compacting":   "/assets/gifs/opencode-compacting.gif",
			"shipped":      "/assets/gifs/opencode-shipped.gif",
			"idle":         "/assets/gifs/opencode-idle.gif",
			"stale":        "/assets/gifs/opencode-stale.gif",
			"notification": "/assets/gifs/opencode-notification.gif",
		},
		CodexStatusAssets: map[string]string{
			"working":      "/assets/gifs/codex-working.gif",
			"thinking":     "/assets/gifs/codex-thinking.gif",
			"compacting":   "/assets/gifs/codex-compacting.gif",
			"shipped":      "/assets/gifs/codex-shipped.gif",
			"idle":         "/assets/gifs/codex-idle.gif",
			"stale":        "/assets/gifs/codex-stale.gif",
			"notification": "/assets/gifs/codex-notification.gif",
		},
		CopilotStatusAssets: map[string]string{
			"working":      "/assets/gifs/copilot-working.gif",
			"thinking":     "/assets/gifs/copilot-thinking.gif",
			"compacting":   "/assets/gifs/copilot-compacting.gif",
			"shipped":      "/assets/gifs/copilot-shipped.gif",
			"idle":         "/assets/gifs/copilot-idle.gif",
			"stale":        "/assets/gifs/copilot-stale.gif",
			"notification": "/assets/gifs/copilot-notification.gif",
		},
		JcodeStatusAssets: map[string]string{
			"working":      "/assets/gifs/jcode-working.gif",
			"thinking":     "/assets/gifs/jcode-thinking.gif",
			"compacting":   "/assets/gifs/jcode-compacting.gif",
			"shipped":      "/assets/gifs/jcode-shipped.gif",
			"idle":         "/assets/gifs/jcode-idle.gif",
			"stale":        "/assets/gifs/jcode-stale.gif",
			"notification": "/assets/gifs/jcode-notification.gif",
		},
		Presence: PresenceConfig{
			LargeImageKey:  "/assets/gifs/agy-idle.gif",
			LargeImageText: "{modelPretty} · {allHours} coding · {streakLabel}",
			SmallImageKey:  "{statusIcon}",
			SmallImageText: "{statusVerbose}",
			GithubButton:   BoolPtr(true),
			Buttons:        []Button{},
			ByStatus: map[string]StatusTemplate{
				"working": {
					Details:        "Working in {project}",
					State:          "{currentToolPretty} · {currentFilePretty} · {toolElapsed} · {tokensLabel}",
					LargeImageText: "Working in {project} · {modelPretty}",
					Rotation: []Frame{
						{Details: "{sessionMilestoneLabel} · {project}", State: "{tokensLabel} · {messagesLabel}", Requires: Requires{"sessionMilestoneHit"}},
					},
				},
				"thinking": {
					Details:        "Thinking in {project}",
					State:          "{modelPretty} · {messagesLabel} · {tokensLabel}",
					LargeImageText: "Reasoning with {modelPretty}",
				},
				"compacting": {
					Details:        "Compacting context in {project}",
					State:          "{modelPretty} · {messagesLabel}",
					LargeImageText: "Compacting · {compactTriggerLabel}",
				},
				"shipped": {
					Details:        "{justShippedLabel} · {project}",
					State:          "{lastCommit}",
					LargeImageText: "{justShippedLabel}",
				},
				"notification": {
					Details:        "Waiting on you · {project}",
					State:          "{modelPretty} · {messagesLabel}",
					LargeImageText: "Input needed",
				},
				"idle": {
					Details:        "Idle in {project}",
					State:          "{modelPretty} · {todayHours} today",
					LargeImageText: "Idle · {modelPretty}",
					Rotation: []Frame{
						{Details: "This week · {weekHours}", State: "{weekPromptsLabel} · {weekTokensFmt} tokens", Requires: Requires{"weekActiveMs"}},
						{Details: "{streakLabel}", State: "{daysSinceFirstLabel} · {allSessionsLabel}", Requires: Requires{"streakIsMilestone"}},
						{Details: "Hotspot · {topEditedFile}", State: "{topEditedCountLabel} · {topEditedAgeLabel}", Requires: Requires{"topEditedCount"}},
						{Details: "Model split", State: "{modelSplitLabel}", Requires: Requires{"modelSplitLabel"}},
						{Details: "{allHours} coding all-time", State: "{allSessionsLabel} · {allMessagesFmt} prompts", Requires: Requires{"allSessions"}},
						{Details: "Lifetime · {allTokensFmt} tokens", State: "{allToolsFmt} tool calls · {allFilesFmt} files", Requires: Requires{"allTools"}},
						{Details: "{allFreshTokensFmt} fresh tokens", State: "{allCachePctLabel}", Requires: Requires{"allCachePctLabel"}},
						{Details: "Code churn · {linesAddedFmt} added", State: "{linesNetFmt} net · {topLanguage}", Requires: Requires{"topLanguage"}},
						{Details: "Cost · {todayCostFmt} today", State: "{allCostFmt} all-time", Requires: Requires{"allCost"}},
						{Details: "Daily goal", State: "{goalLabel}", Requires: Requires{"goalLabel"}},
						{Details: "Monthly budget", State: "{budgetLabel}", Requires: Requires{"budgetLabel"}},
					},
				},
				"dual": {
					Details:        "Dual wielding · {dualTargets}",
					State:          "{dualModels} · {tokensLabel}",
					LargeImageText: "{sourcesActiveLabel} · {dualProjects}",
				},
			},
		},
		StatusIcons: map[string]string{
			"working":      "working",
			"thinking":     "thinking",
			"compacting":   "thinking",
			"shipped":      "working",
			"dual":         "working",
			"idle":         "idle",
			"notification": "",
			"stale":        "",
		},
	}
}

// deepMerge merges plain maps recursively while replacing slices and primitives.
func deepMerge(base, over map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(over))
	for k, v := range base {
		out[k] = cloneAny(v)
	}
	for k, v := range over {
		if v == nil {
			continue
		}
		bv, bok := out[k].(map[string]any)
		ov, ook := v.(map[string]any)
		if bok && ook {
			out[k] = deepMerge(bv, ov)
		} else {
			out[k] = cloneAny(v)
		}
	}
	return out
}

func cloneAny(v any) any {
	switch t := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(t))
		for k, val := range t {
			m[k] = cloneAny(val)
		}
		return m
	case []any:
		s := make([]any, len(t))
		for i, val := range t {
			s[i] = cloneAny(val)
		}
		return s
	default:
		return v
	}
}

func toMap(c Config) map[string]any {
	b, _ := json.Marshal(c)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

func fromMap(m map[string]any) (Config, error) {
	b, err := json.Marshal(m)
	if err != nil {
		return Default(), err
	}
	var cfg Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		return Default(), err
	}
	return cfg, nil
}

// LoadFrom reads config overrides at path and deep-merges them onto Default().
// Never panics; on unreadable/malformed JSON returns Default() and calls onErr.
func LoadFrom(path string, onErr func(string)) Config {
	def := Default()
	rawBytes, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) && onErr != nil {
			onErr(fmt.Sprintf("config read failed at %s: %v — falling back to defaults", path, err))
		}
		return def
	}
	var over map[string]any
	if err := json.Unmarshal(rawBytes, &over); err != nil {
		if onErr != nil {
			onErr(fmt.Sprintf("config parse failed at %s: %v — falling back to defaults", path, err))
		}
		return def
	}
	merged := deepMerge(toMap(def), over)
	cfg, err := fromMap(merged)
	if err != nil {
		if onErr != nil {
			onErr(fmt.Sprintf("config decode failed at %s: %v — falling back to defaults", path, err))
		}
		return def
	}
	// Pre-rename (agy-rpc) shared defaults are silently upgraded on load.
	switch cfg.ClientID {
	case LegacyClientID:
		cfg.ClientID = DefaultClientID
	}
	switch strings.TrimRight(cfg.GifBaseURL, "/") {
	case "https://cdn.jsdelivr.net/gh/chauveaul/agy-rpc@main/internal/server/assets/gifs",
		"https://raw.githubusercontent.com/chauveaul/agy-rpc/main/internal/server/assets/gifs":
		cfg.GifBaseURL = DefaultGifBaseURL
	}
	return cfg
}

func Load() Config {
	return LoadFrom(paths.ConfigPath(), nil)
}

var snowflakeRe = regexp.MustCompile(`^\d{17,21}$`)

func ClassifyClientID(id string) string {
	if id == "" || id == "1234567890123456789" {
		return "unset"
	}
	if !snowflakeRe.MatchString(id) {
		return "malformed"
	}
	return "ok"
}

func Validate(cfg Config) error {
	if ClassifyClientID(cfg.ClientID) != "ok" {
		return errors.New("Discord application ID must be a 17–21 digit number from the Discord developer portal")
	}
	if len(cfg.Presence.Buttons) > 2 {
		return errors.New("Discord shows at most 2 buttons")
	}
	for _, b := range cfg.Presence.Buttons {
		if strings.TrimSpace(b.Label) == "" || (!strings.HasPrefix(strings.ToLower(b.URL), "http://") && !strings.HasPrefix(strings.ToLower(b.URL), "https://")) {
			return errors.New("Each button needs a label and an http(s) link")
		}
	}
	if cfg.RotationIntervalMs < 0 || cfg.IdleThresholdSec < 0 || cfg.StaleSessionMin < 0 || cfg.ShippedFrameSec < 0 {
		return errors.New("Timing values must be 0 or greater")
	}
	if cfg.Goals.DailyHours < 0 || cfg.Goals.DailyPrompts < 0 || cfg.Goals.WeeklyHours < 0 {
		return errors.New("Goals must be 0 (off) or greater")
	}
	if cfg.Budget.Monthly < 0 {
		return errors.New("Monthly budget must be 0 (off) or greater")
	}
	if cfg.Budget.WarnAtPct < 0 || cfg.Budget.WarnAtPct > 100 {
		return errors.New("Budget warning must be between 0 and 100%")
	}
	if cfg.Budget.CopilotPremiumRequests < 0 {
		return errors.New("Copilot premium requests must be 0 (off) or greater")
	}
	if u := strings.ToLower(strings.TrimSpace(cfg.Webhook.URL)); u != "" && !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return errors.New("Webhook URL must start with http:// or https://")
	}
	if cfg.TriggerFrameSec < 0 {
		return errors.New("Trigger duration must be 0 or greater")
	}
	if cfg.Notch.Edge != "" && !ValidNotchEdge(cfg.Notch.Edge) {
		return errors.New("VibeNotch edge must be top, bottom, left or right")
	}
	if cfg.Notch.Theme != "" && !ValidNotchTheme(cfg.Notch.Theme) {
		return errors.New("VibeNotch theme must be auto or mono")
	}
	if cfg.Notch.Display != "" && !ValidNotchDisplay(cfg.Notch.Display) {
		return errors.New("VibeNotch display must be builtin, main or focused")
	}
	if o := cfg.Notch.Offset; o != nil && (math.IsNaN(*o) || *o < 0 || *o > 1) {
		return errors.New("VibeNotch position must be between 0 and 1")
	}
	if t := cfg.Decisions.TimeoutSec; t != 0 && (t < MinDecisionTimeoutSec || t > MaxDecisionTimeoutSec) {
		return fmt.Errorf("Notch decision timeout must be between %d and %d seconds", MinDecisionTimeoutSec, MaxDecisionTimeoutSec)
	}
	if cfg.ReadmeSync.Enabled && strings.TrimSpace(cfg.ReadmeSync.Remote) == "" {
		return errors.New("README sync needs a remote repository (e.g. owner/repo or git URL)")
	}
	if b := strings.TrimSpace(cfg.ReadmeSync.Branch); b != "" && (strings.HasPrefix(b, "-") || strings.ContainsAny(b, " \t\n\r")) {
		return errors.New("README sync branch name is invalid")
	}
	if cfg.ReadmeSync.Scale != 0 && (math.IsNaN(cfg.ReadmeSync.Scale) || cfg.ReadmeSync.Scale < 1 || cfg.ReadmeSync.Scale > 4) {
		return errors.New("README sync scale must be between 1 and 4")
	}
	if cfg.ReadmeSync.IntervalMin < 0 {
		return errors.New("README sync interval must be 0 or greater")
	}
	for i, t := range cfg.Triggers {
		if strings.TrimSpace(t.Match) == "" {
			return fmt.Errorf("Trigger %d needs a command pattern", i+1)
		}
		if _, err := regexp.Compile("(?i)" + t.Match); err != nil {
			return fmt.Errorf("Trigger %d pattern %q isn't a valid regex: %v", i+1, t.Match, err)
		}
	}
	return nil
}

// SaveDiff writes only the keys that changed between base and edited onto the
// raw config file on disk, so defaults are never frozen into config.json.
func SaveDiff(path string, base, edited Config) (Config, error) {
	if err := Validate(edited); err != nil {
		return Config{}, err
	}
	raw := map[string]any{}
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &raw); err != nil {
			return Config{}, fmt.Errorf("%s isn't valid JSON (%w)", path, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return Config{}, err
	}
	next := ApplyEdits(raw, toMap(base), toMap(edited))
	out, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return Config{}, err
	}
	out = append(out, '\n')
	if err := paths.WriteFileAtomic(path, out, 0o600); err != nil {
		return Config{}, err
	}
	return LoadFrom(path, nil), nil
}

// ApplyEdits patches target with only the differences between base and edited.
func ApplyEdits(raw, base, edited map[string]any) map[string]any {
	out := cloneAny(raw).(map[string]any)
	patchMap(out, base, edited)
	return out
}

func patchMap(target, base, edited map[string]any) {
	keys := map[string]struct{}{}
	for k := range base {
		keys[k] = struct{}{}
	}
	for k := range edited {
		keys[k] = struct{}{}
	}
	for k := range keys {
		a, aOk := base[k]
		b, bOk := edited[k]
		if deepEqual(a, b) && aOk == bOk {
			continue
		}
		if !bOk || b == nil {
			delete(target, k)
			continue
		}
		am, aMap := a.(map[string]any)
		bm, bMap := b.(map[string]any)
		if aMap && bMap {
			_, had := target[k]
			tm, ok := target[k].(map[string]any)
			if !ok {
				tm = map[string]any{}
				target[k] = tm
			}
			patchMap(tm, am, bm)
			if !had && len(tm) == 0 {
				delete(target, k)
			}
			continue
		}
		target[k] = cloneAny(b)
	}
}

func deepEqual(a, b any) bool {
	ab, _ := json.Marshal(a)
	bb, _ := json.Marshal(b)
	return string(ab) == string(bb)
}
