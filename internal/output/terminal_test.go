package output

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dj/codex-top/internal/history"
	"github.com/dj/codex-top/internal/usage"
)

func TestProgressBar(t *testing.T) {
	tests := []struct {
		name      string
		remaining float64
		width     int
		want      string
	}{
		{name: "empty", remaining: 0, width: 10, want: "[----------]"},
		{name: "half", remaining: 50, width: 10, want: "[#####-----]"},
		{name: "full", remaining: 100, width: 10, want: "[##########]"},
		{name: "clamped", remaining: 120, width: 5, want: "[#####]"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := progressBar(test.remaining, test.width, false); got != test.want {
				t.Fatalf("progressBar(%v, %d) = %q, want %q", test.remaining, test.width, got, test.want)
			}
		})
	}
}

func TestRenderDashboardPlainOutput(t *testing.T) {
	dashboard := usage.Dashboard{Plan: "plus", WeeklyRemaining: 91, WeeklyReset: "tomorrow"}
	output := RenderDashboard(dashboard, Options{Width: 36})

	if strings.Contains(output, "\033[") {
		t.Fatal("plain output contains ANSI escape sequences")
	}
	if strings.Contains(output, "┌") || strings.Contains(output, "└") {
		t.Fatal("plain output contains boxed layout")
	}
	if !strings.Contains(output, "Weekly remaining [########-] 91%") {
		t.Fatalf("plain output does not contain weekly remaining value: %q", output)
	}
	if !strings.Contains(output, "[########-]") {
		t.Fatalf("plain output does not contain progress bar: %q", output)
	}
	if !strings.Contains(output, "Collecting history...") {
		t.Fatalf("plain output does not use calm history wording: %q", output)
	}
}

func TestRenderDashboardTrendWording(t *testing.T) {
	dashboard := usage.Dashboard{
		Plan:            "plus",
		WeeklyRemaining: 91,
		WeeklyReset:     "tomorrow",
		ObservedTrend: history.Trends{
			LastHour:      history.Trend{Available: true, Used: 1},
			LastFiveHours: history.Trend{Available: true, Used: 3},
		},
	}
	output := RenderDashboard(dashboard, Options{Width: 80})

	if !strings.Contains(output, "Observed trend (local)") {
		t.Fatalf("output does not identify the local trend: %q", output)
	}
	if !strings.Contains(output, "Not an official short-term limit") {
		t.Fatalf("output does not qualify the trend: %q", output)
	}
	if !strings.Contains(output, "Last hour       ▲ 1% used") {
		t.Fatalf("output does not show the rising trend indicator: %q", output)
	}
	if !strings.Contains(output, "Last 5 hours    ▲ 3% used") {
		t.Fatalf("output does not show the five-hour trend: %q", output)
	}
	if strings.Index(output, "Quota") > strings.Index(output, "Observed trend") {
		t.Fatal("quota section should appear before observed trend")
	}
}

func TestRenderDashboardNarrowBoxFitsWidth(t *testing.T) {
	dashboard := usage.Dashboard{Plan: "plus", WeeklyRemaining: 91, WeeklyReset: "tomorrow"}
	output := RenderDashboard(dashboard, Options{Box: true, Width: 24})

	for _, line := range strings.Split(strings.TrimSuffix(output, "\n"), "\n") {
		if width := len([]rune(line)); width > 24 {
			t.Fatalf("narrow boxed line has width %d: %q", width, line)
		}
	}
	if strings.Contains(output, "\033[") {
		t.Fatal("no-color boxed output contains ANSI escape sequences")
	}
}

func TestPrintDashboardRedirectedOutputIsPlain(t *testing.T) {
	var redirected bytes.Buffer
	PrintDashboard(&redirected, usage.Dashboard{Plan: "plus", WeeklyRemaining: 91})

	output := redirected.String()
	if strings.Contains(output, "\033[") {
		t.Fatal("redirected output contains ANSI escape sequences")
	}
	if strings.Contains(output, "┌") || strings.Contains(output, "└") {
		t.Fatal("redirected output contains boxed layout")
	}
}
