package output

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/dj/codex-top/internal/ledger"
)

func PrintReport(w io.Writer, r ledger.Report, now time.Time) {
	var b bytes.Buffer
	printReportPlain(&b, r, now)
	if IsTerminal(w) {
		width := terminalWidth(w) - 4
		if width < 1 {
			width = 1
		}
		fmt.Fprint(w, box(strings.Split(strings.TrimSuffix(b.String(), "\n"), "\n"), width, colorEnabled(w)))
		return
	}
	fmt.Fprint(w, b.String())
}
func printReportPlain(w io.Writer, r ledger.Report, now time.Time) {
	fmt.Fprintln(w, "Codex Top —", now.Format("2006-01-02 15:04:05 MST"))
	fmt.Fprintln(w, "\nOfficial quota observations (account-based; never summed)")
	for _, minutes := range []int64{300, 10080} {
		name := "5-hour"
		if minutes == 10080 {
			name = "Weekly"
		}
		q, ok := r.Quotas[minutes]
		if !ok {
			fmt.Fprintf(w, "  %s: unknown\n", name)
			continue
		}
		status := ""
		if q.Stale {
			status += " STALE"
		}
		if q.Conflict {
			status += " CONFLICT"
		}
		fmt.Fprintf(w, "  %s: %.1f%% remaining %s%s\n    Reset %s\n    Observed %s (%s)\n", name, 100-q.Window.Used, progressBar(100-q.Window.Used, 12, false), status, time.Unix(q.Window.Reset, 0).In(now.Location()).Format(time.RFC3339), q.At.In(now.Location()).Format(time.RFC3339), q.Source)
	}
	fmt.Fprint(w, "  Credits balance: ")
	if c := r.Credits; c != nil {
		balance := "unknown"
		if c.Credits.Balance != nil {
			balance = *c.Credits.Balance
		}
		fmt.Fprintf(w, "%s (has_credits=%t, unlimited=%t)\n    Observed %s (%s)", balance, c.Credits.Has, c.Credits.Unlimited, c.At.In(now.Location()).Format(time.RFC3339), c.Source)
		if c.Stale {
			fmt.Fprint(w, " STALE")
		}
		if c.Conflict {
			fmt.Fprint(w, " CONFLICT")
		}
		fmt.Fprintln(w)
	} else {
		fmt.Fprintln(w, "unknown")
	}
	fmt.Fprintln(w, "\nToday — observed token usage (reasoning and cache are subsets)")
	for _, s := range r.Sources {
		status := ""
		if s.Incomplete {
			status = " INCOMPLETE (lower bound)"
		}
		if now.Sub(s.ObservedAt) > ledger.StaleAfter {
			status += " STALE"
		}
		fmt.Fprintf(w, "  Source %s%s; observed %s\n", s.Source, status, s.ObservedAt.In(now.Location()).Format(time.RFC3339))
		printTokens(w, s.Tokens)
	}
	status := ""
	if r.Incomplete {
		status = " INCOMPLETE (lower bound)"
	}
	fmt.Fprintln(w, "  Combined"+status)
	printTokens(w, r.Total)
	if r.Shared {
		fmt.Fprintln(w, "  Shared/copied observations counted once; source attribution is deterministic, not machine execution proof.")
	}
	if r.Conflict {
		fmt.Fprintln(w, "  CONFLICT: incompatible observations/accounts; combined quota/credits are not authoritative.")
	}
	fmt.Fprintln(w, "  Local observations only; absent logs and unexported activity cannot be recovered.")
}
func printTokens(w io.Writer, t ledger.Tokens) {
	ratio := "unknown"
	if t.Input > 0 {
		ratio = fmt.Sprintf("%.2f%%", 100*float64(t.Cached)/float64(t.Input))
	}
	fmt.Fprintf(w, "    Total          %s\n    Input          %s\n    Cached input   %s\n    Uncached input %s\n    Output         %s\n    Reasoning      %s\n    Cache hit      %s\n", formatNumber(t.Total), formatNumber(t.Input), formatNumber(t.Cached), formatNumber(t.Input-t.Cached), formatNumber(t.Output), formatNumber(t.Reasoning), ratio)
}
