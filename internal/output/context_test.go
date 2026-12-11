package output

import (
	"strings"
	"testing"
	"time"

	"github.com/dj/codex-top/internal/sessionmeta"
)

func TestContextOutputUnknownsAndNarrowTerminal(t *testing.T) {
	at := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	r := sessionmeta.Report{Since: at, Until: at.Add(time.Hour), Contexts: []sessionmeta.ContextMonitor{{Session: sessionmeta.ID("session", "synthetic"), Role: "agent", Active: true, RequestInput: &sessionmeta.ContextMeasurement{Value: 900, ObservedAt: at, Provenance: "token_usage_record"}, History: []sessionmeta.CompactionHistory{{At: at, Provenance: "compacted"}}}}}
	plain := RenderContextReport(r, Options{})
	for _, want := range []string{"Capacity unknown", "Occupancy unknown", "Request input 900", "not occupancy", "before/after unknown / unknown", "duration ms unknown", "COMPACTED"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("missing %q", want)
		}
	}
	if strings.Contains(plain, "%") || strings.Contains(plain, "\033[") {
		t.Fatal("invented percentage or redirected ANSI")
	}
	boxed := RenderContextReport(r, Options{Box: true, Width: 24})
	for _, line := range strings.Split(strings.TrimSpace(boxed), "\n") {
		if len([]rune(line)) > 24 {
			t.Fatal("narrow output overflow")
		}
	}
	if strings.Contains(boxed, "\033[") {
		t.Fatal("NO_COLOR layout includes ANSI")
	}
	colored := RenderContextReport(r, Options{Box: true, Color: true, Width: 80})
	if !strings.Contains(colored, "\033[") {
		t.Fatal("theme-aware title color lost")
	}
}
