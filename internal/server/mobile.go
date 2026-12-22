package server

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/daemon"
	"github.com/chauveaul/vibe-rpc/internal/format"
	"github.com/chauveaul/vibe-rpc/internal/install"
	"github.com/chauveaul/vibe-rpc/internal/limits"
	"github.com/chauveaul/vibe-rpc/internal/paths"
	"github.com/chauveaul/vibe-rpc/internal/pause"
	"github.com/chauveaul/vibe-rpc/internal/presence"
	"github.com/chauveaul/vibe-rpc/internal/pricing"
	"github.com/chauveaul/vibe-rpc/internal/privacy"
	"github.com/chauveaul/vibe-rpc/internal/scanner"
	"github.com/chauveaul/vibe-rpc/internal/stats"
)

// MobileDashboard is the structured JSON payload served to the Android
// companion app and its home-screen widgets over direct LAN / Tailscale / USB.
type MobileDashboard struct {
	Version      string              `json:"version"`
	Host         string              `json:"host"`
	GeneratedAt  int64               `json:"generatedAt"` // unix ms
	Range        string              `json:"range"`
	RangeTitle   string              `json:"rangeTitle"`
	Live         mobileLiveView      `json:"live"`
	Today        notchToday          `json:"today"`
	Running      []notchSession      `json:"running"`
	Attention    []notchAttention    `json:"attention"`
	Insights     []string            `json:"insights"`
	Hero         mobileHeroView      `json:"hero"`
	Heatmap      mobileHeatmapView   `json:"heatmap"`
	Stats        mobileStatsView     `json:"stats"`
	Quotas       dashboardQuotasView `json:"quotas"`
	Compare      mobileCompareView   `json:"compare"`
	Models       []mobileModelRow    `json:"models"`
	Languages    []mobileLangRow     `json:"languages"`
	TopProjects  []mobileRankRow     `json:"topProjects"`
	TopTools     []mobileRankRow     `json:"topTools"`
	TopShell     []mobileRankRow     `json:"topShell"`
	TopSubagents []mobileRankRow     `json:"topSubagents"`
	Achievements mobileAchievements  `json:"achievements"`
}

type mobileLiveView struct {
	DaemonUp     bool   `json:"daemonUp"`
	Paused       bool   `json:"paused"`
	PausedUntil  int64  `json:"pausedUntil,omitempty"`
	Active       bool   `json:"active"`
	Status       string `json:"status"`
	StatusLabel  string `json:"statusLabel"`
	AppName      string `json:"appName"`
	Details      string `json:"details"`
	State        string `json:"state"`
	Source       string `json:"source"`
	SourcePretty string `json:"sourcePretty"`
	Model        string `json:"model"`
	Project      string `json:"project"`
	Elapsed      string `json:"elapsed"`
	SessionStart int64  `json:"sessionStart,omitempty"`
	GifFile      string `json:"gifFile,omitempty"`
}

type mobileDayPoint struct {
	Date     string  `json:"date"`
	Label    string  `json:"label"`
	ActiveMs int64   `json:"activeMs"`
	Hours    string  `json:"hours"`
	Prompts  int     `json:"prompts"`
	Tokens   int64   `json:"tokens"`
	Pct      float64 `json:"pct"` // 0–1 relative to peak day in range
}

type mobileHeroView struct {
	Hours        string           `json:"hours"`
	ActiveMs     int64            `json:"activeMs"`
	Sessions     int              `json:"sessions"`
	Prompts      int              `json:"prompts"`
	ToolCalls    int              `json:"toolCalls"`
	Tokens       string           `json:"tokens"`
	Caption      string           `json:"caption"`
	LinesAdded   string           `json:"linesAdded"`
	LinesRemoved string           `json:"linesRemoved"`
	LinesNet     string           `json:"linesNet"`
	Ships        int              `json:"ships"`
	DailySeries  []mobileDayPoint `json:"dailySeries"`
}

