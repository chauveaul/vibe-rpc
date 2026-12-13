package limits

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/detect"
)

// GitHub Copilot bills premium requests against a monthly allowance that
// resets on the 1st at 00:00 UTC. Copilot CLI does receive the account's
// quota (remaining %, allowance, reset date) from GitHub, but only passes it
// to SDK clients live: nothing on disk keeps it. What it does keep is every
// model call in session-state/<id>/events.jsonl as a session.usage_record,
// whose usage.cost is the premium requests that call used; user-initiated
// calls are the ones billed (their costs add up to the totalPremiumRequests
// that session.shutdown reports). Older CLIs only wrote session.shutdown.
//
// So this counts the premium requests Copilot CLI on this machine used this
// month. The allowance comes from config (budget.copilotPremiumRequests),
// since it depends on the plan. Copilot in editors, on github.com or on
// other machines draws on the same allowance but isn't seen here.

// Copilot is this month's Copilot CLI premium-request usage.
type Copilot struct {
	Used       float64 `json:"used"`      // premium requests this month
	Allowance  int     `json:"allowance"` // monthly allowance from config; 0 = unknown
	MonthStart int64   `json:"monthStart"`
	ResetsAt   int64   `json:"resetsAt"`  // unix seconds: the 1st of next month, 00:00 UTC
	UpdatedAt  int64   `json:"updatedAt"` // unix ms of the newest counted request
}

// UsedPct is Used as a share of the allowance, 0–100+, or -1 when the
// allowance is unknown.
func (c *Copilot) UsedPct() float64 {
	if c == nil || c.Allowance <= 0 {
		return -1
	}
	return c.Used / float64(c.Allowance) * 100
}

// copilotMonth returns the UTC month now falls in.
func copilotMonth(now time.Time) (start, next time.Time) {
	u := now.UTC()
	start = time.Date(u.Year(), u.Month(), 1, 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 1, 0)
}

type copilotEventLine struct {
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	Data      struct {
		Usage *struct {
			Cost      float64 `json:"cost"`
			Initiator string  `json:"initiator"`
		} `json:"usage"`
		TotalPremiumRequests *float64 `json:"totalPremiumRequests"`
	} `json:"data"`
}

// copilotSessionPremium sums one session's premium requests made in
// [from, to) (unix ms), and returns the newest one's time.
func copilotSessionPremium(path string, from, to int64) (used float64, newest int64) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	var records, shutdowns float64
	var hasRecords bool
	var newestRecord, newestShutdown int64
	r := bufio.NewReaderSize(f, 256*1024)
	for {
		line, rerr := r.ReadBytes('\n')
		isRecord := bytes.Contains(line, []byte(`"session.usage_record"`))
		if isRecord || bytes.Contains(line, []byte(`"session.shutdown"`)) {
			var ev copilotEventLine
			if json.Unmarshal(line, &ev) == nil {
				ts := parseRFC3339Ms(ev.Timestamp)
				inMonth := ts >= from && ts < to
				switch {
				case ev.Type == "session.usage_record" && ev.Data.Usage != nil:
					hasRecords = true
					if inMonth && ev.Data.Usage.Initiator == "user" && ev.Data.Usage.Cost > 0 {
						records += ev.Data.Usage.Cost
						newestRecord = max(newestRecord, ts)
					}
				case ev.Type == "session.shutdown" && ev.Data.TotalPremiumRequests != nil:
					if inMonth && *ev.Data.TotalPremiumRequests > 0 {
						shutdowns += *ev.Data.TotalPremiumRequests
						newestShutdown = max(newestShutdown, ts)
					}
				}
			}
		}
		if rerr != nil {
			break
		}
	}
	if hasRecords {
		return records, newestRecord
	}
	return shutdowns, newestShutdown
}

// copilotCache keeps each session's count by file mtime+size and month, so
// the 1s feed polls only re-read a log Copilot has appended to.
var copilotCache struct {
	mu    sync.Mutex
	files map[string]copilotCacheEntry
}

type copilotCacheEntry struct {
	modNano, size, from int64
	used                float64
	newest              int64
}

// LoadCopilot counts this month's premium requests in the Copilot CLI
// session logs under copilotHome. allowance is the monthly allowance (0 when
// unknown). Returns nil when there is nothing to show: no requests this month
// and no allowance.
func LoadCopilot(copilotHome string, allowance int, now time.Time) *Copilot {
	start, next := copilotMonth(now)
	from, to := start.UnixMilli(), next.UnixMilli()
	paths, _ := filepath.Glob(filepath.Join(copilotHome, "session-state", "*", "events.jsonl"))
	c := &Copilot{Allowance: max(0, allowance), MonthStart: start.Unix(), ResetsAt: next.Unix()}
	seen := map[string]bool{}
	for _, p := range paths {
		fi, err := os.Stat(p)
		// A log last written before this month holds nothing for it.
		if err != nil || fi.ModTime().Before(start) {
			continue
		}
		seen[p] = true
		mod, size := fi.ModTime().UnixNano(), fi.Size()
		copilotCache.mu.Lock()
		e, ok := copilotCache.files[p]
		copilotCache.mu.Unlock()
		if !ok || e.modNano != mod || e.size != size || e.from != from {
			used, newest := copilotSessionPremium(p, from, to)
			e = copilotCacheEntry{modNano: mod, size: size, from: from, used: used, newest: newest}
			copilotCache.mu.Lock()
			if copilotCache.files == nil {
				copilotCache.files = map[string]copilotCacheEntry{}
			}
			copilotCache.files[p] = e
			copilotCache.mu.Unlock()
		}
		c.Used += e.used
		c.UpdatedAt = max(c.UpdatedAt, e.newest)
	}
	// Forget sessions that left this month's set (deleted, or a new month).
	copilotCache.mu.Lock()
	for p := range copilotCache.files {
		if !seen[p] {
			delete(copilotCache.files, p)
		}
	}
	copilotCache.mu.Unlock()
	if c.Used == 0 && c.Allowance == 0 {
		return nil
	}
	return c
}

// LoadCopilotFor returns this month's Copilot CLI premium-request usage when
// Copilot is tracked.
func LoadCopilotFor(cfg config.Config) *Copilot {
	if !cfg.Sources.WantCopilot() {
		return nil
	}
	return LoadCopilot(detect.CopilotHome(), cfg.Budget.CopilotPremiumRequests, time.Now())
}
