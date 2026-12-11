package sessionmeta

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func contextRecord(s, window, model string, offset int, cap, occupied, input *int64) Record {
	r := rec(s, offset, "context")
	r.Provenance = "turn_context"
	r.Context = &Context{Window: ID("window", window), Model: model, Capacity: cap, Occupied: occupied, RequestInput: input}
	r.ID = RecordID(r)
	return r
}
func compactRecord(s, old, new string, offset int, marker bool, before, after *int64, duration *float64) Record {
	r := rec(s, offset, "compaction")
	r.Provenance = "compacted"
	if marker {
		r.Provenance = "compaction_marker"
	}
	r.Compaction = &Compaction{Window: ID("window", new), Previous: ID("window", old), Marker: marker, BeforeOccupied: before, AfterOccupied: after, DurationMS: duration}
	r.ID = RecordID(r)
	return r
}
func TestContextMonitoringDoesNotInventOccupancy(t *testing.T) {
	cap, input := int64(1000), int64(900)
	d := data([]Session{session("s", "", "agent")}, contextRecord("s", "old", "gpt-synthetic", 1, &cap, nil, &input))
	r := analyze(t, d)
	m := r.Contexts[0]
	if m.Capacity.Value != 1000 || m.RequestInput.Value != 900 || m.Occupied != nil || m.OccupancyPercent != nil {
		t.Fatal("request input used as occupancy")
	}
	occ := int64(400)
	d.Records = append(d.Records, contextRecord("s", "old", "gpt-synthetic", 2, &cap, &occ, nil))
	m = analyze(t, d).Contexts[0]
	if m.OccupancyPercent == nil || *m.OccupancyPercent != 40 {
		t.Fatal("explicit same-sample occupancy missing")
	}
	d.Records = append(d.Records, contextRecord("s", "old", "gpt-synthetic", 3, nil, nil, &input))
	m = analyze(t, d).Contexts[0]
	if m.Occupied != nil || m.OccupancyPercent != nil {
		t.Fatal("old occupancy treated as fresh for a later request")
	}
}
func TestContextCapacityModelAndWindowChanges(t *testing.T) {
	cap, occ := int64(1000), int64(400)
	d := data([]Session{session("s", "", "agent")}, contextRecord("s", "a", "gpt-one", 1, &cap, &occ, nil), contextRecord("s", "a", "gpt-two", 2, nil, nil, nil))
	m := analyze(t, d).Contexts[0]
	if m.Capacity != nil || m.Occupied != nil || m.OccupancyPercent != nil {
		t.Fatal("old model measurements carried forward")
	}
	d.Records = append(d.Records, contextRecord("s", "b", "gpt-two", 3, nil, nil, nil))
	m = analyze(t, d).Contexts[0]
	if m.Window != ID("window", "b") || len(m.Changes) != 1 || m.Capacity != nil {
		t.Fatal("unmeasured new window received old capacity")
	}
	// Independent samples cannot manufacture a utilization percentage.
	d.Records = append(d.Records, contextRecord("s", "b", "", 4, &cap, nil, nil), contextRecord("s", "b", "", 5, nil, &occ, nil))
	m = analyze(t, d).Contexts[0]
	if m.OccupancyPercent != nil {
		t.Fatal("unrelated capacity/occupancy samples combined")
	}
}
func TestCompactionHistoryWindowsAndRequestProxies(t *testing.T) {
	cap, beforeInput, afterInput := int64(1000), int64(800), int64(200)
	d := data([]Session{session("s", "", "agent")}, contextRecord("s", "a", "gpt-one", 1, &cap, nil, &beforeInput), compactRecord("s", "a", "b", 2, false, nil, nil, nil), contextRecord("s", "b", "gpt-one", 3, &cap, nil, &afterInput), compactRecord("s", "", "", 4, true, nil, nil, nil))
	m := analyze(t, d, d).Contexts[0]
	if len(m.History) != 2 || len(m.Changes) != 1 || m.History[0].Marker || !m.History[1].Marker {
		t.Fatal("marker or duplicate counted as actual compaction")
	}
	h := m.History[0]
	if h.BeforeOccupied != nil || h.AfterOccupied != nil || h.DurationMS != nil {
		t.Fatal("constructed compaction measurement")
	}
	if h.RequestBefore.Value != 800 || h.RequestAfter.Value != 200 {
		t.Fatal("lost adjacent request proxies")
	}
	if m.OccupancyPercent != nil {
		t.Fatal("proxy reduction misrepresented as occupancy")
	}
	before, after, duration := int64(600), int64(100), 42.0
	d.Records = append(d.Records, compactRecord("s", "b", "c", 5, false, &before, &after, &duration))
	m = analyze(t, d).Contexts[0]
	h = m.History[2]
	if *h.BeforeOccupied != 600 || *h.AfterOccupied != 100 || *h.DurationMS != 42 {
		t.Fatal("explicit measurements not retained")
	}
}
func TestCompactionReplayBaselineAndConflict(t *testing.T) {
	cap := int64(1000)
	first := compactRecord("s", "a", "b", 1, false, nil, nil, nil)
	replay := first
	replay.At = epoch.Add(3 * time.Second)
	replay.ID = RecordID(replay)
	d := data([]Session{session("s", "", "agent")}, contextRecord("s", "a", "", 0, &cap, nil, nil), first, replay)
	m := analyze(t, d).Contexts[0]
	if len(m.History) != 1 || len(m.Changes) != 1 {
		t.Fatal("replay counted twice")
	}
	r, e := Analyze([]Dataset{d}, epoch.Add(2*time.Second), epoch.Add(time.Hour), nil)
	if e != nil {
		t.Fatal(e)
	}
	if len(r.Contexts[0].History) != 0 || len(r.Contexts[0].Changes) != 0 {
		t.Fatal("replayed pre-interval event counted as new")
	}
	n := int64(100)
	replay.Compaction = &Compaction{Window: first.Compaction.Window, Previous: first.Compaction.Previous, BeforeOccupied: &n}
	replay.ID = RecordID(replay)
	d.Records = append(d.Records, replay)
	m = analyze(t, d).Contexts[0]
	if len(m.Quality) == 0 || m.History[0].BeforeOccupied != nil {
		t.Fatal("conflicting replay invented known value")
	}
}
func TestLegacyAndStaleContextUnknowns(t *testing.T) {
	d := data([]Session{session("s", "", "unknown")}, legacy("s", 2, 2, 1))
	m := analyze(t, d).Contexts[0]
	if m.Capacity != nil || m.Occupied != nil || m.RequestInput.Value != 16 || m.RequestInput.Window != "" || !m.Stale {
		t.Fatal("legacy counters invented context state")
	}
}