type mobileHeatmapMonth struct {
	Col  int    `json:"col"` // 0-based week column
	Name string `json:"name"`
}

type mobileHeatmapView struct {
	ActiveDays int                  `json:"activeDays"`
	TotalHours string               `json:"totalHours"`
	Months     []mobileHeatmapMonth `json:"months"`
	Weeks      [][]int              `json:"weeks"` // each week = 7 days (-1=future, 0..4=intensity)
}

type mobileStatsView struct {
	Tokens         string `json:"tokens"`
	CachePct       string `json:"cachePct"`
	FreshTokens    string `json:"freshTokens"`
	Cost           string `json:"cost"`
	TodayCost      string `json:"todayCost"`
	AllCost        string `json:"allCost"`
	AllTokens      string `json:"allTokens"`
	Streak         int    `json:"streak"`
	LongestStreak  int    `json:"longestStreak"`
	DaysSinceFirst int    `json:"daysSinceFirst"`
	DualHours      string `json:"dualHours"`
	DualPct        string `json:"dualPct"`
}

type mobileCompareView struct {
	Title   string   `json:"title"`
	HasData bool     `json:"hasData"`
	Agents  []string `json:"agents"`
}

type mobileModelRow struct {
	Name string `json:"name"`
	Cost string `json:"cost"`
	Pct  int    `json:"pct"`
}

type mobileLangRow struct {
	Name  string `json:"name"`
	Edits int    `json:"edits"`
	Pct   int    `json:"pct"`
	Color string `json:"color"`
}

type mobileRankRow struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type mobileAchItem struct {
	Icon     string `json:"icon"`
	Title    string `json:"title"`
	Sub      string `json:"sub"`
	Unlocked bool   `json:"unlocked"`
}

type mobileAchievements struct {
	Unlocked int             `json:"unlocked"`
	Total    int             `json:"total"`
	Items    []mobileAchItem `json:"items"`
}

