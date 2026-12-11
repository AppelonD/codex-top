package sessionmeta

import (
	"encoding/json"
	"sort"
	"time"
)

// Measurements are observations, not assertions about live process state.
// This derived report is not an extension of persisted schema v2.
type ContextMeasurement struct {
	Value      int64     `json:"value"`
	ObservedAt time.Time `json:"observed_at"`
	Window     string    `json:"window,omitempty"`
	Provenance string    `json:"provenance"`
}
type WindowChange struct {
	At         time.Time `json:"at"`
	From       string    `json:"from,omitempty"`
	To         string    `json:"to"`
	Provenance string    `json:"provenance"`
}
type CompactionHistory struct {
	ID             string              `json:"id"`
	At             time.Time           `json:"at"`
	Marker         bool                `json:"marker"`
	Window         string              `json:"window,omitempty"`
	Previous       string              `json:"previous_window,omitempty"`
	Number         *int64              `json:"window_number,omitempty"`
	BeforeOccupied *int64              `json:"before_occupied"`
	AfterOccupied  *int64              `json:"after_occupied"`
	DurationMS     *float64            `json:"duration_ms"`
	RequestBefore  *ContextMeasurement `json:"request_before"`
	RequestAfter   *ContextMeasurement `json:"request_after"`
	Provenance     string              `json:"provenance"`
	Quality        []string            `json:"quality,omitempty"`
}
type ContextMonitor struct {
	Session          string              `json:"session"`
	Role             string              `json:"role"`
	Window           string              `json:"window,omitempty"`
	Model            string              `json:"model,omitempty"`
	Capacity         *ContextMeasurement `json:"capacity"`
	Occupied         *ContextMeasurement `json:"occupied"`
	RequestInput     *ContextMeasurement `json:"request_input"`
	OccupancyPercent *float64            `json:"occupancy_percent"`
	LastObserved     *time.Time          `json:"last_observed"`
	Stale            bool                `json:"stale"`
	Active           bool                `json:"active_in_interval"`
	Changes          []WindowChange      `json:"window_changes"`
	History          []CompactionHistory `json:"compaction_history"`
	LocalSpans       []CompactionSpan    `json:"local_compaction_item_spans"`
	Quality          []string            `json:"quality,omitempty"`
}

