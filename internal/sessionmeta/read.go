package sessionmeta

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/dj/codex-top/internal/ledger"
)

type raw struct {
	Type           string `json:"type"`
	ID             string `json:"id"`
	SessionID      string `json:"session_id"`
	ThreadID       string `json:"thread_id"`
	Parent         string `json:"parent_thread_id"`
	AccountID      string `json:"creator_account_id"`
	TurnID         string `json:"turn_id"`
	RootTurn       string `json:"root_turn_id"`
	Response       string `json:"response_id"`
	Model          string `json:"model"`
	WindowID       string `json:"window_id"`
	PreviousWindow string `json:"previous_window_id"`
	FirstWindow    string `json:"first_window_id"`
	WindowNumber   *int64 `json:"window_number"`
	ContextWindow  *struct {
		Window string `json:"window_id"`
	} `json:"context_window"`
	Capacity    *int64         `json:"model_context_window"`
	Usage       *ledger.Tokens `json:"usage"`
	TurnUsage   *ledger.Tokens `json:"turn_token_usage"`
	ThreadUsage *ledger.Tokens `json:"thread_token_usage"`
	Attribution *struct {
		Parent  string `json:"parent_turn_id"`
		Root    string `json:"root_turn_id"`
		Trigger string `json:"turn_trigger"`
	} `json:"turn_attribution"`
	Info *struct {
		Total    *ledger.Tokens `json:"total_token_usage"`
		Last     *ledger.Tokens `json:"last_token_usage"`
		Capacity *int64         `json:"model_context_window"`
	} `json:"info"`
	Limits *struct {
		ID        string          `json:"limit_id"`
		Primary   *ledger.Window  `json:"primary"`
		Secondary *ledger.Window  `json:"secondary"`
		Credits   *ledger.Credits `json:"credits"`
	} `json:"rate_limits"`
	Started   json.RawMessage `json:"started_at"`
	Ended     json.RawMessage `json:"completed_at"`
	Duration  *float64        `json:"duration_ms"`
	TTFT      *float64        `json:"time_to_first_token_ms"`
	Name      string          `json:"name"`
	CallID    string          `json:"call_id"`
	Arguments string          `json:"arguments"`
	ItemStart *float64        `json:"started_at_ms"`
	ItemEnd   *float64        `json:"completed_at_ms"`
	Item      *struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		Kind     string `json:"kind"`
		Status   string `json:"status"`
		Exit     *int   `json:"exit_code"`
		Duration *struct {
			Secs  float64 `json:"secs"`
			Nanos float64 `json:"nanos"`
		} `json:"duration"`
		DurationMS *float64 `json:"durationMs"`
	} `json:"item"`
}
type reader struct {
	d                                    Dataset
	sessions                             map[string]Session
	session, account, window, turn, root string
	calls                                map[string]Record
}

