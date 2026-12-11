package output

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/dj/codex-top/internal/sessionmeta"
)

func PrintContextReport(w io.Writer, r sessionmeta.Report) {
	fmt.Fprint(w, RenderContextReport(r, Options{Box: IsTerminal(w), Color: colorEnabled(w), Width: terminalWidth(w)}))
}
func RenderContextReport(r sessionmeta.Report, o Options) string {
	lines := []string{"Codex Top — Context / Compaction", r.Since.Format(time.RFC3339) + " — " + r.Until.Format(time.RFC3339)}
	visible := 0
	for _, m := range r.Contexts {
		if !m.Active {
			continue
		}
		visible++
		status := ""
		if m.Stale {
			status = " STALE"
		}
		if len(m.Quality) > 0 {
			status += " [limited measurements]"
		}
		lines = append(lines, "", fmt.Sprintf("Session %s (%s)%s", shortID(m.Session), m.Role, status))
		model := m.Model
		if model == "" {
			model = "unknown"
		}
		lines = append(lines, "  Window "+shortID(m.Window)+"; model "+model)
		lines = append(lines, "  Capacity "+contextValue(m.Capacity), "  Occupancy "+contextValue(m.Occupied))
		if m.OccupancyPercent != nil {
			lines = append(lines, fmt.Sprintf("  Occupancy utilization %.2f%% (same explicit sample)", *m.OccupancyPercent))
		}
		lines = append(lines, "  Request input "+contextValue(m.RequestInput)+" (not occupancy)")
		actual, markers := 0, 0
		for _, h := range m.History {
			if h.Marker {
				markers++
			} else {
				actual++
			}
		}
		lines = append(lines, fmt.Sprintf("  Observed switches %d; compactions %d; history markers %d", len(m.Changes), actual, markers))
		start := len(m.History) - 3
		if start < 0 {
			start = 0
		}
		if start > 0 {
			lines = append(lines, fmt.Sprintf("  Showing last 3 of %d entries; JSON contains full history", len(m.History)))
		}
		for _, h := range m.History[start:] {
			kind := "COMPACTED"
			if h.Marker {
				kind = "HISTORY MARKER (not a new compaction)"
			} else if h.Number != nil {
				kind += fmt.Sprintf(" #%d", *h.Number)
			}
			lines = append(lines, "  "+h.At.In(r.Until.Location()).Format(time.RFC3339)+" "+kind)
			if !h.Marker {
				lines = append(lines, "    Window "+shortID(h.Previous)+" -> "+shortID(h.Window))
				lines = append(lines, "    Occupancy before/after "+integer(h.BeforeOccupied)+" / "+integer(h.AfterOccupied)+"; duration ms "+decimal(h.DurationMS))
				lines = append(lines, "    Adjacent request input "+contextValue(h.RequestBefore)+" -> "+contextValue(h.RequestAfter)+" (proxy only)")
			}
			if len(h.Quality) > 0 {
				lines = append(lines, "    Quality: "+strings.Join(h.Quality, ", "))
			}
		}
		if len(m.LocalSpans) == 0 {
			lines = append(lines, "  Local lifecycle spans unavailable / not observed")
		}
		first := len(m.LocalSpans) - 3
		if first < 0 {
			first = 0
		}
		for _, v := range m.LocalSpans[first:] {
			lines = append(lines, "  "+v.ObservedAt.Format(time.RFC3339)+" LOCAL COMPACTION ITEM", "    Observed lifecycle ms "+decimal(v.ObservedMS)+" (not internal duration; window link unavailable)")
		}
	}
	if visible == 0 {
		lines = append(lines, "", "No context/activity observations in the selected interval.")
	}
	if r.Incomplete {
		lines = append(lines, "", "INCOMPLETE input/attribution coverage; unknown is not zero.")
	}
	lines = append(lines, "", "Request input, cumulative usage and capacity do not establish occupancy.", "Event timestamps/adjacent requests do not measure compaction duration.", "Counts are observed events, not proof of complete coverage.")
	if !o.Box {
		return strings.Join(lines, "\n") + "\n"
	}
	width := o.Width - 4
	if o.Width <= 0 {
		width = 76
	}
	if width < 1 {
		width = 1
	}
	// Preserve measurement labels/warnings on narrow terminals rather than clipping.
	var wrapped []string
	for _, line := range lines {
		rr := []rune(line)
		for len(rr) > width {
			wrapped = append(wrapped, string(rr[:width]))
			rr = rr[width:]
		}
		wrapped = append(wrapped, string(rr))
	}
	return box(wrapped, width, o.Color)
}
func shortID(id string) string {
	if id == "" {
		return "unknown"
	}
	if len(id) > 12 {
		return id[:12]
	}
	return id
}
func integer(n *int64) string {
	if n == nil {
		return "unknown"
	}
	return formatNumber(*n)
}
func decimal(n *float64) string {
	if n == nil {
		return "unknown"
	}
	return fmt.Sprintf("%.3f", *n)
}
func contextValue(v *sessionmeta.ContextMeasurement) string {
	if v == nil {
		return "unknown"
	}
	return fmt.Sprintf("%s @ %s [%s; window %s]", formatNumber(v.Value), v.ObservedAt.Format(time.RFC3339), v.Provenance, shortID(v.Window))
}
