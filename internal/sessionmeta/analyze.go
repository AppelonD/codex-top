package sessionmeta

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/dj/codex-top/internal/ledger"
)

type SessionReport struct {
	Session            Session       `json:"session"`
	Sources            []string      `json:"observed_by"`
	Root               string        `json:"root_session,omitempty"`
	Own                ledger.Tokens `json:"own_tokens"`
	Inclusive          ledger.Tokens `json:"inclusive_tokens"`
	Accounting         string        `json:"accounting"`
	Responses          int           `json:"native_responses"`
	LegacyObservations int           `json:"legacy_observations"`
	Turns              int           `json:"turns"`
	Quality            []string      `json:"quality,omitempty"`
	Capacity           *int64        `json:"latest_capacity,omitempty"`
	Occupied           *int64        `json:"latest_occupied,omitempty"`
	Compactions        int           `json:"compacted_events"`
	CompactionMarkers  int           `json:"compaction_markers"`
	ToolCalls          int           `json:"tool_calls"`
	CommandItems       int           `json:"command_items"`
	NativeCommandMS    *float64      `json:"native_command_ms,omitempty"`
	RequestedWaitMS    *float64      `json:"requested_wait_ms,omitempty"`
	ObservedWaitMS     *float64      `json:"observed_wait_ms,omitempty"`
	ToolUnionMS        *float64      `json:"tool_union_ms,omitempty"`
}
type TurnReport struct {
	ID         string        `json:"id"`
	Session    string        `json:"session"`
	Root       string        `json:"root,omitempty"`
	Parent     string        `json:"parent,omitempty"`
	Own        ledger.Tokens `json:"own_tokens"`
	Inclusive  ledger.Tokens `json:"inclusive_tokens"`
	Started    *time.Time    `json:"started,omitempty"`
	Ended      *time.Time    `json:"ended,omitempty"`
	DurationMS *float64      `json:"duration_ms,omitempty"`
	TTFTMS     *float64      `json:"ttft_ms,omitempty"`
}
type Report struct {
	Since      time.Time        `json:"since"`
	Until      time.Time        `json:"until"`
	Total      ledger.Tokens    `json:"total"`
	Agent      ledger.Tokens    `json:"agent"`
	Guardian   ledger.Tokens    `json:"guardian"`
	Other      ledger.Tokens    `json:"other"`
	Incomplete bool             `json:"incomplete"`
	Quality    []string         `json:"quality,omitempty"`
	Sessions   []SessionReport  `json:"sessions"`
	Turns      []TurnReport     `json:"turns"`
	Contexts   []ContextMonitor `json:"context_monitoring"`
}

func note(q *[]string, s string) {
	for _, v := range *q {
		if v == s {
			return
		}
	}
	*q = append(*q, s)
}
func addNumber(p **float64, n float64) {
	if *p == nil {
		v := 0.0
		*p = &v
	}
	**p += n
}
func legacyTotals(rr []Record, since, until time.Time) (ledger.Tokens, bool, int, map[string]ledger.Tokens) {
	sort.Slice(rr, func(i, j int) bool {
		if !rr[i].At.Equal(rr[j].At) {
			return rr[i].At.Before(rr[j].At)
		}
		return rr[i].ID < rr[j].ID
	})
	var prev *ledger.Tokens
	var prevAt time.Time
	total := ledger.Tokens{}
	incomplete := false
	n := 0
	seen := map[string]bool{}
	contributions := map[string]ledger.Tokens{}
	for _, r := range rr {
		if r.At.After(until) {
			continue
		}
		u := r.Usage
		b, _ := json.Marshal(struct {
			At              time.Time
			Request, Thread *ledger.Tokens
		}{r.At, u.Request, u.Thread})
		key := string(b)
		if seen[key] {
			continue
		}
		seen[key] = true
		today := !r.At.Before(since)
		if today {
			n++
		}
		if u.Thread == nil {
			if today {
				incomplete = true
			}
			continue
		}
		t := *u.Thread
		delta := ledger.Tokens{}
		uncertain := false
		if prev == nil {
			if u.Request != nil {
				delta = *u.Request
				uncertain = delta != t
			} else {
				uncertain = true
			}
		} else if r.At.Equal(prevAt) && t != *prev {
			// Legacy events have no response ID/order within an equal timestamp.
			// Do not turn a sort tie into a reset and charge the same work again.
			uncertain = true
			if t.Total < prev.Total {
				t = *prev
			}
		} else if t != *prev {
			delta = t.Sub(*prev)
			if !delta.Valid() {
				uncertain = true
				delta = ledger.Tokens{}
				if u.Request != nil {
					delta = *u.Request
				}
			}
		}
		copyTotal := t
		prev = &copyTotal
		prevAt = r.At
		if today {
			total = total.Add(delta)
			contributions[key] = delta
			incomplete = incomplete || uncertain
		}
	}
	return total, incomplete, n, contributions
}

