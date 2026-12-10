package output

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/dj/codex-top/internal/ledger"
)

func TestReportPlainMetadata(t *testing.T) {
	var b bytes.Buffer
	r := ledger.Report{Incomplete: true, Total: ledger.Tokens{Input: 100, Cached: 80, Output: 10, Reasoning: 4, Total: 110}}
	PrintReport(&b, r, time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC))
	s := b.String()
	for _, want := range []string{"5-hour: unknown", "Weekly: unknown", "Credits balance: unknown", "INCOMPLETE", "Total          110", "Uncached input 20", "Cache hit      80.00%"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q", want)
		}
	}
	if strings.Contains(s, "\033[") {
		t.Fatal("redirected output has ANSI")
	}
}
