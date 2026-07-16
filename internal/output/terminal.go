package output

import (
	"fmt"
	"io"
	"time"

	"github.com/dj/codex-top/internal/usage"
)

func PrintDashboard(writer io.Writer, dashboard usage.Dashboard) {
	fmt.Fprintln(writer, "──────────────────────────────────────────────")
	fmt.Fprintln(writer, "                 Codex Top")
	fmt.Fprintln(writer, "──────────────────────────────────────────────")
	fmt.Fprintf(writer, " Plan             %s\n", dashboard.Plan)
	fmt.Fprintf(writer, " Weekly remaining %.0f%%\n", dashboard.WeeklyRemaining)
	fmt.Fprintf(writer, " Weekly reset     %s\n", dashboard.WeeklyReset)
	fprintln(writer)

	if dashboard.Today.HasActivity {
		fmt.Fprintln(writer, " Today")
		fmt.Fprintf(writer, "   First activity %s\n", dashboard.Today.FirstActivity.Format("15:04:05"))
		fmt.Fprintf(writer, "   Last activity  %s\n", dashboard.Today.LastActivity.Format("15:04:05"))
		fmt.Fprintf(writer, "   Elapsed span   %s\n", formatDuration(dashboard.Today.Elapsed))
		fmt.Fprintf(writer, "   Completed turns %d\n", dashboard.Today.CompletedTurns)
		fmt.Fprintf(writer, "   Turn tokens    %s\n", formatNumber(dashboard.Today.TurnTokens))
	} else {
		fmt.Fprintln(writer, " Today")
		fmt.Fprintln(writer, "   No activity found")
	}

	fprintln(writer)
	fmt.Fprintln(writer, " Latest turn")
	fmt.Fprintf(writer, "   Tokens         %s\n", formatNumber(dashboard.LatestTurn.TotalTokens))
	fmt.Fprintf(writer, "   Input          %s\n", formatNumber(dashboard.LatestTurn.InputTokens))
	fmt.Fprintf(writer, "   Cached input   %s\n", formatNumber(dashboard.LatestTurn.CachedInputTokens))
	fmt.Fprintf(writer, "   Output         %s\n", formatNumber(dashboard.LatestTurn.OutputTokens))
	fmt.Fprintf(writer, "   Reasoning      %s\n", formatNumber(dashboard.LatestTurn.ReasoningOutputTokens))

	fprintln(writer)
	fmt.Fprintln(writer, " Current session")
	fmt.Fprintf(writer, "   Total tokens   %s\n", formatNumber(dashboard.CurrentSession.TotalTokens))
	fmt.Fprintf(writer, "   Last update    %s\n", dashboard.LastUpdate.Format("2006-01-02 15:04:05"))
	fmt.Fprintln(writer, "──────────────────────────────────────────────")
}

func fprintln(writer io.Writer) {
	fmt.Fprintln(writer)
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