// BuildMobileDashboard assembles the full dashboard snapshot as structured JSON,
// applying the same privacy rules as the web dashboard and VibeNotch.
func BuildMobileDashboard(rng string) MobileDashboard {
	switch rng {
	case "7d", "30d", "90d", "1y", "all":
	default:
		rng = "30d"
	}
	rangeTitles := map[string]string{
		"7d": "Last 7 days", "30d": "Last 30 days", "90d": "Last 90 days", "1y": "Last year", "all": "All time",
	}

	cfg, agg, st := loadLive()
	now := time.Now()
	sum := stats.SummarizeRange(agg, rng)
	discordSt := privacy.Apply(st, cfg)
	vars := format.BuildVars(discordSt, cfg, agg)
	act, _ := daemon.BuildActivity(discordSt, cfg, agg, &presence.RotationCursor{})

	host, _ := os.Hostname()
	live := mobileLiveView{
		DaemonUp:     daemon.AlivePID() > 0,
		Status:       st.Status,
		StatusLabel:  format.StatusVerbose(st.Status, format.HumanTool(st.CurrentTool), 0),
		AppName:      cfg.AppName,
		Details:      "Away — no active session",
		State:        "Open " + agentsOr(cfg) + " to start tracking",
		Source:       st.Source,
		SourcePretty: fmt.Sprint(vars["sourcePretty"]),
		Model:        fmt.Sprint(vars["modelPretty"]),
		Elapsed:      fmt.Sprint(vars["duration"]),
	}
	if live.Source == "" {
		live.Source = "antigravity"
	}
	if st.Cwd != "" {
		live.Project = filepath.Base(st.Cwd)
	}
	if st.SessionStart > 0 {
		live.SessionStart = st.SessionStart
	}
	if u := pause.Until(""); !u.IsZero() {
		live.Paused, live.PausedUntil = true, u.UnixMilli()
	}
	switch st.Status {
	case "working", "thinking", "compacting", "notification", "dual", "trigger", "shipped":
		live.Active = true
	}
	if act != nil {
		if act.Name != "" {
			live.AppName = act.Name
		}
		if act.Details != "" {
			live.Details = act.Details
		}
		if act.State != "" {
			live.State = act.State
		}
	}
	img := presence.ResolveLargeImageKeyForSource(cfg, st.Source, st.Status, st.Model)
	if strings.HasPrefix(img, "/assets/gifs/") {
		live.GifFile = filepath.Base(img)
	}

	running := []notchSession{}
	for _, r := range listRunning(cfg, st.SessionID) {
		running = append(running, notchSession{
			Source: r.SourceKey, Project: r.Project, Status: r.Status, StatusText: r.StatusText,
			Doing: r.Doing, Elapsed: r.Elapsed, OnDiscord: r.OnDiscord,
		})
	}

	// Daily activity bar series (max 30 recent buckets for crisp mobile rendering)
	seriesSrc := sum.DailySeries
	if len(seriesSrc) > 30 {
		seriesSrc = seriesSrc[len(seriesSrc)-30:]
	}
	var peakMs int64
	for _, pt := range seriesSrc {
		if pt.ActiveMs > peakMs {
			peakMs = pt.ActiveMs
		}
	}
	series := make([]mobileDayPoint, 0, len(seriesSrc))
	for _, pt := range seriesSrc {
		pct := 0.0
		if peakMs > 0 {
			pct = float64(pt.ActiveMs) / float64(peakMs)
		}
		lbl := pt.Day
		if t, err := time.Parse("2006-01-02", pt.Day); err == nil {
			lbl = t.Format("Jan 2")
		}
		series = append(series, mobileDayPoint{
			Date: pt.Day, Label: lbl, ActiveMs: pt.ActiveMs, Hours: format.FmtHours(pt.ActiveMs),
			Prompts: pt.Prompts, Tokens: pt.Tokens, Pct: pct,
		})
	}

	// Models
	models := make([]mobileModelRow, 0, 6)
	for i, m := range agg.ModelSplit {
		if i >= 6 {
			break
		}
		models = append(models, mobileModelRow{
			Name: format.HumanModel(m.Model),
			Cost: pricing.FmtCost(m.Cost),
			Pct:  int(math.Round(m.CostPct * 100)),
		})
	}

	// Languages
	type lkv struct {
		name  string
		edits int
	}
	var langList []lkv
	totalLangEdits := 0
	for k, v := range agg.Languages {
		if v != nil && v.Edits > 0 {
			langList = append(langList, lkv{k, v.Edits})
			totalLangEdits += v.Edits
		}
	}
	sort.Slice(langList, func(i, j int) bool { return langList[i].edits > langList[j].edits })
	if len(langList) > 6 {
		langList = langList[:6]
	}
	langs := make([]mobileLangRow, 0, len(langList))
	for i, l := range langList {
		pct := 0
		if totalLangEdits > 0 {
			pct = int(math.Round(float64(l.edits) / float64(totalLangEdits) * 100))
		}
		langs = append(langs, mobileLangRow{Name: l.name, Edits: l.edits, Pct: pct, Color: langPalette[i%len(langPalette)]})
	}

	// Projects leaderboard
	type pkv struct {
		name string
		ms   int64
	}
	var plist []pkv
	for n, ps := range agg.Projects {
		if ps != nil {
			plist = append(plist, pkv{n, ps.ActiveMs})
		}
	}
	sort.Slice(plist, func(i, j int) bool { return plist[i].ms > plist[j].ms })
	if len(plist) > 8 {
		plist = plist[:8]
	}
	topProjs := make([]mobileRankRow, 0, len(plist))
	for _, p := range plist {
		topProjs = append(topProjs, mobileRankRow{Name: p.name, Value: format.FmtHours(p.ms)})
	}

	toRank := func(rows []lbRow) []mobileRankRow {
		out := make([]mobileRankRow, 0, len(rows))
		for _, r := range rows {
			out = append(out, mobileRankRow{Name: r.Name, Value: r.Value})
		}
		return out
	}

	allTok := agg.InputTokens + agg.OutputTokens + agg.CacheReadTokens + agg.CacheWriteTokens
	agySrc := agg.BySource["antigravity"]
	ccSrc := agg.BySource["claude"]
	if agySrc == nil {
		agySrc = &scanner.SourceStats{}
	}
	if ccSrc == nil {
		ccSrc = &scanner.SourceStats{}
	}
	achItems := []mobileAchItem{
		{Icon: "🚀", Title: "Liftoff", Sub: "First session", Unlocked: agg.Sessions >= 1},
		{Icon: "🔥", Title: "7-Day Streak", Sub: "7 consecutive days", Unlocked: agg.LongestStreak >= 7},
		{Icon: "⚡", Title: "Token Millionaire", Sub: "1M+ tokens", Unlocked: allTok >= 1_000_000},
		{Icon: "🚢", Title: "Shipper", Sub: "10+ commits/pushes", Unlocked: agg.Ships >= 10},
		{Icon: "🤝", Title: "Dual Agent", Sub: "Agy + Claude Code", Unlocked: agySrc.Sessions > 0 && ccSrc.Sessions > 0},
		{Icon: "🏆", Title: "Centurion", Sub: "100+ hours coded", Unlocked: agg.ActiveMs >= 100*3_600_000},
	}
	unlocked := 0
	for _, a := range achItems {
		if a.Unlocked {
			unlocked++
		}
	}

	cachePct := "0%"
	if sum.Tokens > 0 {
		cachePct = fmt.Sprintf("%d%%", int(math.Round(float64(sum.CacheTokens)/float64(sum.Tokens)*100)))
	}
	todayB := agg.ByDay[scanner.DayKey(now.UnixMilli())]
	todayCost := "$0.00"
	if todayB != nil {
		todayCost = pricing.FmtCost(todayB.Cost)
	}

	cmp := buildCompare(agg, rng, trackedAgents(cfg))
	cmpAgents := make([]string, 0, len(cmp.Agents))
	for _, a := range cmp.Agents {
		cmpAgents = append(cmpAgents, a.Name)
	}
	quotas := buildDashboardQuotas(
		cfg, agg,
		limits.LoadFor(cfg), install.ClaudeStatusLineState(""),
		limits.LoadAntigravityFor(cfg), install.AgyStatusLineState(""),
		now,
	)

	insights := stats.GenerateInsights(agg)
	if insights == nil {
		insights = []string{}
	}

	rawHeat := buildYearHeatmap(agg, now)
	heatMonths := make([]mobileHeatmapMonth, 0, len(rawHeat.Months))
	for _, m := range rawHeat.Months {
		col := m.Col - 1
		if col < 0 {
			col = 0
		}
		heatMonths = append(heatMonths, mobileHeatmapMonth{Col: col, Name: m.Name})
	}
	heatWeeks := make([][]int, 0, rawHeat.Weeks)
	for w := 0; w < rawHeat.Weeks; w++ {
		col := make([]int, 7)
		for d := 0; d < 7; d++ {
			idx := w*7 + d
			if idx >= len(rawHeat.Cells) || rawHeat.Cells[idx].Future {
				col[d] = -1
				continue
			}
			switch rawHeat.Cells[idx].Level {
			case "l4":
				col[d] = 4
			case "l3":
				col[d] = 3
			case "l2":
				col[d] = 2
			case "l1":
				col[d] = 1
			default:
				col[d] = 0
			}
		}
		heatWeeks = append(heatWeeks, col)
	}

	return MobileDashboard{
		Version:     paths.Version,
		Host:        host,
		GeneratedAt: now.UnixMilli(),
		Range:       rng,
		RangeTitle:  rangeTitles[rng],
		Live:        live,
		Today:       notchTodayFrom(agg, cfg.Goals.DailyHours, vars),
		Running:     running,
		Attention:   listAttention(cfg, now),
		Insights:    insights,
		Hero: mobileHeroView{
			Hours:        format.FmtHours(sum.ActiveMs),
			ActiveMs:     sum.ActiveMs,
			Sessions:     sum.Sessions,
			Prompts:      sum.Prompts,
			ToolCalls:    sum.ToolCalls,
			Tokens:       format.FmtNum(sum.Tokens),
			Caption:      fmt.Sprintf("%s prompts · %s tool calls · %s tokens", format.FmtNum(int64(sum.Prompts)), format.FmtNum(int64(sum.ToolCalls)), format.FmtNum(sum.Tokens)),
			LinesAdded:   format.FmtNum(int64(sum.LinesAdded)),
			LinesRemoved: format.FmtNum(int64(sum.LinesRemoved)),
			LinesNet:     fmt.Sprintf("%+d", sum.LinesAdded-sum.LinesRemoved),
			Ships:        sum.Ships,
			DailySeries:  series,
		},
		Heatmap: mobileHeatmapView{
			ActiveDays: rawHeat.ActiveDays,
			TotalHours: rawHeat.TotalHours,
			Months:     heatMonths,
			Weeks:      heatWeeks,
		},
		Stats: mobileStatsView{
			Tokens:         format.FmtNum(sum.Tokens),
			CachePct:       cachePct,
			FreshTokens:    format.FmtNum(sum.FreshTokens),
			Cost:           pricing.FmtCost(sum.Cost),
			TodayCost:      todayCost,
			AllCost:        pricing.FmtCost(agg.EstimatedCost),
			AllTokens:      format.FmtNum(allTok),
			Streak:         agg.Streak,
			LongestStreak:  agg.LongestStreak,
			DaysSinceFirst: agg.DaysSinceFirst,
			DualHours:      cmp.DualHours,
			DualPct:        cmp.DualPct,
		},
		Quotas: quotas,
		Compare: mobileCompareView{
			Title:   cmp.Title,
			HasData: cmp.HasData,
			Agents:  cmpAgents,
		},
		Models:       models,
		Languages:    langs,
		TopProjects:  topProjs,
		TopTools:     toRank(topMapRows(agg.ToolBreakdown, 8, format.HumanTool)),
		TopShell:     toRank(topMapRows(agg.BashCommands, 8, nil)),
		TopSubagents: toRank(topMapRows(agg.Subagents, 8, nil)),
		Achievements: mobileAchievements{
			Unlocked: unlocked,
			Total:    len(achItems),
			Items:    achItems,
		},
	}
}