func measurement(n *int64, r Record, window string) *ContextMeasurement {
	if n == nil {
		return nil
	}
	return &ContextMeasurement{Value: *n, ObservedAt: r.At, Window: window, Provenance: r.Provenance}
}
func monitor(records []Record, ss []SessionReport, locals []LocalCompactionSpan, since, until time.Time) []ContextMonitor {
	result := make([]ContextMonitor, 0, len(ss))
	bySession := map[string][]Record{}
	for _, r := range records {
		if !r.At.After(until) {
			bySession[r.Session] = append(bySession[r.Session], r)
		}
	}
	for _, s := range ss {
		m := ContextMonitor{Session: s.Session.ID, Role: s.Session.Role, Changes: []WindowChange{}, History: []CompactionHistory{}}
		rr := bySession[m.Session]
		nativeInput := false
		for _, r := range rr {
			if r.Kind == "context" && r.Provenance == "token_usage_record" && r.Context.RequestInput != nil {
				nativeInput = true
			}
		}
		requests := []ContextMeasurement{}
		seenEvents := map[string]int{}
		signatures := map[string]string{}
		reset := func() {
			m.Capacity = nil
			m.Occupied = nil
			m.RequestInput = nil
			m.OccupancyPercent = nil
			m.Model = ""
		}
		change := func(to, from string, r Record) {
			if to == "" {
				return
			}
			if from == "" {
				from = m.Window
			}
			if from != "" && from != to && !r.At.Before(since) {
				duplicate := false
				for i := range m.Changes {
					v := &m.Changes[i]
					if v.From == from && v.To == to {
						duplicate = true
						if r.Provenance == "compacted" {
							v.At = r.At
							v.Provenance = r.Provenance
						}
						break
					}
				}
				if !duplicate {
					m.Changes = append(m.Changes, WindowChange{At: r.At, From: from, To: to, Provenance: r.Provenance})
				}
			}
			if to != m.Window {
				reset()
				m.Window = to
			}
		}
		for _, r := range rr {
			if !r.At.Before(since) && (r.Kind == "usage" || r.Kind == "context" || r.Kind == "compaction" || r.Kind == "turn") {
				m.Active = true
			}
			if r.Kind == "usage" && !nativeInput && r.Usage.Stream == "legacy" && r.Usage.Request != nil {
				n := r.Usage.Request.Input
				v := measurement(&n, r, "")
				m.RequestInput = v
				requests = append(requests, *v)
			}
			if r.Kind == "context" {
				c := r.Context
				at := r.At
				m.LastObserved = &at
				change(c.Window, "", r)
				if c.Model != "" && c.Model != m.Model {
					if m.Model != "" {
						m.Capacity = nil
						m.Occupied = nil
						m.RequestInput = nil
						m.OccupancyPercent = nil
					}
					m.Model = c.Model
				}
				if c.Capacity != nil {
					if m.Capacity != nil && m.Capacity.Value != *c.Capacity {
						m.Occupied = nil
					}
					m.Capacity = measurement(c.Capacity, r, c.Window)
					m.OccupancyPercent = nil
				}
				if c.RequestInput != nil {
					v := measurement(c.RequestInput, r, c.Window)
					requests = append(requests, *v)
					m.RequestInput = v
					// A later request with no occupancy measurement is not a fresh occupancy.
					if c.Occupied == nil && m.Occupied != nil && r.At.After(m.Occupied.ObservedAt) {
						m.Occupied = nil
						m.OccupancyPercent = nil
					}
				}
				if c.Occupied != nil {
					m.Occupied = measurement(c.Occupied, r, c.Window)
					m.OccupancyPercent = nil
				}
				// Never divide request input by capacity. Even two independent observations
				// must not be joined to manufacture a utilization percentage.
				if c.Capacity != nil && c.Occupied != nil && c.Window != "" && c.Window == m.Window && *c.Capacity > 0 && *c.Occupied <= *c.Capacity {
					pct := 100 * float64(*c.Occupied) / float64(*c.Capacity)
					m.OccupancyPercent = &pct
				}
				if c.Occupied != nil && c.Capacity != nil && *c.Occupied > *c.Capacity {
					note(&m.Quality, "occupied_exceeds_capacity")
				}
			}
			if r.Kind != "compaction" {
				continue
			}
			c := r.Compaction
			key := r.ID
			if !c.Marker && c.Window != "" {
				key = c.Window
			}
			sig, _ := json.Marshal([]any{c.Previous, c.Number, c.BeforeOccupied, c.AfterOccupied, c.DurationMS})
			if old, ok := seenEvents[key]; ok {
				if signatures[key] != string(sig) {
					if old >= 0 {
						note(&m.History[old].Quality, "conflicting_replay")
						m.History[old].BeforeOccupied = nil
						m.History[old].AfterOccupied = nil
						m.History[old].DurationMS = nil
						m.History[old].Previous = ""
						m.History[old].Number = nil
					}
					note(&m.Quality, "conflicting_compaction_replay")
				}
				continue
			}
			seenEvents[key] = -1
			signatures[key] = string(sig)
			if !c.Marker {
				change(c.Window, c.Previous, r)
				m.Occupied = nil
				m.OccupancyPercent = nil
			}
			if r.At.Before(since) {
				continue
			}
			at := r.At
			m.LastObserved = &at
			h := CompactionHistory{ID: r.ID, At: r.At, Marker: c.Marker, Window: c.Window, Previous: c.Previous, Number: c.Number, BeforeOccupied: c.BeforeOccupied, AfterOccupied: c.AfterOccupied, DurationMS: c.DurationMS, Provenance: r.Provenance}
			if !c.Marker && (c.Window == "" || c.Previous == "") {
				note(&h.Quality, "window_relation_unavailable")
				note(&m.Quality, "partial_window_history")
			}
			if c.Marker {
				h.BeforeOccupied = nil
				h.AfterOccupied = nil
				h.DurationMS = nil
			}
			seenEvents[key] = len(m.History)
			m.History = append(m.History, h)
		}
		for i := range m.History {
			h := &m.History[i]
			if h.Marker {
				continue
			}
			// Adjacent request sizes are separate proxies, not compaction occupancy.
			// Known window identities are required; never match v1's unknown windows.
			for _, v := range requests {
				v := v
				if h.Previous != "" && v.Window == h.Previous && v.ObservedAt.Before(h.At) {
					h.RequestBefore = &v
				}
				if h.RequestAfter == nil && h.Window != "" && v.Window == h.Window && !v.ObservedAt.Before(h.At) {
					h.RequestAfter = &v
				}
			}
		}
		seenLocal := map[string]bool{}
		for _, v := range locals {
			if v.Session != m.Session || v.ObservedAt.Before(since) || v.ObservedAt.After(until) {
				continue
			}
			key := v.Session + ":" + v.Item
			if seenLocal[key] {
				continue
			}
			seenLocal[key] = true
			span := CompactionSpan{LocalCompactionSpan: v, Provenance: "item_completed.ContextCompaction"}
			if v.Started != nil && v.Ended != nil && !v.Ended.Before(*v.Started) {
				ms := v.Ended.Sub(*v.Started).Seconds() * 1000
				span.ObservedMS = &ms
			}
			m.LocalSpans = append(m.LocalSpans, span)
			m.Active = true
		}
		sort.Slice(m.LocalSpans, func(i, j int) bool {
			a, b := m.LocalSpans[i], m.LocalSpans[j]
			if !a.ObservedAt.Equal(b.ObservedAt) {
				return a.ObservedAt.Before(b.ObservedAt)
			}
			return a.Item < b.Item
		})
		if m.LastObserved == nil {
			note(&m.Quality, "context_unavailable")
			if m.RequestInput != nil {
				m.Stale = until.Sub(m.RequestInput.ObservedAt) > 15*time.Minute
			}
		} else {
			m.Stale = until.Sub(*m.LastObserved) > 15*time.Minute
		}
		if m.Occupied == nil {
			note(&m.Quality, "occupancy_unavailable")
		}
		sort.Strings(m.Quality)
		result = append(result, m)
	}
	return result
}
