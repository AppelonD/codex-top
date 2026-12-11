// Package sessionmeta is CT-008's privacy boundary and unified metadata model.
// It intentionally has no dependency on transport, systemd or application state.
package sessionmeta

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"github.com/dj/codex-top/internal/ledger"
)

const Version = 2
const MaxBytes = 128 * 1024 * 1024

type Session struct {
	ID     string `json:"id"`
	Parent string `json:"parent,omitempty"`
	Role   string `json:"role"` // agent, guardian, child, unknown
}
type Usage struct {
	Stream     string         `json:"stream"` // native and legacy are never one counter stream
	Request    *ledger.Tokens `json:"request,omitempty"`
	Turn       *ledger.Tokens `json:"turn_cumulative,omitempty"`
	Thread     *ledger.Tokens `json:"thread_cumulative,omitempty"`
	CacheWrite *int64         `json:"cache_write_input_tokens,omitempty"`
}
type Context struct {
	Window       string `json:"window,omitempty"`
	Capacity     *int64 `json:"capacity,omitempty"`
	Occupied     *int64 `json:"occupied,omitempty"`      // absent unless explicitly measured
	RequestInput *int64 `json:"request_input,omitempty"` // never called occupancy
	Model        string `json:"model,omitempty"`
}
type Turn struct {
	Started    *time.Time `json:"started,omitempty"`
	Ended      *time.Time `json:"ended,omitempty"`
	DurationMS *float64   `json:"duration_ms,omitempty"`
	TTFTMS     *float64   `json:"ttft_ms,omitempty"`
	Trigger    string     `json:"trigger"`
	Outcome    string     `json:"outcome,omitempty"`
}
type Span struct {
	Call             string     `json:"call,omitempty"`
	Item             string     `json:"item,omitempty"`
	Tool             string     `json:"tool"`
	Started          *time.Time `json:"started,omitempty"`
	Ended            *time.Time `json:"ended,omitempty"`
	NativeDurationMS *float64   `json:"native_duration_ms,omitempty"`
	RequestedWaitMS  *float64   `json:"requested_wait_ms,omitempty"`
	ExitCode         *int       `json:"exit_code,omitempty"`
	Status           string     `json:"status"`
}
type Compaction struct {
	Marker         bool     `json:"marker"` // a replay/response marker is not a compacted event
	Window         string   `json:"window,omitempty"`
	Previous       string   `json:"previous_window,omitempty"`
	First          string   `json:"first_window,omitempty"`
	Number         *int64   `json:"window_number,omitempty"`
	BeforeOccupied *int64   `json:"before_occupied,omitempty"`
	AfterOccupied  *int64   `json:"after_occupied,omitempty"`
	DurationMS     *float64 `json:"duration_ms,omitempty"`
}
type Account struct {
	ID      string          `json:"id,omitempty"`
	LimitID string          `json:"limit_id"`
	Windows []ledger.Window `json:"windows,omitempty"`
	Credits *ledger.Credits `json:"credits,omitempty"`
}

// Record is a typed event, not an arbitrary payload map. At is emission time,
// not billing time or necessarily the time the underlying operation occurred.
type Record struct {
	ID         string      `json:"id"`
	At         time.Time   `json:"at"`
	Session    string      `json:"session"`
	TurnID     string      `json:"turn_id,omitempty"`
	RootTurn   string      `json:"root_turn,omitempty"`
	ParentTurn string      `json:"parent_turn,omitempty"`
	Response   string      `json:"response,omitempty"`
	Kind       string      `json:"kind"`
	Provenance string      `json:"provenance"`
	Quality    []string    `json:"quality,omitempty"`
	Usage      *Usage      `json:"usage,omitempty"`
	Context    *Context    `json:"context,omitempty"`
	Turn       *Turn       `json:"turn,omitempty"`
	Span       *Span       `json:"span,omitempty"`
	Compaction *Compaction `json:"compaction,omitempty"`
	Account    *Account    `json:"account,omitempty"`
}
type Dataset struct {
	Version          int                   `json:"version"`
	Source           string                `json:"source_id"`
	ExportedAt       time.Time             `json:"exported_at"`
	Incomplete       bool                  `json:"incomplete"`
	Quality          []string              `json:"quality,omitempty"`
	Sessions         []Session             `json:"sessions"`
	Records          []Record              `json:"records"`
	LocalCompactions []LocalCompactionSpan `json:"-"`
}