func bearerAuth(token string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if token == "" {
			http.Error(w, "mobile companion token not configured", http.StatusServiceUnavailable)
			return
		}
		got := ""
		if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
			got = strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
		}
		if len(got) != len(token) || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="vibe-rpc"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

// NewMobileHandler returns a strictly read-only, bearer-token authenticated
// handler for direct PC-to-Android communication over LAN / Tailscale / USB.
// The daemon serves it over TLS only (internal/mobiletls).
func NewMobileHandler(token string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/mobile/ping", bearerAuth(token, handleAPIMobilePing))
	mux.HandleFunc("GET /api/mobile/feed", bearerAuth(token, handleAPIMobileFeed))
	mux.HandleFunc("GET /api/mobile/dashboard", bearerAuth(token, handleAPIMobileDashboard))
	mux.HandleFunc("GET /api/mobile/stream", bearerAuth(token, handleAPIMobileStream))
	mux.HandleFunc("GET /assets/gifs/{file}", bearerAuth(token, func(w http.ResponseWriter, r *http.Request) {
		file := filepath.Base(r.PathValue("file"))
		if !strings.HasSuffix(file, ".gif") {
			http.NotFound(w, r)
			return
		}
		b, err := assetFS.ReadFile("assets/gifs/" + file)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/gif")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(b)
	}))
	return mux
}

