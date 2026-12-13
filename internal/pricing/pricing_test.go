package pricing

import (
	"math"
	"testing"
)

func TestPricingKeyFor(t *testing.T) {
	tests := []struct {
		model string
		want  string
	}{
		// Empty and unknown models fall back to the generic Gemini Pro rate.
		{"", "gemini-pro"},
		{"gpt-5", "gemini-pro"},
		{"totally-unknown", "gemini-pro"},

		// Claude: exact family + version.
		{"claude-opus-4-5-20251101", "opus-4-5"},
		// Opus 4.1 has no entry of its own: it gets the generic opus rate.
		{"claude-opus-4-1-20250805", "opus"},
		{"claude-sonnet-4-20250514", "sonnet-4"},
		{"claude-sonnet-4-5", "sonnet-4-5"},
		{"claude-haiku-4-5-20251001", "haiku-4-5"},
		{"claude-opus-4-7", "opus-4-7"},
		{"claude-opus-5-5", "opus-5-5"},
		{"claude-fable-5[1m]", "fable-5"},
		{"Claude-Opus-4-6", "opus-4-6"},
		{"opus", "opus"},
		{"sonnet", "sonnet"},
		{"haiku", "haiku"},
		{"fable", "fable"},
		// Unknown Claude version falls back to the tier's generic rate.
		{"claude-opus-9-9", "opus"},
		{"claude-haiku-3", "haiku"},
		// Mythos is a Claude tier without a table entry: falls back to sonnet.
		{"claude-mythos-1", "sonnet"},
		{"mythos", "sonnet"},

		// Gemini.
		{"gemini-2.5-pro", "gemini-2-5-pro"},
		{"gemini-2.5-flash", "gemini-2-5-flash"},
		{"gemini-2.5-flash-lite", "gemini-2-5-flash-lite"},
		// x.0 models keep their explicit minor version in the table.
		{"gemini-2.0-flash", "gemini-2-0-flash"},
		{"gemini-2.0-flash-001", "gemini-2-0-flash"},
		{"gemini-2.0-pro-exp", "gemini-2-0-pro"},
		// ...but an x.0 model without its own entry still finds the x entry.
		{"gemini-3.0-pro", "gemini-3-pro"},
		{"gemini-3-pro-preview", "gemini-3-pro"},
		{"gemini-3-flash-high", "gemini-3-flash"},
		{"gemini-4-neon", "gemini-4-neon"},
		{"gemini-4-flash-lite-20260101", "gemini-4-flash-lite"},
		{"gemini-pro", "gemini-pro"},
		{"gemini", "gemini-pro"},
		// Unknown Gemini version: tier fallback.
		{"gemini-9-flash", "gemini-flash"},
		{"gemini-9-ultra", "gemini-pro"},
		// Bare Antigravity tier names.
		{"flash", "gemini-flash"},
		{"flash_lite", "gemini-flash-lite"},
		{"flash-lite", "gemini-flash-lite"},
		{"neon", "gemini-neon"},
		{"pro", "gemini-pro"},
	}
	for _, tc := range tests {
		t.Run(tc.model, func(t *testing.T) {
			if got := PricingKeyFor(tc.model); got != tc.want {
				t.Fatalf("PricingKeyFor(%q) = %q, want %q", tc.model, got, tc.want)
			}
		})
	}
}

func TestModelKeyFor(t *testing.T) {
	tests := []struct {
		model string
		want  string
	}{
		// ModelKeyFor keeps the parsed key even when the table has no entry.
		{"claude-opus-4-1-20250805", "opus-4-1"},
		{"claude-mythos-1", "mythos-1"},
		{"gemini-9-ultra", "gemini-9-ultra"},
		{"gemini-2.5-pro", "gemini-2-5-pro"},
		{"claude-sonnet-4-20250514", "sonnet-4"},
		// Nothing parseable: same as PricingKeyFor.
		{"", "gemini-pro"},
		{"gpt-5", "gemini-pro"},
	}
	for _, tc := range tests {
		if got := ModelKeyFor(tc.model); got != tc.want {
			t.Errorf("ModelKeyFor(%q) = %q, want %q", tc.model, got, tc.want)
		}
	}
}

