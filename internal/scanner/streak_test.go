package scanner

import (
	"testing"
	"time"
)

// useZone pins time.Local for the test.
func useZone(t *testing.T, zone string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Skipf("tzdata for %s unavailable: %v", zone, err)
	}
	prev := time.Local
	t.Cleanup(func() { time.Local = prev })
	time.Local = loc
	return loc
}

func aggOfDays(days ...string) *Aggregate {
	byDay := map[string]*DayBucket{}
	for _, d := range days {
		byDay[d] = &DayBucket{ActiveMs: 60_000, Sessions: 1}
	}
	return AggregateFrom(&ScanCache{Files: map[string]*TranscriptSummary{
		"/t/a.jsonl": {Source: "claude", ByDay: byDay},
	}})
}

func TestLongestStreakAcrossDST(t *testing.T) {
	tests := []struct {
		name string
		zone string
		days []string
		want int
	}{
		{"New York spring forward", "America/New_York", []string{"2026-03-06", "2026-03-07", "2026-03-08", "2026-03-09", "2026-03-10"}, 5},
		{"New York fall back", "America/New_York", []string{"2026-10-31", "2026-11-01", "2026-11-02"}, 3},
		{"Zurich spring forward", "Europe/Zurich", []string{"2026-03-28", "2026-03-29", "2026-03-30", "2026-03-31"}, 4},
		{"Zurich fall back", "Europe/Zurich", []string{"2026-10-24", "2026-10-25", "2026-10-26"}, 3},
		{"gap breaks the run", "Europe/Zurich", []string{"2026-03-27", "2026-03-28", "2026-03-30", "2026-03-31", "2026-04-01"}, 3},
		{"month and year boundaries", "UTC", []string{"2026-12-30", "2026-12-31", "2027-01-01", "2027-01-02"}, 4},
		{"single day", "UTC", []string{"2026-05-05"}, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			useZone(t, tc.zone)
			if got := aggOfDays(tc.days...).LongestStreak; got != tc.want {
				t.Fatalf("LongestStreak = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestCurrentStreakAndDaysSinceFirstAcrossDST(t *testing.T) {
	tests := []struct {
		name       string
		zone       string
		now        time.Time // wall clock, in zone
		days       []string
		wantStreak int
		wantFirst  int
	}{
		{
			name:       "New York, spring forward inside the streak",
			zone:       "America/New_York",
			now:        time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC),
			days:       []string{"2026-03-01", "2026-03-07", "2026-03-08", "2026-03-09", "2026-03-10"},
			wantStreak: 4,
			wantFirst:  10,
		},
		{
			name:       "today not yet active keeps yesterday's streak",
			zone:       "Europe/Zurich",
			now:        time.Date(2026, 3, 30, 0, 30, 0, 0, time.UTC),
			days:       []string{"2026-03-27", "2026-03-28", "2026-03-29"},
			wantStreak: 3,
			wantFirst:  4,
		},
		{
			name:       "Zurich fall back",
			zone:       "Europe/Zurich",
			now:        time.Date(2026, 10, 26, 23, 59, 0, 0, time.UTC),
			days:       []string{"2026-10-20", "2026-10-25", "2026-10-26"},
			wantStreak: 2,
			wantFirst:  7,
		},
		{
			name:       "streak broken two days ago",
			zone:       "America/New_York",
			now:        time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC),
			days:       []string{"2026-03-07", "2026-03-08"},
			wantStreak: 0,
			wantFirst:  4,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			loc := useZone(t, tc.zone)
			now := time.Date(tc.now.Year(), tc.now.Month(), tc.now.Day(), tc.now.Hour(), tc.now.Minute(), 0, 0, loc)
			prev := streakNow
			t.Cleanup(func() { streakNow = prev })
			streakNow = func() time.Time { return now }

			agg := aggOfDays(tc.days...)
			if agg.Streak != tc.wantStreak || agg.DaysSinceFirst != tc.wantFirst {
				t.Fatalf("Streak=%d DaysSinceFirst=%d, want %d / %d", agg.Streak, agg.DaysSinceFirst, tc.wantStreak, tc.wantFirst)
			}
		})
	}
}

func TestCalendarDays(t *testing.T) {
	ny := useZone(t, "America/New_York")
	mid := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, ny) }
	tests := []struct {
		a, b time.Time
		want int
	}{
		{mid(2026, 3, 8), mid(2026, 3, 9), 1},   // 23h
		{mid(2026, 11, 1), mid(2026, 11, 2), 1}, // 25h
		{mid(2026, 3, 7), mid(2026, 3, 9), 2},
		{mid(2026, 1, 1), mid(2027, 1, 1), 365},
		{mid(2026, 3, 9), mid(2026, 3, 8), -1},
		{mid(2026, 5, 5), mid(2026, 5, 5), 0},
	}
	for _, tc := range tests {
		if got := calendarDays(tc.a, tc.b); got != tc.want {
			t.Errorf("calendarDays(%s, %s) = %d, want %d", tc.a.Format("2006-01-02"), tc.b.Format("2006-01-02"), got, tc.want)
		}
	}
}
