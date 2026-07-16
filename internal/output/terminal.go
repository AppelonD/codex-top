package output

import (
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/dj/codex-top/internal/codexlog"
	"github.com/dj/codex-top/internal/history"
	"github.com/dj/codex-top/internal/usage"
)

const (
	resetColor = "\033[0m"
	cyanColor  = "\033[36m"
	greenColor = "\033[32m"
)

type Options struct {
	Color bool
	Box   bool
	Width int
}

func PrintDashboard(writer io.Writer, dashboard usage.Dashboard) {
	options := Options{
		Color: colorEnabled(writer),
		Box:   IsTerminal(writer),
		Width: terminalWidth(writer),
	}
	fmt.Fprint(writer, RenderDashboard(dashboard, options))
}

func RenderDashboard(dashboard usage.Dashboard, options Options) string {
	if options.Width <= 0 {
		options.Width = 80
	}
	if options.Box {
		return renderBoxed(dashboard, options)
	}
	return renderPlain(dashboard, options)
}

func ClearScreen(writer io.Writer) {
	if IsTerminal(writer) {
		fmt.Fprint(writer, "\033[H\033[2J")
	}
}

func IsTerminal(writer io.Writer) bool {
	file, ok := writer.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func colorEnabled(writer io.Writer) bool {
	if _, present := os.LookupEnv("NO_COLOR"); present {
		return false
	}
	return IsTerminal(writer)
}

func terminalWidth(writer io.Writer) int {
	if !IsTerminal(writer) {
		return 0
	}
	if value, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && value > 0 {
		return value
	}
	return 80
}

func renderBoxed(dashboard usage.Dashboard, options Options) string {
	width := options.Width - 4
	if width < 1 {
		width = 1
	}
	barWidth := width - 27
	if barWidth < 5 {
		barWidth = 5
	}

	var lines []string
	lines = append(lines, "Codex Top")
	lines = append(lines, "", "Quota")
	lines = append(lines, "  Plan            "+dashboard.Plan)
	lines = append(lines, fmt.Sprintf("  Weekly remaining %s %.0f%%", progressBar(dashboard.WeeklyRemaining, barWidth, true), dashboard.WeeklyRemaining))
	lines = append(lines, "  Resets          "+dashboard.WeeklyReset)
	lines = append(lines, "", "Observed trend (local)", "  Not an official short-term limit")
	lines = append(lines, "  Last hour       "+formatTrend(dashboard.ObservedTrend.LastHour))
	lines = append(lines, "  Last 5 hours    "+formatTrend(dashboard.ObservedTrend.LastFiveHours))
	lines = append(lines, "  Last 24 hours   "+formatTrend(dashboard.ObservedTrend.LastDay))
	lines = append(lines, "")
	lines = append(lines, "Today")
	if dashboard.Today.HasActivity {
		lines = append(lines, "  First activity "+dashboard.Today.FirstActivity.Format("15:04:05"))
		lines = append(lines, "  Last activity  "+dashboard.Today.LastActivity.Format("15:04:05"))
		lines = append(lines, "  Elapsed span   "+formatDuration(dashboard.Today.Elapsed))
		lines = append(lines, fmt.Sprintf("  Completed turns %d", dashboard.Today.CompletedTurns))
		lines = append(lines, "  Turn tokens    "+formatNumber(dashboard.Today.TurnTokens))
	} else {
		lines = append(lines, "  No activity found")
	}
	lines = append(lines, "", "Latest turn")
	lines = append(lines, tokenLines(dashboard.LatestTurn)...)
	lines = append(lines, "", "Current session")
	lines = append(lines, "  Total tokens   "+formatNumber(dashboard.CurrentSession.TotalTokens))
	lines = append(lines, "  Last update    "+dashboard.LastUpdate.Format("2006-01-02 15:04:05"))

	return box(lines, width, options.Color)
}

func renderPlain(dashboard usage.Dashboard, options Options) string {
	barWidth := options.Width - 27
	if barWidth < 5 {
		barWidth = 10
	}

	var builder strings.Builder
	fmt.Fprintln(&builder, "Codex Top")
	fmt.Fprintln(&builder, "")
	fmt.Fprintln(&builder, "Quota")
	fmt.Fprintf(&builder, "  Plan            %s\n", dashboard.Plan)
	fmt.Fprintf(&builder, "  Weekly remaining %s %.0f%%\n", progressBar(dashboard.WeeklyRemaining, barWidth, false), dashboard.WeeklyRemaining)
	fmt.Fprintf(&builder, "  Resets          %s\n", dashboard.WeeklyReset)
	fmt.Fprintln(&builder)
	fmt.Fprintln(&builder, "Observed trend (local)")
	fmt.Fprintln(&builder, "  Not an official short-term limit")
	fmt.Fprintf(&builder, "  Last hour       %s\n", formatTrend(dashboard.ObservedTrend.LastHour))
	fmt.Fprintf(&builder, "  Last 5 hours    %s\n", formatTrend(dashboard.ObservedTrend.LastFiveHours))
	fmt.Fprintf(&builder, "  Last 24 hours   %s\n", formatTrend(dashboard.ObservedTrend.LastDay))
	fmt.Fprintln(&builder)
	fmt.Fprintln(&builder, "Today")
	if dashboard.Today.HasActivity {
		fmt.Fprintf(&builder, "  First activity %s\n", dashboard.Today.FirstActivity.Format("15:04:05"))
		fmt.Fprintf(&builder, "  Last activity  %s\n", dashboard.Today.LastActivity.Format("15:04:05"))
		fmt.Fprintf(&builder, "  Elapsed span   %s\n", formatDuration(dashboard.Today.Elapsed))
		fmt.Fprintf(&builder, "  Completed turns %d\n", dashboard.Today.CompletedTurns)
		fmt.Fprintf(&builder, "  Turn tokens    %s\n", formatNumber(dashboard.Today.TurnTokens))
	} else {
		fmt.Fprintln(&builder, "  No activity found")
	}
	fmt.Fprintln(&builder)
	fmt.Fprintln(&builder, "Latest turn")
	for _, line := range tokenLines(dashboard.LatestTurn) {
		fmt.Fprintln(&builder, line)
	}
	fmt.Fprintln(&builder)
	fmt.Fprintln(&builder, "Current session")
	fmt.Fprintf(&builder, "  Total tokens   %s\n", formatNumber(dashboard.CurrentSession.TotalTokens))
	fmt.Fprintf(&builder, "  Last update    %s\n", dashboard.LastUpdate.Format("2006-01-02 15:04:05"))
	return builder.String()
}

func box(lines []string, width int, color bool) string {
	var builder strings.Builder
	border := "─"
	fmt.Fprintf(&builder, "┌%s┐\n", strings.Repeat(border, width))
	for index, line := range lines {
		if index == 0 {
			line = cyanColor + line + resetColor
		}
		displayLine := truncate(stripANSI(line), width)
		padding := width - len([]rune(displayLine))
		renderedLine := line
		if displayLine != stripANSI(line) {
			renderedLine = displayLine
		}
		fmt.Fprintf(&builder, "│ %s%s │\n", renderedLine, strings.Repeat(" ", padding))
	}
	fmt.Fprintf(&builder, "└%s┘\n", strings.Repeat(border, width))
	if !color {
		return stripANSI(builder.String())
	}
	return builder.String()
}

func progressBar(remaining float64, width int, color bool) string {
	if width < 1 {
		width = 1
	}
	remaining = math.Max(0, math.Min(100, remaining))
	filled := int(math.Round(remaining / 100 * float64(width)))
	fill, empty := "#", "-"
	if color {
		fill, empty = "█", "░"
	}
	bar := "[" + strings.Repeat(fill, filled) + strings.Repeat(empty, width-filled) + "]"
	if color {
		return greenColor + bar + resetColor
	}
	return bar
}

func formatTrend(trend history.Trend) string {
	if !trend.Available {
		return "Collecting history..."
	}
	indicator := "●"
	if trend.Used > 0 {
		indicator = "▲"
	}
	return fmt.Sprintf("%s %.0f%% used", indicator, trend.Used)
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

	result := make([]byte, 0, len(raw)+len(raw)/3)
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

func tokenLines(usageValue codexlog.TokenUsage) []string {
	return []string{
		"  Tokens         " + formatNumber(usageValue.TotalTokens),
		"  Input          " + formatNumber(usageValue.InputTokens),
		"  Cached input   " + formatNumber(usageValue.CachedInputTokens),
		"  Output         " + formatNumber(usageValue.OutputTokens),
		"  Reasoning      " + formatNumber(usageValue.ReasoningOutputTokens),
	}
}

func truncate(value string, width int) string {
	runes := []rune(value)
	if len(runes) <= width {
		return value
	}
	if width <= 1 {
		return string(runes[:width])
	}
	return string(runes[:width-1]) + "…"
}

func stripANSI(value string) string {
	value = strings.ReplaceAll(value, cyanColor, "")
	value = strings.ReplaceAll(value, greenColor, "")
	return strings.ReplaceAll(value, resetColor, "")
}