func ID(kind, value string) string {
	if value == "" {
		return ""
	}
	if kind == "session" || kind == "account" {
		return ledger.Hash(value)
	}
	return ledger.Hash("ct008:" + kind + ":" + value)
}
func RecordID(r Record) string {
	r.ID = ""
	b, _ := json.Marshal(r)
	return ledger.Hash("ct008:event:" + string(b))
}

var hashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
var modelPattern = regexp.MustCompile(`^(gpt-|codex-)[A-Za-z0-9._-]{1,80}$`)

func ValidID(s string) bool { return hashPattern.MatchString(s) }
func oneOf(s string, values ...string) bool {
	for _, v := range values {
		if s == v {
			return true
		}
	}
	return false
}
func optionalID(s string) bool  { return s == "" || ValidID(s) }
func utc(t time.Time) bool      { return !t.IsZero() && t.Location() == time.UTC }
func timeOK(t *time.Time) bool  { return t == nil || utc(*t) }
func nonnegative(v *int64) bool { return v == nil || *v >= 0 }
func numberOK(v *float64) bool  { return v == nil || (*v >= 0 && *v < 1e15) }
func qualityOK(q []string) bool {
	for _, v := range q {
		if !oneOf(v, "unreadable_logs", "invalid_metadata", "legacy_import", "missing_session", "missing_response", "missing_turn", "unmatched_call", "invalid_duration", "invalid_tokens", "unknown_occupancy", "missing_attribution") {
			return false
		}
	}
	return true
}
func (d Dataset) Validate() error {
	bad := func() error { return fmt.Errorf("invalid unified metadata (schema v2)") }
	if d.Version != Version || !ledger.ValidSource(d.Source) || !utc(d.ExportedAt) || !qualityOK(d.Quality) {
		return bad()
	}
	sessions := map[string]bool{}
	for _, s := range d.Sessions {
		if !ValidID(s.ID) || !optionalID(s.Parent) || !oneOf(s.Role, "agent", "guardian", "child", "unknown") {
			return bad()
		}
		if sessions[s.ID] {
			return bad()
		}
		sessions[s.ID] = true
	}
	for _, v := range d.LocalCompactions {
		if !ValidID(v.Item) || !sessions[v.Session] || !optionalID(v.Turn) || !utc(v.ObservedAt) || !timeOK(v.Started) || !timeOK(v.Ended) {
			return bad()
		}
		if v.Started != nil && v.Ended != nil && v.Ended.Before(*v.Started) {
			return bad()
		}
	}
	for _, r := range d.Records {
		if !ValidID(r.ID) || r.ID != RecordID(r) || !sessions[r.Session] || !utc(r.At) || !optionalID(r.TurnID) || !optionalID(r.RootTurn) || !optionalID(r.ParentTurn) || !optionalID(r.Response) || !qualityOK(r.Quality) {
			return bad()
		}
		if !oneOf(r.Provenance, "token_usage_record", "token_count", "task_started", "task_complete", "turn_aborted", "turn_context", "compacted", "compaction_marker", "tool_pair", "item_completed") {
			return bad()
		}
		n := 0
		for _, p := range []bool{r.Usage != nil, r.Context != nil, r.Turn != nil, r.Span != nil, r.Compaction != nil, r.Account != nil} {
			if p {
				n++
			}
		}
		if n != 1 {
			return bad()
		}
		switch r.Kind {
		case "usage":
			u := r.Usage
			if u == nil || !oneOf(u.Stream, "native", "legacy") || !nonnegative(u.CacheWrite) {
				return bad()
			}
			for _, t := range []*ledger.Tokens{u.Request, u.Turn, u.Thread} {
				if t != nil && !t.Valid() {
					return bad()
				}
			}
			if u.Stream == "native" && r.Provenance != "token_usage_record" || u.Stream == "legacy" && r.Provenance != "token_count" {
				return bad()
			}
		case "context":
			if !oneOf(r.Provenance, "turn_context", "token_count", "task_started", "token_usage_record") {
				return bad()
			}
			c := r.Context
			if c == nil || !optionalID(c.Window) || !nonnegative(c.Capacity) || !nonnegative(c.Occupied) || !nonnegative(c.RequestInput) || (c.Model != "" && !modelPattern.MatchString(c.Model)) {
				return bad()
			}
		case "turn":
			if !oneOf(r.Provenance, "task_started", "task_complete", "turn_aborted") {
				return bad()
			}
			t := r.Turn
			if t == nil || !timeOK(t.Started) || !timeOK(t.Ended) || !numberOK(t.DurationMS) || !numberOK(t.TTFTMS) || !oneOf(t.Trigger, "unknown", "guardian_review", "other") || !oneOf(t.Outcome, "", "completed", "aborted") {
				return bad()
			}
			if t.Started != nil && t.Ended != nil && t.Ended.Before(*t.Started) {
				return bad()
			}
		case "span":
			if !oneOf(r.Provenance, "tool_pair", "item_completed") {
				return bad()
			}
			s := r.Span
			if s == nil || !optionalID(s.Call) || !optionalID(s.Item) || !timeOK(s.Started) || !timeOK(s.Ended) || !numberOK(s.NativeDurationMS) || !numberOK(s.RequestedWaitMS) || !oneOf(s.Tool, "exec", "sleep", "wait", "command_execution", "file_change", "reasoning", "agent_message", "other") || !oneOf(s.Status, "unknown", "completed", "failed", "running") {
				return bad()
			}
			if s.Started != nil && s.Ended != nil && s.Ended.Before(*s.Started) {
				return bad()
			}
			if s.RequestedWaitMS != nil && s.Tool != "sleep" {
				return bad()
			}
		case "compaction":
			if !oneOf(r.Provenance, "compacted", "compaction_marker") {
				return bad()
			}
			c := r.Compaction
			if c != nil && c.Marker != (r.Provenance == "compaction_marker") {
				return bad()
			}
			if c == nil || !optionalID(c.Window) || !optionalID(c.Previous) || !optionalID(c.First) || !nonnegative(c.Number) || !nonnegative(c.BeforeOccupied) || !nonnegative(c.AfterOccupied) || !numberOK(c.DurationMS) {
				return bad()
			}
		case "account":
			if r.Provenance != "token_count" {
				return bad()
			}
			a := r.Account
			if a == nil || !optionalID(a.ID) || a.LimitID != "codex" {
				return bad()
			}
			// Reuse the established quota/credit validator rather than a second contract.
			o := ledger.Observation{Session: r.Session, At: r.At, LimitID: a.LimitID, Windows: a.Windows, Credits: a.Credits}
			o.ID = ledger.EventID(o)
			if (ledger.Dataset{Version: 1, Source: d.Source, ExportedAt: d.ExportedAt, Observations: []ledger.Observation{o}}).Validate() != nil {
				return bad()
			}
		default:
			return bad()
		}
	}
	return nil
}

// A supplied counter object is not allowed to turn absent fields into measured
// zeroes. This also keeps strict unknown-field rejection inside the custom type.
func (u *Usage) UnmarshalJSON(b []byte) error {
	type plain Usage
	var v plain
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if e := dec.Decode(&v); e != nil {
		return e
	}
	for field, p := range map[string]*ledger.Tokens{"request": v.Request, "turn_cumulative": v.Turn, "thread_cumulative": v.Thread} {
		if p != nil && !tokensPresent(b, field) {
			return fmt.Errorf("incomplete token fields")
		}
	}
	*u = Usage(v)
	return nil
}
func tokensPresent(b []byte, path ...string) bool {
	var obj map[string]json.RawMessage
	for _, field := range path {
		if json.Unmarshal(b, &obj) != nil {
			return false
		}
		b = obj[field]
		if len(b) == 0 {
			return false
		}
	}
	if json.Unmarshal(b, &obj) != nil {
		return false
	}
	for _, field := range []string{"input_tokens", "cached_input_tokens", "output_tokens", "reasoning_output_tokens", "total_tokens"} {
		v, ok := obj[field]
		if !ok || bytes.Equal(v, []byte("null")) {
			return false
		}
	}
	return true
}
