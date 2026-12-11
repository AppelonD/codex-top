package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/dj/codex-top/internal/output"
	"github.com/dj/codex-top/internal/sessionmeta"
)

func runMetadata(home, dataHome, source, sinceArg, untilArg string, imports, ids []string, asJSON, export, contextOnly, watch bool) error {
	once := func() error {
		if watch {
			output.ClearScreen(os.Stdout)
		}
		return runMetadataOnce(home, dataHome, source, sinceArg, untilArg, imports, ids, asJSON, export, contextOnly)
	}
	if !watch {
		return once()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		if e := once(); e != nil {
			return e
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}
func runMetadataOnce(home, dataHome, source, sinceArg, untilArg string, imports, ids []string, asJSON, export, contextOnly bool) error {
	until := time.Now()
	since := time.Date(until.Year(), until.Month(), until.Day(), 0, 0, 0, 0, until.Location())
	var e error
	if sinceArg != "" {
		since, e = time.Parse(time.RFC3339Nano, sinceArg)
		if e != nil {
			return fmt.Errorf("invalid --since UTC/offset timestamp")
		}
	}
	if untilArg != "" {
		until, e = time.Parse(time.RFC3339Nano, untilArg)
		if e != nil {
			return fmt.Errorf("invalid --until UTC/offset timestamp")
		}
	}
	selected := map[string]bool{}
	for _, id := range ids {
		if !sessionmeta.ValidID(id) {
			return fmt.Errorf("invalid pseudonymous session ID")
		}
		selected[id] = true
	}
	if since.After(until) {
		return fmt.Errorf("since must not follow until")
	}
	local, e := sessionmeta.ReadSelected(filepath.Join(home, "sessions"), source, selected)
	if e != nil {
		return fmt.Errorf("cannot read local unified metadata")
	}
	data := []sessionmeta.Dataset{local}
	for _, path := range imports {
		f, e := os.Open(path)
		if e != nil {
			return fmt.Errorf("cannot open metadata import")
		}
		d, e := sessionmeta.Decode(f)
		f.Close()
		if e != nil {
			return e
		}
		data = append(data, d)
	}
	report, e := sessionmeta.Analyze(data, since, until, selected)
	if e != nil {
		return e
	}
	if export {
		path, e := sessionmeta.Write(dataHome, local)
		if e != nil {
			return e
		}
		fmt.Fprintln(os.Stderr, "Unified metadata exported:", path)
	}
	if asJSON {
		return json.NewEncoder(os.Stdout).Encode(report)
	}
	if contextOnly {
		output.PrintContextReport(os.Stdout, report)
		return nil
	}
	fmt.Println("Codex Top — unified session metadata (schema v2, opt-in)")
	fmt.Printf("Interval %s — %s\n", since.Format(time.RFC3339), until.Format(time.RFC3339))
	for _, s := range report.Sessions {
		// Old sessions with no observations in this interval remain available in the
		// dataset, but are not noise in the terminal view.
		if s.Responses == 0 && s.LegacyObservations == 0 && s.Turns == 0 {
			continue
		}
		fmt.Printf("\nSession %s (%s; %s)\n  Own tokens %d; inclusive %d; responses %d; turns %d\n", s.Session.ID[:12], s.Session.Role, s.Accounting, s.Own.Total, s.Inclusive.Total, s.Responses, s.Turns)
		fmt.Printf("  Input %d; cached %d; uncached %d; output %d; reasoning %d\n", s.Own.Input, s.Own.Cached, s.Own.Input-s.Own.Cached, s.Own.Output, s.Own.Reasoning)
		capacity := "unknown"
		if s.Capacity != nil {
			capacity = fmt.Sprint(*s.Capacity)
		}
		occupied := "unknown"
		if s.Occupied != nil {
			occupied = fmt.Sprint(*s.Occupied)
		}
		fmt.Printf("  Capacity %s; occupancy %s; compactions %d; history markers %d\n", capacity, occupied, s.Compactions, s.CompactionMarkers)
		fmt.Printf("  Tool calls %d; command items %d; explicit wait ms %s\n", s.ToolCalls, s.CommandItems, number(s.RequestedWaitMS))
		if len(s.Quality) > 0 {
			fmt.Println("  Quality:", s.Quality)
		}
	}
	fmt.Printf("\nTotal %d; agent %d; guardian %d; other %d; incomplete %t\n", report.Total.Total, report.Agent.Total, report.Guardian.Total, report.Other.Total, report.Incomplete)
	fmt.Println("Totals contain own usage once. Inclusive views, subsets and counter streams must not be added again.")
	return nil
}
func number(n *float64) string {
	if n == nil {
		return "unknown"
	}
	return fmt.Sprintf("%.3f", *n)
}
