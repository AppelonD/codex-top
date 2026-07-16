package history

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/dj/codex-top/internal/codexlog"
)

func TestRecordLatestSuppressesUnchangedObservations(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "history.jsonl"))
	start := time.Date(2026, time.July, 16, 12, 0, 0, 0, time.UTC)

	if recorded, err := store.RecordLatest(observation(start, 10, 100)); err != nil || !recorded {
		t.Fatalf("first record = (%v, %v), want (true, nil)", recorded, err)
	}
	if recorded, err := store.RecordLatest(observation(start.Add(4*time.Minute), 10, 100)); err != nil || recorded {
		t.Fatalf("duplicate record = (%v, %v), want (false, nil)", recorded, err)
	}
	if recorded, err := store.RecordLatest(observation(start.Add(6*time.Minute), 10, 100)); err != nil || !recorded {
		t.Fatalf("record after duplicate window = (%v, %v), want (true, nil)", recorded, err)
	}

	records, err := store.read()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("history contains %d records, want 2", len(records))
	}
}

func TestCalculateTrendsTreatsWeeklyResetAsNewBaseline(t *testing.T) {
	start := time.Date(2026, time.July, 16, 12, 0, 0, 0, time.UTC)
	records := []Record{
		{Timestamp: start.Add(-5 * time.Hour), UsedPercent: 70, Remaining: 30, WindowMinutes: 10080, ResetsAt: 200},
		{Timestamp: start, UsedPercent: 80, Remaining: 20, WindowMinutes: 10080, ResetsAt: 200},
		{Timestamp: start.Add(time.Hour), UsedPercent: 85, Remaining: 15, WindowMinutes: 10080, ResetsAt: 200},
		{Timestamp: start.Add(2 * time.Hour), UsedPercent: 5, Remaining: 95, WindowMinutes: 10080, ResetsAt: 300},
	}

	trends := CalculateTrends(records)
	if !trends.LastHour.Available || trends.LastHour.Used != 5 {
		t.Fatalf("last-hour trend = %+v, want 5%% used after reset", trends.LastHour)
	}
	if !trends.LastFiveHours.Available || trends.LastFiveHours.Used != 5 {
		t.Fatalf("five-hour trend = %+v, want 5%% used after reset", trends.LastFiveHours)
	}
}

func observation(timestamp time.Time, used float64, reset int64) []codexlog.Observation {
	return []codexlog.Observation{{
		Timestamp: timestamp,
		Payload: codexlog.TokenCountPayload{
			RateLimits: codexlog.RateLimits{
				Secondary: &codexlog.RateLimitWindow{
					UsedPercent:   used,
					WindowMinutes: 10080,
					ResetsAt:      reset,
				},
			},
		},
	}}
}