func handleAPIMobilePing(w http.ResponseWriter, _ *http.Request) {
	host, _ := os.Hostname()
	writeJSON(w, map[string]any{
		"ok":         true,
		"host":       host,
		"version":    paths.Version,
		"serverTime": time.Now().UnixMilli(),
	})
}

func handleAPIMobileFeed(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, mobileNotchFeed())
}

func handleAPIMobileDashboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, BuildMobileDashboard(r.URL.Query().Get("range")))
}

// handleAPIMobileStream pushes NotchFeed snapshots over Server-Sent Events
// whenever state changes, giving the Android app instant VibeNotch-parity
// notifications with zero polling lag and zero cloud relays.
func handleAPIMobileStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	sendFeed := func(prev string) (string, bool) {
		b, err := json.Marshal(mobileNotchFeed())
		if err != nil {
			return prev, true
		}
		cur := string(b)
		if cur == prev {
			return prev, true
		}
		if _, err := fmt.Fprintf(w, "event: feed\ndata: %s\n\n", cur); err != nil {
			return prev, false
		}
		flusher.Flush()
		return cur, true
	}

	last, alive := sendFeed("")
	if !alive {
		return
	}

	poll := time.NewTicker(1500 * time.Millisecond)
	defer poll.Stop()
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-poll.C:
			last, alive = sendFeed(last)
			if !alive {
				return
			}
		case <-ping.C:
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

