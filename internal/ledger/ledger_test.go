package ledger

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var epoch = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

func tokens(n int64) *Tokens {
	return &Tokens{Input: n * 8, Cached: n * 4, Output: n * 2, Reasoning: n, Total: n * 10}
}
func obs(session string, at time.Time, total, last int64) Observation {
	o := Observation{Session: Hash(session), At: at, Total: tokens(total), Last: tokens(last)}
	o.ID = EventID(o)
	return o
}
func dataset(source string, oo ...Observation) Dataset {
	return Dataset{Version: Version, Source: source, ExportedAt: epoch, Observations: oo}
}
func TestCumulativeAccounting(t *testing.T) {
	tests := []struct {
		name       string
		events     []Observation
		want       int64
		incomplete bool
	}{
		{"repeated snapshot", []Observation{obs("s", epoch, 10, 10), obs("s", epoch.Add(time.Minute), 10, 10), obs("s", epoch.Add(2*time.Minute), 15, 5)}, 150, false},
		{"missing baseline", []Observation{obs("s", epoch, 100, 5)}, 50, true},
		{"reset", []Observation{obs("s", epoch, 10, 10), obs("s", epoch.Add(time.Minute), 2, 2)}, 120, true},
		{"before midnight baseline", []Observation{obs("s", epoch.Add(-13*time.Hour), 10, 10), obs("s", epoch, 15, 5)}, 50, false},
		{"fork prefix", []Observation{obs("parent", epoch, 10, 10), obs("child", epoch, 10, 10), obs("child", epoch.Add(time.Minute), 12, 2)}, 120, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := Aggregate([]Dataset{dataset("local", tt.events...)}, epoch.Add(time.Hour))
			if r.Total.Total != tt.want || r.Incomplete != tt.incomplete {
				t.Fatalf("got total=%d incomplete=%t", r.Total.Total, r.Incomplete)
			}
			if r.Total.Input+r.Total.Output != r.Total.Total {
				t.Fatal("subset double count")
			}
		})
	}
}
func TestRepeatedImportsAndSourceAttribution(t *testing.T) {
	a := obs("s", epoch, 10, 10)
	b := obs("another", epoch, 3, 3)
	r := Aggregate([]Dataset{dataset("brat-girl", a), dataset("Workshop", a, b), dataset("Workshop", a, b)}, epoch.Add(time.Minute))
	if r.Total.Total != 130 || len(r.Sources) != 2 || !r.Shared {
		t.Fatalf("unexpected merged report: %+v", r)
	}
	if r.Sources[0].Tokens.Total != 130 || r.Sources[1].Tokens.Total != 0 {
		t.Fatal("shared events not attributed deterministically")
	}
}
func TestQuotaWindowsAndCredits(t *testing.T) {
	balance := "12.5"
	a := obs("s", epoch, 1, 1)
	a.LimitID = "codex"
	a.Windows = []Window{{10080, 20, epoch.Add(24 * time.Hour).Unix()}, {300, 40, epoch.Add(time.Hour).Unix()}}
	a.Credits = &Credits{Has: true, Balance: &balance}
	a.ID = EventID(a)
	r := Aggregate([]Dataset{dataset("a", a), dataset("b", a)}, epoch.Add(16*time.Minute))
	if len(r.Quotas) != 2 || r.Quotas[300].Window.Used != 40 || r.Quotas[10080].Window.Used != 20 || !r.Quotas[300].Stale || *r.Credits.Credits.Balance != "12.5" {
		t.Fatal("incorrect quota mapping or credits")
	}
	b := a
	b.Windows = []Window{{10080, 30, a.Windows[0].Reset}}
	b.ID = EventID(b)
	r = Aggregate([]Dataset{dataset("a", a), dataset("b", b)}, epoch)
	if !r.Conflict || !r.Quotas[10080].Conflict {
		t.Fatal("missing conflict")
	}
	a.Windows = []Window{{300, 40, epoch.Add(time.Hour).Unix()}}
	a.ID = EventID(a)
	r = Aggregate([]Dataset{dataset("a", a)}, epoch)
	if _, ok := r.Quotas[10080]; ok {
		t.Fatal("5-hour quota mislabeled weekly")
	}
}
func TestExportImportAndPrivacy(t *testing.T) {
	root := t.TempDir()
	d := dataset("brat-girl", obs("private-session", epoch, 10, 10))
	path, err := WriteExport(root, d)
	if err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatal("export is not private")
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), "private-session") || strings.Contains(string(raw), root) {
		t.Fatal("private identifier leaked")
	}
	imports := filepath.Join(root, "imports")
	os.MkdirAll(imports, 0700)
	os.WriteFile(filepath.Join(imports, "a.json"), raw, 0600)
	os.WriteFile(filepath.Join(imports, "copy.json"), raw, 0600)
	dd, err := ReadImports(root)
	if err != nil {
		t.Fatal(err)
	}
	if r := Aggregate(dd, epoch); r.Total.Total != 100 {
		t.Fatal("repeat imports inflated total")
	}
	for _, bad := range []string{strings.Replace(string(raw), `"version":1`, `"version":2`, 1), strings.Replace(string(raw), `"source_id"`, `"prompt"`, 1), string(raw) + `{}`, strings.Replace(string(raw), `"source_id":"brat-girl"`, `"source_id":"../private"`, 1)} {
		if _, err := ReadImport(strings.NewReader(bad)); err == nil {
			t.Fatal("accepted invalid format")
		}
	}
	d.Observations[0].Total.Input++
	if _, err := WriteExport(root, d); err == nil {
		t.Fatal("accepted mismatched event hash")
	}
}
func TestReaderAllowlistAndMissingInfo(t *testing.T) {
	root := t.TempDir()
	events := []any{
		map[string]any{"type": "session_meta", "payload": map[string]any{"id": "session-secret", "cwd": "/private/project", "base_instructions": "private text", "creator_account_id": "account-secret"}},
		map[string]any{"type": "response_item", "payload": map[string]any{"text": "do not export private text"}},
		map[string]any{"timestamp": epoch, "type": "event_msg", "payload": map[string]any{"type": "token_count", "info": map[string]any{"total_token_usage": tokens(2), "last_token_usage": tokens(2)}, "rate_limits": map[string]any{"limit_id": "codex", "primary": Window{300, 10, epoch.Add(time.Hour).Unix()}, "secondary": Window{10080, 20, epoch.Add(24 * time.Hour).Unix()}}}},
		map[string]any{"timestamp": epoch.Add(time.Minute), "type": "event_msg", "payload": map[string]any{"type": "token_count", "info": nil}},
	}
	f, err := os.Create(filepath.Join(root, "synthetic.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range events {
		json.NewEncoder(f).Encode(e)
	}
	f.Close()
	d, err := ReadLocal(root, "local")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Observations) != 2 || len(d.Observations[0].Windows) != 2 {
		t.Fatal("missing observations")
	}
	raw, _ := json.Marshal(d)
	for _, secret := range []string{"private", "session-secret", "account-secret", "base_instructions", "cwd"} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("reader leaked private metadata")
		}
	}
	if r := Aggregate([]Dataset{d}, epoch.Add(time.Hour)); r.Total.Total != 20 || !r.Incomplete {
		t.Fatal("null info not handled")
	}
	d, err = ReadLocal(filepath.Join(root, "missing"), "local")
	if err != nil || !d.Incomplete {
		t.Fatal("missing logs must be incomplete")
	}
}
func TestMissingLastAndConflictingAccounts(t *testing.T) {
	a := obs("s", epoch, 10, 1)
	a.Last = nil
	a.Account = Hash("a")
	a.LimitID = "codex"
	a.ID = EventID(a)
	b := obs("t", epoch, 1, 1)
	b.Account = Hash("b")
	b.LimitID = "codex"
	b.ID = EventID(b)
	r := Aggregate([]Dataset{dataset("a", a), dataset("b", b)}, epoch)
	if !r.Incomplete || !r.Conflict || r.Total.Total != 10 {
		t.Fatal("missing baseline/account conflict not detected")
	}
}

func TestInvalidLastDoesNotDiscardCumulative(t *testing.T) {
	root := t.TempDir()
	f, err := os.Create(filepath.Join(root, "synthetic.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	enc := json.NewEncoder(f)
	enc.Encode(map[string]any{"type": "session_meta", "payload": map[string]any{"id": "s"}})
	for i := int64(1); i <= 2; i++ {
		last := tokens(i)
		if i == 2 {
			last.Total++
		}
		enc.Encode(map[string]any{"type": "event_msg", "timestamp": epoch.Add(time.Duration(i) * time.Minute), "payload": map[string]any{"type": "token_count", "info": map[string]any{"total_token_usage": tokens(i), "last_token_usage": last}}})
	}
	f.Close()
	d, err := ReadLocal(root, "local")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Observations) != 2 || d.Observations[1].Last != nil || !d.Incomplete {
		t.Fatal("invalid last counters not isolated")
	}
	if r := Aggregate([]Dataset{d}, epoch.Add(time.Hour)); r.Total.Total != 20 {
		t.Fatal("lost valid cumulative delta")
	}
}
