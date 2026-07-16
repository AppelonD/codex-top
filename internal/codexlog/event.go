package codexlog

import (
	"encoding/json"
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
	} `json:"info"`
	RateLimits RateLimits `json:"rate_limits"`
}

type Observation struct {
	Timestamp time.Time
	Payload   TokenCountPayload
	File      string
}
