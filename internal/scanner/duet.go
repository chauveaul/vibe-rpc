package scanner

import (
	"encoding/json"
	"math"
	"os"
	"sort"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/paths"
)

const (
	duetModelKey            = "claude-duet"
	defaultDuetTokensPerUSD = 2_000_000.0
	minDuetTokensPerUSD     = 250_000.0
	maxDuetTokensPerUSD     = 5_000_000.0
)

// DuetDayUsage records Claude Duet cloud spend (USD) observed on a single local day.
type DuetDayUsage struct {
	CostUSD float64 `json:"costUsd"`
}

// DuetUsageLedger is the privacy-safe spend ledger written by VibeNotch when
// connected to claude.ai, containing only daily USD totals (never prompts or
// conversation content).
type DuetUsageLedger struct {
	Version            int                      `json:"version"`
	IncludeInTokens    bool                     `json:"includeInTokens"`
	UpdatedAt          int64                    `json:"updatedAt"` // unix ms
	LastWeeklyUsed     float64                  `json:"lastWeeklyUsed,omitempty"`
	LastWeeklyResetsAt int64                    `json:"lastWeeklyResetsAt,omitempty"`
	LastDailyUsed      float64                  `json:"lastDailyUsed,omitempty"`
	LastDailyResetsAt  int64                    `json:"lastDailyResetsAt,omitempty"`
	ByDay              map[string]*DuetDayUsage `json:"byDay"`
}

// ReadDuetUsage loads ~/.vibe-rpc/duet-usage.json, returning nil when absent or invalid.
func ReadDuetUsage() *DuetUsageLedger {
	b, err := os.ReadFile(paths.DuetUsagePath())
	if err != nil {
		return nil
	}
	var l DuetUsageLedger
	if err := json.Unmarshal(b, &l); err != nil {
		return nil
	}
	return &l
}

// DuetNeedsRescan reports whether duet-usage.json has been modified more
// recently than aggregate.json so live readers can refresh immediately.
func DuetNeedsRescan(aggGeneratedAt int64) bool {
	fi, err := os.Stat(paths.DuetUsagePath())
	if err != nil {
		return false
	}
	return fi.ModTime().UnixMilli() > aggGeneratedAt
}

// duetTokensPerDollar derives the user's empirical Claude tokens-per-dollar
// ratio from their local Claude transcript history (capturing real prompt-cache
// ratios), falling back to a typical cached Opus 5.5 agentic rate when no local
// Claude spend exists yet.
func duetTokensPerDollar(agg *Aggregate) float64 {
	if agg != nil {
		if cs := agg.BySource["claude"]; cs != nil && cs.Cost >= 1.0 && cs.Tokens > 0 {
			ratio := float64(cs.Tokens) / cs.Cost
			if ratio < minDuetTokensPerUSD {
				return minDuetTokensPerUSD
			}
			if ratio > maxDuetTokensPerUSD {
				return maxDuetTokensPerUSD
			}
			return ratio
		}
	}
	return defaultDuetTokensPerUSD
}

// mergeDuetUsage folds Claude Duet cloud spend and estimated tokens from
// duet-usage.json into agg (when enabled) before ModelSplit and weekday folds.
func mergeDuetUsage(agg *Aggregate) {
	if agg == nil {
		return
	}
	ledger := ReadDuetUsage()
	if ledger == nil || !ledger.IncludeInTokens || len(ledger.ByDay) == 0 {
		return
	}

	tokPerUSD := duetTokensPerDollar(agg)

	days := make([]string, 0, len(ledger.ByDay))
	for day := range ledger.ByDay {
		days = append(days, day)
	}
	sort.Strings(days)

	for _, day := range days {
		entry := ledger.ByDay[day]
		if entry == nil || entry.CostUSD <= 0 {
			continue
		}
		t, err := time.ParseInLocation("2006-01-02", day, time.Local)
		if err != nil {
			continue
		}
		cost := math.Round(entry.CostUSD*10000) / 10000
		totalTok := int64(math.Round(cost * tokPerUSD))
		if totalTok <= 0 {
			continue
		}
		// Match typical cached agentic Claude token mix (5% input, 2% output, 93% cache read)
		// while preserving Input + Output + CacheRead == totalTok exactly.
		inTok := int64(math.Round(float64(totalTok) * 0.05))
		outTok := int64(math.Round(float64(totalTok) * 0.02))
		cacheReadTok := totalTok - inTok - outTok

		agg.InputTokens += inTok
		agg.OutputTokens += outTok
		agg.CacheReadTokens += cacheReadTok
		agg.EstimatedCost += cost

		// Day bucket
		dayB := ensureDay(agg.ByDay, day)
		dayB.InputTokens += inTok
		dayB.OutputTokens += outTok
		dayB.CacheReadTokens += cacheReadTok
		dayB.Cost += cost
		if dayB.ByModel == nil {
			dayB.ByModel = map[string]*ModelBucket{}
		}
		dm := dayB.ByModel[duetModelKey]
		if dm == nil {
			dm = &ModelBucket{}
			dayB.ByModel[duetModelKey] = dm
		}
		dm.Tokens += totalTok
		dm.Cost += cost

		// Week bucket
		wkKey := WeekKey(t.UnixMilli())
		wkB := ensureDay(agg.ByWeek, wkKey)
		wkB.InputTokens += inTok
		wkB.OutputTokens += outTok
		wkB.CacheReadTokens += cacheReadTok
		wkB.Cost += cost
		if wkB.ByModel == nil {
			wkB.ByModel = map[string]*ModelBucket{}
		}
		wm := wkB.ByModel[duetModelKey]
		if wm == nil {
			wm = &ModelBucket{}
			wkB.ByModel[duetModelKey] = wm
		}
		wm.Tokens += totalTok
		wm.Cost += cost

		// Model aggregates
		if agg.ByModel == nil {
			agg.ByModel = map[string]*ModelBucket{}
		}
		am := agg.ByModel[duetModelKey]
		if am == nil {
			am = &ModelBucket{}
			agg.ByModel[duetModelKey] = am
		}
		am.Tokens += totalTok
		am.Cost += cost
		if agg.CostByModel == nil {
			agg.CostByModel = map[string]float64{}
		}
		agg.CostByModel[duetModelKey] += cost

		// Source aggregates (attributed to "claude")
		if agg.BySource == nil {
			agg.BySource = map[string]*SourceStats{}
		}
		cs := agg.BySource["claude"]
		if cs == nil {
			cs = &SourceStats{}
			agg.BySource["claude"] = cs
		}
		cs.Tokens += totalTok
		cs.Cost += cost

		if agg.SourceDays == nil {
			agg.SourceDays = map[string]map[string]*SourceDay{}
		}
		cDays := agg.SourceDays["claude"]
		if cDays == nil {
			cDays = map[string]*SourceDay{}
			agg.SourceDays["claude"] = cDays
		}
		sd := cDays[day]
		if sd == nil {
			sd = &SourceDay{}
			cDays[day] = sd
		}
		sd.Tokens += totalTok
		sd.Cost += cost
	}
}