func (r *reader) add(v Record) {
	if v.Session == "" {
		v.Session = r.session
	}
	if v.Session == "" {
		r.problem("missing_session")
		return
	}
	v.At = v.At.UTC()
	v.ID = RecordID(v)
	r.d.Records = append(r.d.Records, v)
}
func (r *reader) problem(s string) {
	r.d.Incomplete = true
	for _, q := range r.d.Quality {
		if q == s {
			return
		}
	}
	r.d.Quality = append(r.d.Quality, s)
}
func parseTime(b json.RawMessage) *time.Time {
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		return nil
	}
	var t time.Time
	if json.Unmarshal(b, &t) == nil && !t.IsZero() {
		t = t.UTC()
		return &t
	}
	var n float64
	if json.Unmarshal(b, &n) == nil && n > 0 {
		if n > 1e11 {
			n /= 1000
		}
		t = time.Unix(0, int64(n*1e9)).UTC()
		return &t
	}
	return nil
}
func msTime(n *float64) *time.Time {
	if n == nil || *n <= 0 {
		return nil
	}
	t := time.Unix(0, int64(*n*1e6)).UTC()
	return &t
}
func safeNumber(n *float64, q *[]string) *float64 {
	if !numberOK(n) {
		*q = append(*q, "invalid_duration")
		return nil
	}
	return n
}
func safeTokens(t *ledger.Tokens, q *[]string) *ledger.Tokens {
	if t != nil && !t.Valid() {
		*q = append(*q, "invalid_tokens")
		return nil
	}
	return t
}
func tool(name string) string {
	switch name {
	case "exec", "exec_command":
		return "exec"
	case "sleep":
		return "sleep"
	case "wait", "write_stdin":
		return "wait"
	}
	return "other"
}
func status(s string) string {
	if oneOf(s, "completed", "failed", "running") {
		return s
	}
	return "unknown"
}
func (r *reader) event(at time.Time, typ string, p raw, payload json.RawMessage) {
	if typ == "session_meta" {
		sid := p.ID
		if sid == "" {
			sid = p.SessionID
		}
		r.session = ID("session", sid)
		r.account = ID("account", p.AccountID)
		r.window = ""
		r.turn = ""
		r.root = ""
		if p.ContextWindow != nil {
			r.window = ID("window", p.ContextWindow.Window)
		}
		if r.session == "" {
			r.problem("missing_session")
			return
		}
		role := "agent"
		if p.Parent != "" {
			role = "child"
		}
		existing, ok := r.sessions[r.session]
		if ok && existing.Role == "guardian" {
			role = "guardian"
		}
		r.sessions[r.session] = Session{ID: r.session, Parent: ID("session", p.Parent), Role: role}
		return
	}
	if r.session == "" {
		r.problem("missing_session")
		return
	}
	base := Record{At: at, TurnID: r.turn, RootTurn: r.root}
	switch {
	case typ == "turn_context":
		r.turn = ID("turn", p.TurnID)
		r.root = ID("turn", p.RootTurn)
		base.TurnID = r.turn
		base.RootTurn = r.root
		model := ""
		if modelPattern.MatchString(p.Model) {
			model = p.Model
		}
		base.Kind = "context"
		base.Provenance = "turn_context"
		base.Context = &Context{Window: r.window, Model: model}
		base.Quality = []string{"unknown_occupancy"}
		r.add(base)
	case typ == "token_usage_record":
		base.Kind = "usage"
		base.Provenance = "token_usage_record"
		// Native thread attribution outranks the containing logfile's identity
		// for inherited/copied history. Missing session metadata stays unknown.
		if p.ThreadID != "" {
			base.Session = ID("session", p.ThreadID)
			if _, ok := r.sessions[base.Session]; !ok {
				r.sessions[base.Session] = Session{ID: base.Session, Role: "unknown"}
			}
		}
		base.TurnID = ID("turn", p.TurnID)
		base.RootTurn = ID("turn", p.RootTurn)
		base.Response = ID("response", p.Response)
		if base.Response == "" {
			base.Quality = append(base.Quality, "missing_response")
		}
		if base.TurnID == "" {
			base.Quality = append(base.Quality, "missing_turn")
		}
		base.Usage = &Usage{Stream: "native", Request: safeTokens(p.Usage, &base.Quality), Turn: safeTokens(p.TurnUsage, &base.Quality), Thread: safeTokens(p.ThreadUsage, &base.Quality)}
		if p.Usage != nil && !tokensPresent(payload, "usage") {
			base.Usage.Request = nil
			base.Quality = append(base.Quality, "invalid_tokens")
		}
		if p.TurnUsage != nil && !tokensPresent(payload, "turn_token_usage") {
			base.Usage.Turn = nil
			base.Quality = append(base.Quality, "invalid_tokens")
		}
		if p.ThreadUsage != nil && !tokensPresent(payload, "thread_token_usage") {
			base.Usage.Thread = nil
			base.Quality = append(base.Quality, "invalid_tokens")
		}
		var extra struct {
			Usage struct {
				Write *int64 `json:"cache_write_input_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal(payload, &extra) == nil && nonnegative(extra.Usage.Write) {
			base.Usage.CacheWrite = extra.Usage.Write
		}
		r.add(base)
		if base.Usage.Request != nil {
			n := base.Usage.Request.Input
			window := r.window
			if base.Session != "" && base.Session != r.session {
				window = ""
			}
			r.add(Record{At: at, Session: base.Session, TurnID: base.TurnID, RootTurn: base.RootTurn, Response: base.Response, Kind: "context", Provenance: "token_usage_record", Quality: []string{"unknown_occupancy"}, Context: &Context{Window: window, RequestInput: &n}})
		}
	case typ == "event_msg" && p.Type == "token_count":
		// Legacy token_count has no authoritative request/turn identity. Do not copy
		// the currently active turn onto it and imply an exact attribution.
		base.TurnID = ""
		base.RootTurn = ""
		base.Kind = "usage"
		base.Provenance = "token_count"
		base.Usage = &Usage{Stream: "legacy"}
		if p.Info != nil {
			base.Usage.Request = safeTokens(p.Info.Last, &base.Quality)
			base.Usage.Thread = safeTokens(p.Info.Total, &base.Quality)
			if p.Info.Last != nil && !tokensPresent(payload, "info", "last_token_usage") {
				base.Usage.Request = nil
				base.Quality = append(base.Quality, "invalid_tokens")
			}
			if p.Info.Total != nil && !tokensPresent(payload, "info", "total_token_usage") {
				base.Usage.Thread = nil
				base.Quality = append(base.Quality, "invalid_tokens")
			}
		}
		r.add(base)
		if p.Info != nil && nonnegative(p.Info.Capacity) {
			r.add(Record{At: at, Kind: "context", Provenance: "token_count", TurnID: r.turn, RootTurn: r.root, Quality: []string{"unknown_occupancy", "missing_attribution"}, Context: &Context{Window: r.window, Capacity: p.Info.Capacity}})
		}
		if p.Limits != nil && p.Limits.ID == "codex" {
			a := &Account{ID: r.account, LimitID: "codex", Credits: p.Limits.Credits}
			for _, w := range []*ledger.Window{p.Limits.Primary, p.Limits.Secondary} {
				if w != nil && (w.Minutes == 300 || w.Minutes == 10080) {
					a.Windows = append(a.Windows, *w)
				}
			}
			sort.Slice(a.Windows, func(i, j int) bool { return a.Windows[i].Minutes < a.Windows[j].Minutes })
			r.add(Record{At: at, Kind: "account", Provenance: "token_count", Account: a})
		}
	case typ == "event_msg" && oneOf(p.Type, "task_started", "task_complete", "turn_aborted"):
		base.Kind = "turn"
		base.Provenance = p.Type
		base.TurnID = ID("turn", p.TurnID)
		base.RootTurn = ID("turn", p.RootTurn)
		trigger := "unknown"
		if p.Attribution != nil {
			base.ParentTurn = ID("turn", p.Attribution.Parent)
			if base.RootTurn == "" {
				base.RootTurn = ID("turn", p.Attribution.Root)
			}
			if p.Attribution.Trigger != "" {
				trigger = "other"
			}
			if p.Attribution.Trigger == "guardian_review" {
				trigger = "guardian_review"
				s := r.sessions[r.session]
				s.Role = "guardian"
				r.sessions[r.session] = s
			}
		}
		base.Turn = &Turn{Started: parseTime(p.Started), Ended: parseTime(p.Ended), DurationMS: safeNumber(p.Duration, &base.Quality), TTFTMS: safeNumber(p.TTFT, &base.Quality), Trigger: trigger}
		if base.Turn.Started != nil && base.Turn.Ended != nil && base.Turn.Ended.Before(*base.Turn.Started) {
			base.Turn.Ended = nil
			base.Quality = append(base.Quality, "invalid_duration")
		}
		if p.Type == "task_started" {
			r.turn = base.TurnID
			r.root = base.RootTurn
			if base.Turn.Started == nil {
				t := at
				base.Turn.Started = &t
			}
		}
		if p.Type == "task_complete" {
			base.Turn.Outcome = "completed"
		}
		if p.Type == "turn_aborted" {
			base.Turn.Outcome = "aborted"
		}
		r.add(base)
		if p.Capacity != nil && nonnegative(p.Capacity) {
			r.add(Record{At: at, Kind: "context", Provenance: "task_started", TurnID: base.TurnID, RootTurn: base.RootTurn, Quality: []string{"unknown_occupancy"}, Context: &Context{Window: r.window, Capacity: p.Capacity}})
		}
	case typ == "compacted" || (typ == "response_item" && p.Type == "compaction"):
		marker := typ != "compacted"
		base.Kind = "compaction"
		base.Provenance = "compacted"
		if marker {
			base.Provenance = "compaction_marker"
		}
		base.Compaction = &Compaction{Marker: marker, Window: ID("window", p.WindowID), Previous: ID("window", p.PreviousWindow), First: ID("window", p.FirstWindow), Number: p.WindowNumber}
		if !nonnegative(p.WindowNumber) {
			base.Compaction.Number = nil
			r.problem("invalid_metadata")
		}
		r.add(base)
		if !marker && p.WindowID != "" {
			r.window = ID("window", p.WindowID)
		}
	case typ == "response_item" && oneOf(p.Type, "custom_tool_call", "function_call"):
		if p.CallID == "" {
			r.problem("invalid_metadata")
			return
		}
		base.Kind = "span"
		base.Provenance = "tool_pair"
		t := at
		base.Span = &Span{Call: ID("call", p.CallID), Tool: tool(p.Name), Started: &t, Status: "running"}
		if base.Span.Tool == "sleep" {
			var args struct {
				Duration *float64 `json:"duration_ms"`
			}
			if json.Unmarshal([]byte(p.Arguments), &args) == nil {
				base.Span.RequestedWaitMS = safeNumber(args.Duration, &base.Quality)
			}
		}
		r.calls[p.CallID] = base
	case typ == "response_item" && oneOf(p.Type, "custom_tool_call_output", "function_call_output"):
		call, ok := r.calls[p.CallID]
		if ok {
			delete(r.calls, p.CallID)
			base = call
		} else {
			base.Kind = "span"
			base.Provenance = "tool_pair"
			base.Span = &Span{Call: ID("call", p.CallID), Tool: "other"}
			base.Quality = []string{"unmatched_call"}
		}
		base.At = at
		t := at
		base.Span.Ended = &t
		base.Span.Status = "completed"
		if base.Span.Started != nil && t.Before(*base.Span.Started) {
			base.Quality = append(base.Quality, "invalid_duration")
			base.Span.Ended = nil
		}
		r.add(base)
	case typ == "event_msg" && p.Type == "item_completed" && p.Item != nil:
		item := p.Item
		if item.Type == "ContextCompaction" {
			v := LocalCompactionSpan{Item: ID("item", item.ID), Session: r.session, Turn: ID("turn", p.TurnID), ObservedAt: at.UTC(), Started: msTime(p.ItemStart), Ended: msTime(p.ItemEnd)}
			if p.ThreadID != "" {
				v.Session = ID("session", p.ThreadID)
				if _, ok := r.sessions[v.Session]; !ok {
					r.sessions[v.Session] = Session{ID: v.Session, Role: "unknown"}
				}
			}
			if v.Item == "" {
				r.problem("invalid_metadata")
				return
			}
			if v.Started != nil && v.Ended != nil && v.Ended.Before(*v.Started) {
				v.Ended = nil
				r.problem("invalid_duration")
			}
			r.d.LocalCompactions = append(r.d.LocalCompactions, v)
			return
		}
		k := "other"
		switch item.Type {
		case "CommandExecution":
			k = "command_execution"
		case "FileChange":
			k = "file_change"
		case "Reasoning":
			k = "reasoning"
		case "AgentMessage":
			k = "agent_message"
		case "Extension":
			if item.Kind == "clock.sleep" {
				k = "sleep"
			}
		}
		if k == "other" {
			return
		}
		base.Kind = "span"
		base.Provenance = "item_completed"
		base.TurnID = ID("turn", p.TurnID)
		base.Span = &Span{Item: ID("item", item.ID), Tool: k, Started: msTime(p.ItemStart), Ended: msTime(p.ItemEnd), Status: status(item.Status), ExitCode: item.Exit}
		if item.Duration != nil {
			n := item.Duration.Secs*1000 + item.Duration.Nanos/1e6
			base.Span.NativeDurationMS = safeNumber(&n, &base.Quality)
		} else {
			base.Span.NativeDurationMS = safeNumber(item.DurationMS, &base.Quality)
		}
		if base.Span.Started != nil && base.Span.Ended != nil && base.Span.Ended.Before(*base.Span.Started) {
			base.Quality = append(base.Quality, "invalid_duration")
			base.Span.Ended = nil
		}
		r.add(base)
	}
}

// ReadLocal scans JSONL but decodes only explicit technical fields. Commands,
// code, messages, encrypted content, history and tool output have no model field.
func ReadLocal(root, source string) (Dataset, error) { return ReadSelected(root, source, nil) }

// ReadSelected restricts ingestion to explicit pseudonymous session IDs. Empty
// selection means all sessions. It never uses project names or prompt contents.
func ReadSelected(root, source string, selected map[string]bool) (Dataset, error) {
	if !ledger.ValidSource(source) {
		return Dataset{}, fs.ErrInvalid
	}
	r := reader{d: Dataset{Version: Version, Source: source}, sessions: map[string]Session{}}
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			r.problem("unreadable_logs")
			return nil
		}
		if e.IsDir() || filepath.Ext(path) != ".jsonl" {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			r.problem("unreadable_logs")
			return nil
		}
		defer f.Close()
		r.session = ""
		r.account = ""
		r.window = ""
		r.turn = ""
		r.root = ""
		r.calls = map[string]Record{}
		scan := bufio.NewScanner(f)
		scan.Buffer(make([]byte, 64*1024), 16*1024*1024)
		for scan.Scan() {
			line := scan.Bytes()
			// Skip large content-only events without materializing their payload.
			relevant := false
			for _, s := range []string{"session_meta", "token_usage_record", "token_count", "task_started", "task_complete", "turn_aborted", "turn_context", "compacted", "compaction", "tool_call", "function_call", "item_completed"} {
				if bytes.Contains(line, []byte(s)) {
					relevant = true
					break
				}
			}
			if !relevant {
				continue
			}
			var envelope struct {
				At      time.Time       `json:"timestamp"`
				Type    string          `json:"type"`
				Payload json.RawMessage `json:"payload"`
			}
			if json.Unmarshal(line, &envelope) != nil {
				r.problem("invalid_metadata")
				continue
			}
			if !oneOf(envelope.Type, "session_meta", "token_usage_record", "event_msg", "turn_context", "compacted", "response_item") {
				continue
			}
			var p raw
			if json.Unmarshal(envelope.Payload, &p) != nil {
				r.problem("invalid_metadata")
				continue
			}
			if envelope.Type == "session_meta" && len(selected) > 0 {
				sid := p.ID
				if sid == "" {
					sid = p.SessionID
				}
				if !selected[ID("session", sid)] {
					return nil
				}
			}
			if envelope.At.IsZero() {
				r.problem("invalid_metadata")
				continue
			}
			r.event(envelope.At.UTC(), envelope.Type, p, envelope.Payload)
		}
		if scan.Err() != nil {
			r.problem("unreadable_logs")
		}
		for _, v := range r.calls {
			v.Quality = append(v.Quality, "unmatched_call")
			r.add(v)
		}
		return nil
	})
	for _, s := range r.sessions {
		r.d.Sessions = append(r.d.Sessions, s)
	}
	sort.Slice(r.d.Sessions, func(i, j int) bool { return r.d.Sessions[i].ID < r.d.Sessions[j].ID })
	r.d.ExportedAt = time.Now().UTC()
	// Invalid individual records cannot contaminate the transport contract.
	records := r.d.Records
	r.d.Records = nil
	for _, v := range records {
		probe := r.d
		probe.Records = []Record{v}
		if probe.Validate() != nil {
			r.problem("invalid_metadata")
			continue
		}
		r.d.Records = append(r.d.Records, v)
	}
	if len(r.d.Sessions) == 0 {
		r.problem("missing_session")
	}
	return r.d, err
}
