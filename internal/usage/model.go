package usage

import (
	"time"

	"github.com/dj/codex-top/internal/codexlog"
	"github.com/dj/codex-top/internal/history"
)

type Dashboard struct {
	Plan            string
	WeeklyRemaining float64
	WeeklyReset     string
	Today           Today
	LatestTurn      codexlog.TokenUsage
	CurrentSession  codexlog.TokenUsage
	LastUpdate      time.Time
	ObservedTrend   history.Trends
}

type Today struct {
	HasActivity    bool
	FirstActivity  time.Time
	LastActivity   time.Time
	Elapsed        time.Duration
	CompletedTurns int
	TurnTokens     int64
}
