package scanner

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestMergeDuetUsageAddsTokensAndCost(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("VIBE_RPC_DATA_DIR", dir)

	ledger := DuetUsageLedger{
		Version:         1,
		IncludeInTokens: true,
		UpdatedAt:       1_797_477_564_000,
		ByDay: map[string]*DuetDayUsage{
			"2026-12-17": {CostUSD: 40.0},
		},
	}
	b, err := json.Marshal(ledger)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "duet-usage.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}

	// Existing Claude local history: $100 -> 250M tokens (2.5M tok/$ empirical ratio)
	agg := &Aggregate{
		ByDay:       map[string]*DayBucket{},
		ByWeek:      map[string]*DayBucket{},
		ByModel:     map[string]*ModelBucket{},
		CostByModel: map[string]float64{},
		BySource: map[string]*SourceStats{
			"claude": {Tokens: 250_000_000, Cost: 100.0},
		},
		SourceDays: map[string]map[string]*SourceDay{},
	}

	mergeDuetUsage(agg)

	// $40 * 2.5M tok/$ = 100,000,000 tokens
	gotTotalTok := agg.InputTokens + agg.OutputTokens + agg.CacheReadTokens
	if gotTotalTok != 100_000_000 {
		t.Fatalf("got total duet tokens %d, want 100000000", gotTotalTok)
	}
	if math.Abs(agg.EstimatedCost-40.0) > 1e-6 {
		t.Fatalf("got cost %.4f, want 40.0", agg.EstimatedCost)
	}
	if agg.BySource["claude"].Tokens != 350_000_000 {
		t.Fatalf("claude source tokens = %d, want 350000000", agg.BySource["claude"].Tokens)
	}
	if math.Abs(agg.BySource["claude"].Cost-140.0) > 1e-6 {
		t.Fatalf("claude source cost = %.4f, want 140.0", agg.BySource["claude"].Cost)
	}
	if agg.ByModel[duetModelKey] == nil || agg.ByModel[duetModelKey].Tokens != 100_000_000 {
		t.Fatalf("missing claude-duet model bucket: %+v", agg.ByModel[duetModelKey])
	}
	if agg.SourceDays["claude"]["2026-12-17"] == nil || agg.SourceDays["claude"]["2026-12-17"].Tokens != 100_000_000 {
		t.Fatalf("missing claude SourceDays entry: %+v", agg.SourceDays["claude"]["2026-12-17"])
	}
}

func TestMergeDuetUsageSkipsWhenDisabled(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("VIBE_RPC_DATA_DIR", dir)

	ledger := DuetUsageLedger{
		Version:         1,
		IncludeInTokens: false,
		ByDay: map[string]*DuetDayUsage{
			"2026-12-17": {CostUSD: 50.0},
		},
	}
	b, _ := json.Marshal(ledger)
	_ = os.WriteFile(filepath.Join(dir, "duet-usage.json"), b, 0o600)

	agg := &Aggregate{
		ByDay:    map[string]*DayBucket{},
		ByWeek:   map[string]*DayBucket{},
		BySource: map[string]*SourceStats{},
	}
	mergeDuetUsage(agg)

	if agg.EstimatedCost != 0 || agg.InputTokens != 0 || agg.CacheReadTokens != 0 {
		t.Fatalf("expected no merge when disabled, got cost=%v tokens=%d", agg.EstimatedCost, agg.InputTokens+agg.CacheReadTokens)
	}
}