// DetectLANAddresses returns non-loopback IPv4 addresses on up interfaces,
// prioritizing private RFC1918 LAN and Tailscale (100.64.0.0/10) addresses.
func DetectLANAddresses() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var lan, tailscale, other []string
	seen := map[string]bool{}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipNet.IP.To4()
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			s := ip.String()
			if seen[s] {
				continue
			}
			seen[s] = true
			switch {
			case ip[0] == 192 && ip[1] == 168,
				ip[0] == 10,
				ip[0] == 172 && ip[1] >= 16 && ip[1] <= 31:
				lan = append(lan, s)
			case ip[0] == 100 && ip[1] >= 64 && ip[1] <= 127:
				tailscale = append(tailscale, s)
			default:
				other = append(other, s)
			}
		}
	}
	out := make([]string, 0, len(lan)+len(tailscale)+len(other))
	out = append(out, lan...)
	out = append(out, tailscale...)
	out = append(out, other...)
	return out
}

// MobilePairingURI builds the viberpc:// deep link scanned or pasted by the
// Android companion app. fingerprint is the SHA-256 of the daemon's certificate
// (mobiletls.Identity.Fingerprint), which the app pins.
//
// The token is under "auth", not the "token" of the first pairing links: an app
// from before TLS would ignore the fingerprint and send the new token over
// plain HTTP, so it must not be able to read this link.
func MobilePairingURI(host string, port int, token, fingerprint, name string) string {
	q := url.Values{}
	q.Set("v", "2")
	q.Set("host", host)
	q.Set("port", fmt.Sprintf("%d", port))
	q.Set("auth", token)
	q.Set("fp", fingerprint)
	if name != "" {
		q.Set("name", name)
	}
	return "viberpc://pair?" + q.Encode()
}

// mobileNotchFeed is the notch feed as the phone gets it: without the
// Allow/Deny offer. The phone can't answer a decision (that needs the
// local socket), so the exact command an agent wants to run has no reason
// to leave the computer.
func mobileNotchFeed() NotchFeed {
	f := BuildNotchFeed()
	stripDecisions(&f)
	return f
}

func stripDecisions(f *NotchFeed) {
	for i := range f.Attention {
		a := &f.Attention[i]
		a.Decidable, a.RequestID, a.Tool, a.Detail, a.DecideBy = false, "", "", "", 0
	}
}
