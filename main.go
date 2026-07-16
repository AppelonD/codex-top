package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Event struct {
	Timestamp string          `json:"timestamp"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

type TokenUsage struct {
	InputTokens           int64 `json:"input_tokens"`
	CachedInputTokens     int64 `json:"cached_input_tokens"`
	OutputTokens          int64 `json:"output_tokens"`
	ReasoningOutputTokens int64 `json:"reasoning_output_tokens"`
	TotalTokens           int64 `json:"total_tokens"`
}

type RateLimitWindow struct {
	UsedPercent   float64 `json:"used_percent"`
	WindowMinutes int64   `json:"window_minutes"`
	ResetsAt      int64   `json:"resets_at"`
}

type RateLimits struct {
	LimitID   string           `json:"limit_id"`
	Primary   *RateLimitWindow `json:"primary"`
	Secondary *RateLimitWindow `json:"secondary"`
	PlanType  string           `json:"plan_type"`
}

type TokenCountPayload struct {
	Type string `json:"type"`
	Info struct {
		TotalTokenUsage TokenUsage `json:"total_token_usage"`
		LastTokenUsage  TokenUsage `json:"last_token_usage"`
		RateLimits      RateLimits `json:"rate_limits"`
	} `json:"info"`
}

type Observation struct {
	Timestamp time.Time
	Payload   TokenCountPayload
	File      string
}

func main() {
	codexHome, err := findCodexHome()
	if err != nil {
		fatal(err)
	}

	sessionRoot := filepath.Join(codexHome, "sessions")
	observations, err := readObservations(sessionRoot)
	if err != nil {
		fatal(err)
	}

	if len(observations) == 0 {
		fatal(errors.New("ingen token_count-hændelser blev fundet"))
	}

	sort.Slice(observations, func(i, j int) bool {
		return observations[i].Timestamp.Before(observations[j].Timestamp)
	})

	printDashboard(observations)
}

func findCodexHome() (string, error) {
	if value := os.Getenv("CODEX_HOME"); value != "" {
		return value, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find hjemmemappe: %w", err)
	}

	return filepath.Join(home, ".codex"), nil
}

func readObservations(root string) ([]Observation, error) {
	var observations []Observation

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".jsonl") {
			return nil
		}

		fileObservations, err := readSessionFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "advarsel: kunne ikke læse %s: %v\n", path, err)
			return nil
		}

		observations = append(observations, fileObservations...)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("gennemgå sessionsmappe: %w", err)
	}

	return observations, nil
}

func readSessionFile(path string) ([]Observation, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var observations []Observation

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)

	for scanner.Scan() {
		line := scanner.Bytes()

		if !strings.Contains(string(line), `"token_count"`) {
			continue
		}

		var event Event
		if err := json.Unmarshal(line, &event); err != nil {
			continue
		}

		if event.Type != "event_msg" {
			continue
		}

		var payload TokenCountPayload
		if err := json.Unmarshal(event.Payload, &payload); err != nil {
			continue
		}

		if payload.Type != "token_count" {
			continue
		}

		timestamp, err := time.Parse(time.RFC3339Nano, event.Timestamp)
		if err != nil {
			continue
		}

		observations = append(observations, Observation{
			Timestamp: timestamp.Local(),
			Payload:   payload,
			File:      path,
		})
	}

	if err := scanner.Err(); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}

	return observations, nil
}

func printDashboard(observations []Observation) {
	latest := observations[len(observations)-1]
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	var todayObservations []Observation
	var todayTokens int64

	for _, observation := range observations {
		if !observation.Timestamp.Before(today) {
			todayObservations = append(todayObservations, observation)
			todayTokens += observation.Payload.Info.LastTokenUsage.TotalTokens
		}
	}

	rateWindow := longestWindow(latest.Payload.Info.RateLimits)
	remaining := 0.0
	resetText := "ukendt"

	if rateWindow != nil {
		remaining = 100 - rateWindow.UsedPercent

		if rateWindow.ResetsAt > 0 {
			resetText = time.Unix(rateWindow.ResetsAt, 0).
				Local().
				Format("2006-01-02 15:04")
		}
	}

	fmt.Println("──────────────────────────────────────────────")
	fmt.Println("                 Codex Top")
	fmt.Println("──────────────────────────────────────────────")
	fmt.Printf(" Plan             %s\n", valueOrUnknown(latest.Payload.Info.RateLimits.PlanType))
	fmt.Printf(" Weekly remaining %.0f%%\n", remaining)
	fmt.Printf(" Weekly reset     %s\n", resetText)
	fmt.Println()

	if len(todayObservations) > 0 {
		first := todayObservations[0]
		last := todayObservations[len(todayObservations)-1]

		fmt.Println(" Today")
		fmt.Printf("   First activity %s\n", first.Timestamp.Format("15:04:05"))
		fmt.Printf("   Last activity  %s\n", last.Timestamp.Format("15:04:05"))
		fmt.Printf("   Elapsed span   %s\n", formatDuration(last.Timestamp.Sub(first.Timestamp)))
		fmt.Printf("   Completed turns %d\n", len(todayObservations))
		fmt.Printf("   Turn tokens    %s\n", formatNumber(todayTokens))
	} else {
		fmt.Println(" Today")
		fmt.Println("   No activity found")
	}

	fmt.Println()
	fmt.Println(" Latest turn")
	fmt.Printf("   Tokens         %s\n",
		formatNumber(latest.Payload.Info.LastTokenUsage.TotalTokens))
	fmt.Printf("   Input          %s\n",
		formatNumber(latest.Payload.Info.LastTokenUsage.InputTokens))
	fmt.Printf("   Cached input   %s\n",
		formatNumber(latest.Payload.Info.LastTokenUsage.CachedInputTokens))
	fmt.Printf("   Output         %s\n",
		formatNumber(latest.Payload.Info.LastTokenUsage.OutputTokens))
	fmt.Printf("   Reasoning      %s\n",
		formatNumber(latest.Payload.Info.LastTokenUsage.ReasoningOutputTokens))

	fmt.Println()
	fmt.Println(" Current session")
	fmt.Printf("   Total tokens   %s\n",
		formatNumber(latest.Payload.Info.TotalTokenUsage.TotalTokens))
	fmt.Printf("   Last update    %s\n",
		latest.Timestamp.Format("2006-01-02 15:04:05"))

	fmt.Println("──────────────────────────────────────────────")
}

func longestWindow(rateLimits RateLimits) *RateLimitWindow {
	var candidates []*RateLimitWindow

	if rateLimits.Primary != nil {
		candidates = append(candidates, rateLimits.Primary)
	}
	if rateLimits.Secondary != nil {
		candidates = append(candidates, rateLimits.Secondary)
	}
	if len(candidates) == 0 {
		return nil
	}

	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].WindowMinutes > candidates[j].WindowMinutes
	})

	return candidates[0]
}

func formatDuration(duration time.Duration) string {
	if duration < 0 {
		duration = -duration
	}

	hours := int(duration.Hours())
	minutes := int(duration.Minutes()) % 60

	if hours > 0 {
		return fmt.Sprintf("%dh %02dm", hours, minutes)
	}

	return fmt.Sprintf("%dm", minutes)
}

func formatNumber(value int64) string {
	raw := fmt.Sprintf("%d", value)
	if len(raw) <= 3 {
		return raw
	}

	var result []byte
	firstGroup := len(raw) % 3
	if firstGroup == 0 {
		firstGroup = 3
	}

	result = append(result, raw[:firstGroup]...)

	for index := firstGroup; index < len(raw); index += 3 {
		result = append(result, ',')
		result = append(result, raw[index:index+3]...)
	}

	return string(result)
}

func valueOrUnknown(value string) string {
	if value == "" {
		return "unknown"
	}
	return value
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "codex-top: %v\n", err)
	os.Exit(1)
}