func TestWindowTransitionDedupAndIncompleteIdentities(t *testing.T) {
	cap, occ := int64(1000), int64(200)
	d := data([]Session{session("s", "", "agent")}, contextRecord("s", "a", "", 1, &cap, nil, nil), contextRecord("s", "b", "", 2, &cap, nil, nil), compactRecord("s", "a", "b", 2, false, nil, nil, nil))
	m := analyze(t, d).Contexts[0]
	if len(m.Changes) != 1 || m.Changes[0].Provenance != "compacted" {
		t.Fatal("same transition counted twice")
	}
	d.Records = append(d.Records, contextRecord("s", "", "", 3, &cap, &occ, nil))
	m = analyze(t, d).Contexts[0]
	if m.OccupancyPercent != nil || m.Occupied.Window != "" {
		t.Fatal("unknown measurement window borrowed a different identity")
	}
	zero := int64(0)
	d.Records = append(d.Records, contextRecord("s", "b", "", 4, &zero, &occ, nil))
	m = analyze(t, d).Contexts[0]
	if m.OccupancyPercent != nil {
		t.Fatal("division by zero capacity")
	}
}

func TestLocalCompactionLifecycleDoesNotBecomeEventDuration(t *testing.T) {
	start, end := epoch, epoch.Add(55*time.Second)
	d := data([]Session{session("s", "", "agent")}, compactRecord("s", "a", "b", 56, false, nil, nil, nil))
	d.LocalCompactions = []LocalCompactionSpan{{Item: ID("item", "compaction"), Session: ID("session", "s"), ObservedAt: epoch.Add(56 * time.Second), Started: &start, Ended: &end}}
	m := analyze(t, d, d).Contexts[0]
	if len(m.LocalSpans) != 1 || *m.LocalSpans[0].ObservedMS != 55000 {
		t.Fatal("native lifecycle duration unavailable or duplicated")
	}
	if len(m.History) != 1 || m.History[0].DurationMS != nil {
		t.Fatal("unlinked item span attached to a window compaction")
	}
	b, e := json.Marshal(d)
	if e != nil {
		t.Fatal(e)
	}
	if bytes.Contains(b, []byte("LocalCompactions")) || bytes.Contains(b, []byte("local_compaction_item_spans")) {
		t.Fatal("local-only measurements changed v2 schema")
	}
	decoded, e := Decode(bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	if len(analyze(t, decoded).Contexts[0].LocalSpans) != 0 {
		t.Fatal("invented lifecycle measurements after snapshot import")
	}
}
func TestReaderCapturesLifecycleWithoutPrivateContent(t *testing.T) {
	root := t.TempDir()
	f, e := os.Create(filepath.Join(root, "synthetic.jsonl"))
	if e != nil {
		t.Fatal(e)
	}
	enc := json.NewEncoder(f)
	enc.Encode(map[string]any{"timestamp": epoch, "type": "session_meta", "payload": map[string]any{"id": "PRIVATE_SESSION"}})
	enc.Encode(map[string]any{"timestamp": epoch.Add(time.Minute), "type": "event_msg", "payload": map[string]any{"type": "item_completed", "thread_id": "PRIVATE_SESSION", "turn_id": "PRIVATE_TURN", "started_at_ms": epoch.UnixMilli(), "completed_at_ms": epoch.Add(time.Minute).UnixMilli(), "item": map[string]any{"id": "PRIVATE_ITEM", "type": "ContextCompaction", "content": "PRIVATE_CONTENT"}}})
	f.Close()
	d, e := ReadLocal(root, "synthetic")
	if e != nil {
		t.Fatal(e)
	}
	if len(d.LocalCompactions) != 1 {
		t.Fatal("native ContextCompaction item lost")
	}
	r := analyze(t, d)
	if *r.Contexts[0].LocalSpans[0].ObservedMS != 60000 {
		t.Fatal("native lifecycle not measured")
	}
	b, _ := json.Marshal(r)
	if bytes.Contains(b, []byte("PRIVATE_")) {
		t.Fatal("private data in monitoring report")
	}
}
