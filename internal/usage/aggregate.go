package usage

import (
	"sort"
	"time"

	"github.com/dj/codex-top/internal/codexlog"
	"github.com/dj/codex-top/internal/history"
)

func BuildDashboard(observations []codexlog.Observation, trends history.Trends) Dashboard {
	sort.Slice(observations, func(i, j int) bool {
		return observations[i].Timestamp.Before(observations[j].Timestamp)
	})
	latest := observations[len(observations)-1]

	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	var todayObservations []codexlog.Observation
	var todayTokens int64
	for _, observation := range observations {
		if !observation.Timestamp.Before(today) {
			todayObservations = append(todayObservations, observation)
			todayTokens += observation.Payload.Info.LastTokenUsage.TotalTokens
		}
	}

	remaining := 0.0
	resetText := "unknown"
	if rateWindow := longestWindow(latest.Payload.RateLimits); rateWindow != nil {
		remaining = 100 - rateWindow.UsedPercent
		if rateWindow.ResetsAt > 0 {
			resetText = time.Unix(rateWindow.ResetsAt, 0).Local().Format("2006-01-02 15:04")
		}
	}

	todayData := Today{}
	if len(todayObservations) > 0 {
		first := todayObservations[0]
		last := todayObservations[len(todayObservations)-1]
		todayData = Today{
			HasActivity:    true,
			FirstActivity:  first.Timestamp,
			LastActivity:   last.Timestamp,
			Elapsed:        last.Timestamp.Sub(first.Timestamp),
			CompletedTurns: len(todayObservations),
			TurnTokens:     todayTokens,
		}
	}

	return Dashboard{
		Plan:            valueOrUnknown(latest.Payload.RateLimits.PlanType),
		WeeklyRemaining: remaining,
		WeeklyReset:     resetText,
		Today:           todayData,
		LatestTurn:      latest.Payload.Info.LastTokenUsage,
		CurrentSession:  latest.Payload.Info.TotalTokenUsage,
		LastUpdate:      latest.Timestamp,
		ObservedTrend:   trends,
	}
}

func longestWindow(rateLimits codexlog.RateLimits) *codexlog.RateLimitWindow {
	candidates := make([]*codexlog.RateLimitWindow, 0, 2)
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

func valueOrUnknown(value string) string {
	if value == "" {
		return "unknown"
	}
	return value
}