// Analyze never adds legacy counters to native usage. Native response IDs are
// global deduplication keys, even when the same snapshot is copied across hosts.
// Legacy-only sessions use their own cumulative stream and report missing baselines.
func Analyze(data []Dataset, since, until time.Time, selected map[string]bool) (Report, error) {
	out := Report{Since: since.UTC(), Until: until.UTC()}
	if since.After(until) {
		return out, fmt.Errorf("since must not follow until")
	}
	sessions := map[string]*SessionReport{}
	sources := map[string]map[string]bool{}
	events := map[string]Record{}
	turns := map[string]*TurnReport{}
	get := func(s Session) *SessionReport {
		v := sessions[s.ID]
		if v == nil {
			v = &SessionReport{Session: s}
			sessions[s.ID] = v
			sources[s.ID] = map[string]bool{}
		} else {
			if v.Session.Role == "unknown" {
				v.Session.Role = s.Role
			} else if s.Role != "unknown" && v.Session.Role != s.Role {
				note(&v.Quality, "session_role_conflict")
			}
			if v.Session.Parent == "" {
				v.Session.Parent = s.Parent
			} else if s.Parent != "" && v.Session.Parent != s.Parent {
				note(&v.Quality, "session_parent_conflict")
			}
		}
		return v
	}
	var localCompactions []LocalCompactionSpan
	for _, d := range data {
		if e := d.Validate(); e != nil {
			return out, e
		}
		if d.Incomplete {
			out.Incomplete = true
			note(&out.Quality, "input_coverage_incomplete")
		}
		for _, s := range d.Sessions {
			if len(selected) > 0 && !selected[s.ID] {
				continue
			}
			get(s)
			sources[s.ID][d.Source] = true
		}
		localCompactions = append(localCompactions, d.LocalCompactions...)
		for _, r := range d.Records {
			if sessions[r.Session] == nil {
				continue
			}
			events[r.ID] = r
		}
	}
	records := make([]Record, 0, len(events))
	for _, r := range events {
		records = append(records, r)
	}
	sort.Slice(records, func(i, j int) bool {
		if !records[i].At.Equal(records[j].At) {
			return records[i].At.Before(records[j].At)
		}
		return records[i].ID < records[j].ID
	})
	native := map[string]Record{}
	conflicts := map[string]bool{}
	legacy := map[string][]Record{}
	spans := map[string]Record{}
	contextTime := map[string]time.Time{}
	active := map[string]bool{}
	inRange := func(t time.Time) bool { return !t.Before(since) && !t.After(until) }
	for _, r := range records {
		if r.At.After(until) {
			continue
		}
		s := sessions[r.Session]
		if s == nil {
			continue
		}
		if r.Kind == "usage" && r.Usage.Stream == "legacy" {
			legacy[r.Session] = append(legacy[r.Session], r)
		}
		if r.Kind == "context" && !r.At.After(until) {
			if r.Context.Capacity != nil && !r.At.Before(contextTime[r.Session]) {
				s.Capacity = r.Context.Capacity
				s.Occupied = r.Context.Occupied
				contextTime[r.Session] = r.At
			}
		}
		if !inRange(r.At) {
			continue
		}
		active[r.Session] = true
		for _, q := range r.Quality {
			if q != "unknown_occupancy" && q != "missing_attribution" {
				note(&s.Quality, q)
			}
		}
		switch r.Kind {
		case "usage":
			if r.Usage.Stream != "native" {
				continue
			}
			if r.Response == "" || r.Usage.Request == nil {
				note(&s.Quality, "unusable_native_request")
				continue
			}
			s.Accounting = "native"
			if old, ok := native[r.Response]; ok {
				if *old.Usage.Request != *r.Usage.Request {
					conflicts[r.Response] = true
					note(&s.Quality, "response_usage_conflict")
					note(&sessions[old.Session].Quality, "response_usage_conflict")
				}
				if old.Session != r.Session {
					note(&s.Quality, "shared_response_attribution")
					note(&sessions[old.Session].Quality, "shared_response_attribution")
				}
			} else {
				native[r.Response] = r
			}
		case "turn":
			if r.TurnID == "" {
				note(&s.Quality, "missing_turn")
				continue
			}
			t := turns[r.TurnID]
			if t == nil {
				t = &TurnReport{ID: r.TurnID, Session: r.Session}
				turns[r.TurnID] = t
			}
			if r.RootTurn != "" {
				t.Root = r.RootTurn
			}
			if r.ParentTurn != "" {
				t.Parent = r.ParentTurn
			}
			if r.Turn.Started != nil {
				t.Started = r.Turn.Started
			}
			if r.Turn.Ended != nil {
				t.Ended = r.Turn.Ended
			}
			if r.Turn.DurationMS != nil {
				t.DurationMS = r.Turn.DurationMS
			}
			if r.Turn.TTFTMS != nil {
				t.TTFTMS = r.Turn.TTFTMS
			}
		case "compaction":
			if r.Compaction.Marker {
				s.CompactionMarkers++
			} else {
				s.Compactions++
			}
		case "span":
			id := r.Span.Call
			if id == "" {
				id = r.Span.Item
			}
			if id == "" {
				id = r.ID
			}
			key := r.Session + ":" + r.Provenance + ":" + id
			old, ok := spans[key]
			if !ok || old.Span.Ended == nil && r.Span.Ended != nil {
				spans[key] = r
			}
		}
	}
	// Requests emitted twice are never billed twice. Conflicting responses are
	// excluded from known totals rather than selecting an arbitrary token value.
	for id, r := range native {
		if conflicts[id] {
			continue
		}
		s := sessions[r.Session]
		s.Accounting = "native"
		s.Responses++
		s.Own = s.Own.Add(*r.Usage.Request)
		if r.TurnID != "" {
			t := turns[r.TurnID]
			if t == nil {
				t = &TurnReport{ID: r.TurnID, Session: r.Session, Root: r.RootTurn, Parent: r.ParentTurn}
				turns[r.TurnID] = t
			}
			t.Own = t.Own.Add(*r.Usage.Request)
		} else {
			note(&s.Quality, "missing_turn")
		}
	}
	legacySeen := map[string]bool{}
	fallbackIDs := make([]string, 0, len(sessions))
	for id := range sessions {
		fallbackIDs = append(fallbackIDs, id)
	}
	sort.Strings(fallbackIDs)
	// Native sessions' matching legacy facts also identify copied legacy-only
	// fork prefixes. Exclude those prefixes from fallback, never add both views.
	for _, id := range fallbackIDs {
		if sessions[id].Accounting == "native" {
			_, _, _, cc := legacyTotals(legacy[id], since, until)
			for key := range cc {
				legacySeen[key] = true
			}
		}
	}
	for _, id := range fallbackIDs {
		s := sessions[id]
		old, partial, n, contributions := legacyTotals(legacy[id], since, until)
		s.LegacyObservations = n
		if s.Accounting == "native" {
			if s.Session.Role == "unknown" {
				note(&s.Quality, "unknown_session_role")
			}
			if n > 0 && old != s.Own {
				note(&s.Quality, "native_legacy_disagree_or_boundary")
			}
		} else if n > 0 {
			s.Accounting = "legacy_fallback"
			for key, delta := range contributions {
				if !legacySeen[key] {
					s.Own = s.Own.Add(delta)
					legacySeen[key] = true
				} else {
					note(&s.Quality, "shared_legacy_attribution")
				}
			}
			if partial {
				note(&s.Quality, "legacy_baseline_or_reset")
			}
			note(&s.Quality, "legacy_structure_unavailable")
		} else if active[id] {
			s.Accounting = "unavailable"
			note(&s.Quality, "no_usage_in_interval")
		} else {
			s.Accounting = "no_observed_usage"
		}
	}
	// Native families with no usable request must not be silently relabelled exact.
	for id := range conflicts {
		r := native[id]
		note(&sessions[r.Session].Quality, "response_usage_conflict")
	}
	toolIntervals := map[string][][2]time.Time{}
	for _, r := range spans {
		s := sessions[r.Session]
		p := r.Span
		if r.Provenance == "tool_pair" {
			s.ToolCalls++
			if p.RequestedWaitMS != nil {
				addNumber(&s.RequestedWaitMS, *p.RequestedWaitMS)
			}
			if p.Started != nil && p.Ended != nil && !p.Ended.Before(*p.Started) {
				toolIntervals[r.Session] = append(toolIntervals[r.Session], [2]time.Time{*p.Started, *p.Ended})
				if p.Tool == "sleep" {
					addNumber(&s.ObservedWaitMS, p.Ended.Sub(*p.Started).Seconds()*1000)
				}
			}
		}
		if p.Tool == "command_execution" {
			s.CommandItems++
			if p.NativeDurationMS != nil {
				addNumber(&s.NativeCommandMS, *p.NativeDurationMS)
			}
		}
	}
	for id, intervals := range toolIntervals {
		sort.Slice(intervals, func(i, j int) bool { return intervals[i][0].Before(intervals[j][0]) })
		var end time.Time
		sum := 0.0
		for _, p := range intervals {
			x := p[0]
			if end.After(x) {
				x = end
			}
			if p[1].After(x) {
				sum += p[1].Sub(x).Seconds() * 1000
			}
			if p[1].After(end) {
				end = p[1]
			}
		}
		sessions[id].ToolUnionMS = &sum
	}
	// Resolve parent chains only with actual metadata; missing parents and cycles
	// remain explicit. Inclusive values are views and must not be summed again.
	for id, s := range sessions {
		s.Inclusive = s.Own
		seen := map[string]bool{id: true}
		parent := s.Session.Parent
		root := id
		for parent != "" {
			p := sessions[parent]
			if p == nil {
				note(&s.Quality, "missing_parent")
				root = ""
				break
			}
			if seen[parent] {
				note(&s.Quality, "parent_cycle")
				root = ""
				break
			}
			seen[parent] = true
			root = parent
			parent = p.Session.Parent
		}
		s.Root = root
	}
	for id, s := range sessions {
		seen := map[string]bool{id: true}
		parent := s.Session.Parent
		for parent != "" {
			p := sessions[parent]
			if p == nil || seen[parent] {
				break
			}
			seen[parent] = true
			p.Inclusive = p.Inclusive.Add(s.Own)
			parent = p.Session.Parent
		}
	}
	for _, t := range turns {
		t.Inclusive = t.Own
		sessions[t.Session].Turns++
	}
	for _, r := range native {
		if conflicts[r.Response] || r.Usage.Request == nil {
			continue
		}
		seen := map[string]bool{r.TurnID: true}
		parent := r.ParentTurn
		if own := turns[r.TurnID]; own != nil && parent == "" {
			parent = own.Parent
		}
		for parent != "" {
			t := turns[parent]
			if t == nil {
				break
			}
			if seen[parent] {
				note(&sessions[r.Session].Quality, "turn_parent_cycle")
				break
			}
			seen[parent] = true
			t.Inclusive = t.Inclusive.Add(*r.Usage.Request)
			parent = t.Parent
		}
		if r.RootTurn != "" && !seen[r.RootTurn] {
			if t := turns[r.RootTurn]; t != nil {
				t.Inclusive = t.Inclusive.Add(*r.Usage.Request)
			}
		}
	}
	ids := make([]string, 0, len(sessions))
	for id := range sessions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		s := sessions[id]
		for source := range sources[id] {
			s.Sources = append(s.Sources, source)
		}
		sort.Strings(s.Sources)
		sort.Strings(s.Quality)
		if len(s.Quality) > 0 {
			out.Incomplete = true
		}
		out.Total = out.Total.Add(s.Own)
		switch s.Session.Role {
		case "agent":
			out.Agent = out.Agent.Add(s.Own)
		case "guardian":
			out.Guardian = out.Guardian.Add(s.Own)
		default:
			out.Other = out.Other.Add(s.Own)
		}
		out.Sessions = append(out.Sessions, *s)
	}
	for _, t := range turns {
		out.Turns = append(out.Turns, *t)
	}
	sort.Slice(out.Turns, func(i, j int) bool { return out.Turns[i].ID < out.Turns[j].ID })
	sort.Strings(out.Quality)
	out.Contexts = monitor(records, out.Sessions, localCompactions, since, until)
	return out, nil
}
