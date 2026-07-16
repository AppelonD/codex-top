package history

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/dj/codex-top/internal/codexlog"
)

const duplicateWindow = 5 * time.Minute

type Record struct {
	Timestamp     time.Time `json:"timestamp"`
	UsedPercent   float64   `json:"used_percent"`
	Remaining     float64   `json:"remaining_percent"`
	WindowMinutes int64     `json:"window_minutes"`
	ResetsAt      int64     `json:"resets_at"`
}

type Trend struct {
	Available bool
	Used      float64
}

type Trends struct {
	LastHour      Trend
	LastFiveHours Trend
	LastDay       Trend
}

type Store struct {
	path string
}

func NewDefaultStore() (Store, error) {
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Store{}, fmt.Errorf("find home directory: %w", err)
		}
		dataHome = filepath.Join(home, ".local", "share")
	}
	return NewStore(filepath.Join(dataHome, "codex-top", "history.jsonl")), nil
}

func NewStore(path string) Store {
	return Store{path: path}
}

func (store Store) RecordLatest(observations []codexlog.Observation) (bool, error) {
	latest, ok := latestRecord(observations)
	if !ok {
		return false, nil
	}

	records, err := store.read()
	if err != nil {
		return false, err
	}
	if len(records) > 0 && sameObservation(records[len(records)-1], latest) {
		return false, nil
	}

	if err := os.MkdirAll(filepath.Dir(store.path), 0o700); err != nil {
		return false, fmt.Errorf("create history directory: %w", err)
	}
	file, err := os.OpenFile(store.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return false, fmt.Errorf("open history file: %w", err)
	}
	defer file.Close()

	data, err := json.Marshal(latest)
	if err != nil {
		return false, fmt.Errorf("encode history record: %w", err)
	}
	if _, err := fmt.Fprintf(file, "%s\n", data); err != nil {
		return false, fmt.Errorf("write history record: %w", err)
	}
	return true, nil
}

func (store Store) Trends() (Trends, error) {
	records, err := store.read()
	if err != nil {
		return Trends{}, err
	}
	return CalculateTrends(records), nil
}

func CalculateTrends(records []Record) Trends {
	if len(records) == 0 {
		return Trends{}
	}
	sort.Slice(records, func(i, j int) bool {
		return records[i].Timestamp.Before(records[j].Timestamp)
	})
	latest := records[len(records)-1]
	return Trends{
		LastHour:      calculateTrend(records, latest, time.Hour),
		LastFiveHours: calculateTrend(records, latest, 5*time.Hour),
		LastDay:       calculateTrend(records, latest, 24*time.Hour),
	}
}

func (store Store) read() ([]Record, error) {
	file, err := os.Open(store.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open history file: %w", err)
	}
	defer file.Close()

	var records []Record
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		var record Record
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			continue
		}
		records = append(records, record)
	}
	if err := scanner.Err(); err != nil && err != io.EOF {
		return nil, fmt.Errorf("read history file: %w", err)
	}
	return records, nil
}

func latestRecord(observations []codexlog.Observation) (Record, bool) {
	if len(observations) == 0 {
		return Record{}, false
	}
	copyOfObservations := append([]codexlog.Observation(nil), observations...)
	sort.Slice(copyOfObservations, func(i, j int) bool {
		return copyOfObservations[i].Timestamp.Before(copyOfObservations[j].Timestamp)
	})
	latest := copyOfObservations[len(copyOfObservations)-1]
	rateLimits := latest.Payload.RateLimits
	window := longestWindow(rateLimits)
	if window == nil {
		return Record{}, false
	}
	used := clampPercent(window.UsedPercent)
	return Record{
		Timestamp:     latest.Timestamp,
		UsedPercent:   used,
		Remaining:     100 - used,
		WindowMinutes: window.WindowMinutes,
		ResetsAt:      window.ResetsAt,
	}, true
}

func longestWindow(rateLimits codexlog.RateLimits) *codexlog.RateLimitWindow {
	windows := make([]*codexlog.RateLimitWindow, 0, 2)
	if rateLimits.Primary != nil {
		windows = append(windows, rateLimits.Primary)
	}
	if rateLimits.Secondary != nil {
		windows = append(windows, rateLimits.Secondary)
	}
	if len(windows) == 0 {
		return nil
	}
	sort.Slice(windows, func(i, j int) bool {
		return windows[i].WindowMinutes > windows[j].WindowMinutes
	})
	return windows[0]
}

func sameObservation(previous, current Record) bool {
	unchanged := previous.UsedPercent == current.UsedPercent &&
		previous.Remaining == current.Remaining &&
		previous.WindowMinutes == current.WindowMinutes &&
		previous.ResetsAt == current.ResetsAt
	return unchanged && current.Timestamp.Sub(previous.Timestamp) >= 0 && current.Timestamp.Sub(previous.Timestamp) < duplicateWindow
}

func calculateTrend(records []Record, latest Record, period time.Duration) Trend {
	cutoff := latest.Timestamp.Add(-period)
	baselineIndex := -1
	for index, record := range records {
		if !record.Timestamp.After(cutoff) {
			baselineIndex = index
		}
	}
	if baselineIndex < 0 || records[baselineIndex].Timestamp.Equal(latest.Timestamp) {
		return Trend{}
	}

	baseline := records[baselineIndex]
	used := latest.UsedPercent - baseline.UsedPercent
	for index := baselineIndex + 1; index < len(records); index++ {
		previous := records[index-1]
		current := records[index]
		if current.ResetsAt != previous.ResetsAt && current.UsedPercent < previous.UsedPercent {
			used = latest.UsedPercent
		}
	}
	return Trend{Available: true, Used: math.Max(0, used)}
}

func clampPercent(value float64) float64 {
	return math.Max(0, math.Min(100, value))
}