func TestRatesForUnknownIsGeminiPro(t *testing.T) {
	if got, want := RatesFor("no-such-model"), Table["gemini-pro"]; got != want {
		t.Fatalf("RatesFor(unknown) = %+v, want %+v", got, want)
	}
}

func TestTableKeysResolveToThemselves(t *testing.T) {
	// Every table key must be reachable from its own id, otherwise the rate
	// can never be used.
	for key := range Table {
		if got := PricingKeyFor(key); got != key {
			t.Errorf("PricingKeyFor(%q) = %q, table entry unreachable", key, got)
		}
	}
}

func TestModelKeyForDropsZeroMinor(t *testing.T) {
	// Aggregates are keyed by ModelKeyFor: keep the historical key so old
	// scan caches still line up.
	if got := ModelKeyFor("gemini-2.0-flash"); got != "gemini-2-flash" {
		t.Fatalf("ModelKeyFor(gemini-2.0-flash) = %q, want gemini-2-flash", got)
	}
}

func TestCostFor(t *testing.T) {
	const eps = 1e-9
	tests := []struct {
		name  string
		model string
		u     Usage
		want  float64
	}{
		{"zero usage", "claude-opus-4-5", Usage{}, 0},
		{"one million input", "claude-opus-4-5", Usage{InputTokens: 1_000_000}, 5.00},
		{"one million output", "claude-opus-4-5", Usage{OutputTokens: 1_000_000}, 25.00},
		{"cache read", "claude-opus-4-5", Usage{CacheReadTokens: 1_000_000}, 0.50},
		{"cache write", "claude-opus-4-5", Usage{CacheWriteTokens: 1_000_000}, 6.25},
		{
			"mixed sonnet-4",
			"claude-sonnet-4-20250514",
			Usage{InputTokens: 10_000, OutputTokens: 2_000, CacheReadTokens: 500_000, CacheWriteTokens: 40_000},
			// 10k*3 + 2k*15 + 500k*0.30 + 40k*3.75 = 30000+30000+150000+150000 = 360000 / 1e6
			0.36,
		},
		{
			// Gemini has no cache-write rate: cache-write tokens are free.
			"gemini cache write is free",
			"gemini-2.5-pro",
			Usage{CacheWriteTokens: 1_000_000},
			0,
		},
		{
			"gemini flash mixed",
			"gemini-2.5-flash",
			Usage{InputTokens: 1_000_000, OutputTokens: 1_000_000, CacheReadTokens: 1_000_000},
			0.30 + 2.50 + 0.075,
		},
		{"gemini 2.0 flash", "gemini-2.0-flash", Usage{InputTokens: 1_000_000, OutputTokens: 1_000_000}, 0.10 + 0.40},
		{"unknown model uses gemini-pro", "mystery", Usage{InputTokens: 1_000_000, OutputTokens: 1_000_000}, 2.00 + 12.00},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CostFor(tc.model, tc.u); math.Abs(got-tc.want) > eps {
				t.Fatalf("CostFor(%q, %+v) = %v, want %v", tc.model, tc.u, got, tc.want)
			}
		})
	}
}

func TestFmtCost(t *testing.T) {
	tests := []struct {
		in   float64
		want string
	}{
		{-5, "$0"},
		{0, "$0"},
		{0.0001, "$0.0001"},
		{0.00999, "$0.0100"},
		{0.01, "$0.01"},
		{1.234, "$1.23"},
		{99.99, "$99.99"},
		{100, "$100"},
		{123.5, "$124"},
		{999.4, "$999"},
		{1000, "$1.00k"},
		{1234.5, "$1.23k"},
		{9999, "$10.00k"},
		{10_000, "$10.0k"},
		{123_456, "$123.5k"},
	}
	for _, tc := range tests {
		if got := FmtCost(tc.in); got != tc.want {
			t.Errorf("FmtCost(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
