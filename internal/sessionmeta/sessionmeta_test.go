package sessionmeta

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dj/codex-top/internal/ledger"
)

var epoch = time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)

func tok(n int64) *ledger.Tokens {
	return &ledger.Tokens{Input: 8 * n, Cached: 4 * n, Output: 2 * n, Reasoning: n, Total: 10 * n}
}
func session(s, parent, role string) Session {
	return Session{ID: ID("session", s), Parent: ID("session", parent), Role: role}
}
func rec(s string, offset int, kind string) Record {
	return Record{Session: ID("session", s), At: epoch.Add(time.Duration(offset) * time.Second), Kind: kind}
}
func native(s, response, turn, root string, n int64, offset int) Record {
	r := rec(s, offset, "usage")
	r.Provenance = "token_usage_record"
	r.Response = ID("response", response)
	r.TurnID = ID("turn", turn)
	r.RootTurn = ID("turn", root)
	r.Usage = &Usage{Stream: "native", Request: tok(n)}
	r.ID = RecordID(r)
	return r
}
func legacy(s string, total, last int64, offset int) Record {
	r := rec(s, offset, "usage")
	r.Provenance = "token_count"
	r.Usage = &Usage{Stream: "legacy", Thread: tok(total), Request: tok(last)}
	r.ID = RecordID(r)
	return r
}
func data(ss []Session, rr ...Record) Dataset {
	return Dataset{Version: Version, Source: "synthetic", ExportedAt: epoch.Add(time.Hour), Sessions: ss, Records: rr}
}
func analyze(t *testing.T, dd ...Dataset) Report {
	t.Helper()
	r, e := Analyze(dd, epoch, epoch.Add(time.Hour), nil)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func byID(r Report, id string) SessionReport {
	for _, s := range r.Sessions {
		if s.Session.ID == ID("session", id) {
			return s
		}
	}
	return SessionReport{}
}
func TestNativeLegacyHierarchyAndCopies(t *testing.T) {
	root := session("root", "", "agent")
	child := session("guardian", "root", "guardian")
	d := data([]Session{root, child}, native("root", "one", "rootturn", "rootturn", 2, 1), native("root", "two", "rootturn", "rootturn", 3, 2), native("guardian", "three", "childturn", "rootturn", 1, 2), legacy("root", 100, 100, -1), legacy("root", 102, 2, 1), legacy("root", 105, 3, 2), legacy("guardian", 1, 1, 2))
	copyData := d
	copyData.Source = "copy-host"
	r := analyze(t, d, copyData, d)
	if r.Total.Total != 60 || r.Agent.Total != 50 || r.Guardian.Total != 10 {
		t.Fatalf("double count: %+v", r.Total)
	}
	s := byID(r, "root")
	if s.Own.Total != 50 || s.Inclusive.Total != 60 || s.Responses != 2 {
		t.Fatal("wrong hierarchy")
	}
	for _, turn := range r.Turns {
		if turn.ID == ID("turn", "rootturn") && turn.Inclusive.Total != 60 {
			t.Fatal("root turn does not include reviews")
		}
	}
	if r.Incomplete {
		t.Fatalf("unexpected quality: %+v", r)
	}
	// A copied response in another session is still one response, not a second
	// native contribution or a fallback legacy contribution.
	clone := native("fork", "one", "forkturn", "forkturn", 2, 1)
	d.Sessions = append(d.Sessions, session("fork", "root", "child"))
	d.Records = append(d.Records, clone, legacy("fork", 2, 2, 1))
	r = analyze(t, d)
	if r.Total.Total != 60 || !r.Incomplete {
		t.Fatal("fork response counted twice or ambiguity hidden")
	}
}
func TestV1UpgradeAndRoundTrip(t *testing.T) {
	o := ledger.Observation{Session: ID("session", "root"), At: epoch, Total: tok(2), Last: tok(2)}
	o.ID = ledger.EventID(o)
	old := ledger.Dataset{Version: 1, Source: "synthetic", ExportedAt: epoch, Observations: []ledger.Observation{o}}
	b, _ := json.Marshal(old)
	d, e := Decode(bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	r := analyze(t, d)
	if r.Total.Total != 20 || r.Sessions[0].Accounting != "legacy_fallback" || r.Sessions[0].Capacity != nil {
		t.Fatal("invented native or context data")
	}
	nd := data([]Session{session("root", "", "agent")}, native("root", "response", "turn", "turn", 2, 0))
	r = analyze(t, nd, d)
	if r.Total.Total != 20 || r.Sessions[0].Accounting != "native" {
		t.Fatal("v1 migration duplicates native usage")
	}
	b, _ = json.Marshal(nd)
	decoded, e := Decode(bytes.NewReader(b))
	if e != nil || len(decoded.Records) != 1 {
		t.Fatal("v2 round trip failed", e)
	}
	for _, bad := range []string{string(b) + `{}`, strings.Replace(string(b), `"version":2`, `"version":99`, 1), strings.Replace(string(b), `"records":`, `"prompt":`, 1)} {
		if _, e := Decode(strings.NewReader(bad)); e == nil {
			t.Fatal("accepted bad transport")
		}
	}
}
func TestCounterResetsMissingBaselinesAndConflicts(t *testing.T) {
	ss := []Session{session("s", "", "agent")}
	r := analyze(t, data(ss, legacy("s", 100, 100, -1), legacy("s", 105, 5, 1), legacy("s", 2, 2, 2)))
	if r.Total.Total != 70 || !r.Incomplete {
		t.Fatal("reset not handled conservatively")
	}
	r = analyze(t, data(ss, legacy("s", 100, 2, 1)))
	if r.Total.Total != 20 || !r.Incomplete {
		t.Fatal("missing baseline invented history")
	}
	d := data(ss, native("s", "same", "t", "t", 2, 1), native("s", "same", "t", "t", 3, 2), legacy("s", 3, 3, 2))
	r = analyze(t, d)
	if r.Total.Total != 0 || !r.Incomplete {
		t.Fatal("conflicting response counted as known usage")
	}
	r = analyze(t, data(ss, native("s", "one", "t", "t", 2, 1), legacy("s", 2, 2, 1), legacy("s", 5, 3, 2)))
	if r.Total.Total != 20 || !r.Incomplete {
		t.Fatal("partial native coverage silently supplemented/double-counted")
	}
	// Legacy fork prefixes have no response IDs; identical timestamp/counters
	// are still counted once across fallback sessions.
	r = analyze(t, data([]Session{session("a", "", "unknown"), session("b", "a", "unknown")}, legacy("a", 2, 2, 1), legacy("b", 2, 2, 1)))
	if r.Total.Total != 20 {
		t.Fatal("legacy fork prefix duplicated")
	}
}
func TestSpansContextsMarkersAndUnknowns(t *testing.T) {
	ss := []Session{session("s", "", "agent")}
	d := data(ss, native("s", "one", "turn", "turn", 1, 1))
	start, end, overlapEnd := epoch, epoch.Add(5*time.Second), epoch.Add(7*time.Second)
	wait := 5000.0
	cmd := 100.0
	cap := int64(10000)
	sleep := rec("s", 5, "span")
	sleep.Provenance = "tool_pair"
	sleep.Span = &Span{Call: ID("call", "sleep"), Tool: "sleep", Started: &start, Ended: &end, RequestedWaitMS: &wait, Status: "completed"}
	sleep.ID = RecordID(sleep)
	open := sleep
	open.At = epoch
	open.Span = &Span{Call: sleep.Span.Call, Tool: "sleep", Started: &start, RequestedWaitMS: &wait, Status: "running"}
	open.ID = RecordID(open)
	exec := rec("s", 7, "span")
	exec.Provenance = "tool_pair"
	exec.Span = &Span{Call: ID("call", "exec"), Tool: "exec", Started: &end, Ended: &overlapEnd, Status: "completed"}
	exec.ID = RecordID(exec)
	item := rec("s", 7, "span")
	item.Provenance = "item_completed"
	item.Span = &Span{Item: ID("item", "cmd"), Tool: "command_execution", NativeDurationMS: &cmd, Status: "completed"}
	item.ID = RecordID(item)
	ctx := rec("s", 1, "context")
	ctx.Provenance = "turn_context"
	ctx.Context = &Context{Capacity: &cap}
	ctx.ID = RecordID(ctx)
	marker := rec("s", 2, "compaction")
	marker.Provenance = "compaction_marker"
	marker.Compaction = &Compaction{Marker: true}
	marker.ID = RecordID(marker)
	actual := rec("s", 3, "compaction")
	actual.Provenance = "compacted"
	actual.Compaction = &Compaction{Window: ID("window", "new"), Previous: ID("window", "old")}
	actual.ID = RecordID(actual)
	d.Records = append(d.Records, open, sleep, exec, item, ctx, marker, actual)
	r := analyze(t, d, d)
	s := r.Sessions[0]
	if s.Occupied != nil || s.Capacity == nil || *s.Capacity != 10000 || s.Compactions != 1 || s.CompactionMarkers != 1 {
		t.Fatal("invented occupancy or marker counted as compaction")
	}
	if s.ToolCalls != 2 || *s.RequestedWaitMS != 5000 || *s.ObservedWaitMS != 5000 || *s.ToolUnionMS != 7000 || *s.NativeCommandMS != 100 {
		t.Fatal("span duration or duplicate aggregation incorrect")
	}
}
func TestMissingParentCycleAndEmptyRequests(t *testing.T) {
	r := analyze(t, data([]Session{session("s", "missing", "child")}, native("s", "r", "t", "t", 1, 1)))
	if !r.Incomplete || r.Sessions[0].Root != "" {
		t.Fatal("missing parent invented")
	}
	d := data([]Session{session("a", "b", "child"), session("b", "a", "child")}, native("a", "r", "t", "t", 1, 1))
	r = analyze(t, d)
	if !r.Incomplete {
		t.Fatal("parent cycle hidden")
	}
	noResponse := native("s", "", "", "", 1, 1)
	noResponse.Quality = []string{"missing_response", "missing_turn"}
	noResponse.ID = RecordID(noResponse)
	r = analyze(t, data([]Session{session("s", "", "unknown")}, noResponse))
	if r.Total.Total != 0 || !r.Incomplete {
		t.Fatal("request without ID treated as exact")
	}
}
func TestReaderPrivacyAndAtomicShadowExport(t *testing.T) {
	root := t.TempDir()
	logs := filepath.Join(root, "sessions")
	os.MkdirAll(logs, 0700)
	file, e := os.Create(filepath.Join(logs, "synthetic.jsonl"))
	if e != nil {
		t.Fatal(e)
	}
	enc := json.NewEncoder(file)
	emit := func(typ string, p any, seconds int) {
		enc.Encode(map[string]any{"timestamp": epoch.Add(time.Duration(seconds) * time.Second), "type": typ, "payload": p})
	}
	emit("session_meta", map[string]any{"id": "PRIVATE_SESSION", "creator_account_id": "PRIVATE_ACCOUNT", "cwd": "/PRIVATE_PROJECT", "base_instructions": "PRIVATE_PROMPT", "context_window": map[string]any{"window_id": "PRIVATE_WINDOW"}}, 0)
	emit("event_msg", map[string]any{"type": "task_started", "turn_id": "PRIVATE_TURN", "root_turn_id": "PRIVATE_TURN", "model_context_window": 1000, "turn_attribution": map[string]any{"turn_trigger": "guardian_review", "parent_turn_id": "PRIVATE_PARENT"}}, 0)
	emit("turn_context", map[string]any{"turn_id": "PRIVATE_TURN", "model": "gpt-synthetic", "cwd": "PRIVATE_PROJECT", "summary": "PRIVATE_TEXT"}, 0)
	emit("token_usage_record", map[string]any{"response_id": "PRIVATE_RESPONSE", "turn_id": "PRIVATE_TURN", "usage": tok(2), "thread_token_usage": tok(999)}, 1)
	emit("event_msg", map[string]any{"type": "token_count", "info": map[string]any{"last_token_usage": tok(2), "total_token_usage": tok(2), "model_context_window": 1000}}, 1)
	emit("response_item", map[string]any{"type": "function_call", "name": "sleep", "call_id": "PRIVATE_CALL", "arguments": `{"duration_ms":5000,"cmd":"PRIVATE_COMMAND"}`}, 2)
	emit("response_item", map[string]any{"type": "function_call_output", "call_id": "PRIVATE_CALL", "output": "PRIVATE_TERMINAL"}, 7)
	emit("response_item", map[string]any{"type": "message", "content": "PRIVATE_ANSWER"}, 7)
	emit("response_item", map[string]any{"type": "compaction", "encrypted_content": "PRIVATE_ENCRYPTED"}, 7)
	emit("compacted", map[string]any{"window_id": "PRIVATE_WINDOW2", "previous_window_id": "PRIVATE_WINDOW", "message": "PRIVATE_SUMMARY", "replacement_history": []string{"PRIVATE_HISTORY"}}, 8)
	file.Close()
	d, e := ReadLocal(logs, "synthetic")
	if e != nil {
		t.Fatal(e)
	}
	if e = d.Validate(); e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(d)
	if strings.Contains(string(b), "PRIVATE_") {
		t.Fatal("private payload escaped allowlist")
	}
	r := analyze(t, d)
	if r.Sessions[0].RequestedWaitMS == nil || *r.Sessions[0].RequestedWaitMS != 5000 || r.Sessions[0].ToolCalls != 1 {
		t.Fatal("function call/wait lost during filtering")
	}
	if r.Guardian.Total != 20 || r.Sessions[0].Compactions != 1 || r.Sessions[0].CompactionMarkers != 1 || r.Sessions[0].Occupied != nil {
		t.Fatalf("reader lost metadata: %+v", r)
	}
	active := filepath.Join(root, "exports", "synthetic.json")
	os.MkdirAll(filepath.Dir(active), 0700)
	os.WriteFile(active, []byte("active v1 sentinel"), 0600)
	path, e := Write(root, d)
	if e != nil {
		t.Fatal(e)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatal("export is not private")
	}
	unchanged, _ := os.ReadFile(active)
	if string(unchanged) != "active v1 sentinel" {
		t.Fatal("changed active sync")
	}
	selected, e := ReadSelected(logs, "synthetic", map[string]bool{ID("session", "other"): true})
	if e != nil || len(selected.Sessions) != 0 {
		t.Fatal("selection ignored")
	}
}

func TestUnknownCountersAndStrictPrivacySchema(t *testing.T) {
	d := data([]Session{session("s", "", "agent")}, native("s", "r", "t", "t", 1, 1))
	b, _ := json.Marshal(d)
	// Missing is not zero, and unknown content cannot enter a nested usage object.
	for _, bad := range []string{strings.Replace(string(b), `"reasoning_output_tokens":1,`, "", 1), strings.Replace(string(b), `"request":{`, `"request":{"command":"private",`, 1)} {
		if _, e := Decode(strings.NewReader(bad)); e == nil {
			t.Fatal("accepted missing counter or private nested field")
		}
	}
	d.Records[0].Usage.Request = nil
	d.Records[0].Quality = []string{"invalid_tokens"}
	d.Records[0].ID = RecordID(d.Records[0])
	r := analyze(t, d)
	if !r.Incomplete || r.Total.Total != 0 {
		t.Fatal("unknown request became a known zero")
	}
}
func TestShadowRetentionAndSymlinkProtection(t *testing.T) {
	root := t.TempDir()
	a := data([]Session{session("s", "", "agent")}, native("s", "a", "t", "t", 1, 1))
	b := data(a.Sessions, native("s", "b", "t", "t", 2, 2))
	path, e := Write(root, a)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Write(root, b); e != nil {
		t.Fatal(e)
	}
	f, _ := os.Open(path)
	merged, e := Decode(f)
	f.Close()
	if e != nil || len(merged.Records) != 2 {
		t.Fatal("shadow export lost previous data")
	}
	copyMerged, e := Merge(b, a)
	if e != nil || len(copyMerged.Records) != 2 {
		t.Fatal("out-of-order merge failed")
	}
	badroot := t.TempDir()
	active := filepath.Join(badroot, "active")
	os.MkdirAll(active, 0700)
	os.Symlink(active, filepath.Join(badroot, "metadata-v2"))
	if _, e = Write(badroot, a); e == nil {
		t.Fatal("followed shadow symlink into active data")
	}
}

func TestLegacyOnlyCopyOfNativePrefix(t *testing.T) {
	ss := []Session{session("root", "", "agent"), session("copy", "root", "unknown")}
	d := data(ss, native("root", "r", "t", "t", 2, 1), legacy("root", 2, 2, 1), legacy("copy", 2, 2, 1))
	if r := analyze(t, d); r.Total.Total != 20 || !r.Incomplete {
		t.Fatal("legacy-only copied prefix duplicated native usage")
	}
}

func TestNativeThreadIdentityOutranksCopiedLog(t *testing.T) {
	root := t.TempDir()
	f, e := os.Create(filepath.Join(root, "copy.jsonl"))
	if e != nil {
		t.Fatal(e)
	}
	enc := json.NewEncoder(f)
	enc.Encode(map[string]any{"timestamp": epoch, "type": "session_meta", "payload": map[string]any{"id": "copy", "parent_thread_id": "original"}})
	enc.Encode(map[string]any{"timestamp": epoch, "type": "token_usage_record", "payload": map[string]any{"thread_id": "original", "response_id": "r", "turn_id": "t", "usage": tok(2)}})
	f.Close()
	d, e := ReadLocal(root, "synthetic")
	if e != nil {
		t.Fatal(e)
	}
	for _, r := range d.Records {
		if r.Kind == "usage" && r.Session != ID("session", "original") {
			t.Fatal("native usage attributed to copied logfile instead of native thread")
		}
	}
	r := analyze(t, d)
	if r.Total.Total != 20 || !r.Incomplete {
		t.Fatal("copied native attribution or unknown role hidden")
	}
}

func TestLegacyEqualTimestampCannotCreateResetCharges(t *testing.T) {
	d := data([]Session{session("s", "", "unknown")}, legacy("s", 100, 100, -1), legacy("s", 105, 5, 1), legacy("s", 106, 1, 1))
	r := analyze(t, d)
	if !r.Incomplete || r.Total.Total > 60 || r.Total.Total < 50 {
		t.Fatalf("timestamp tie invented additional reset spend: %+v", r.Total)
	}
}
