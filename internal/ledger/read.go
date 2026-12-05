package ledger

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// ReadLocal never retains conversation payloads. Only allowlisted metadata leaves
// this function. Unreadable/truncated files make coverage incomplete.
func ReadLocal(root, source string) (Dataset, error) {
	d := Dataset{Version: Version, Source: source, ExportedAt: time.Now().UTC()}
	if !ValidSource(source) {
		return d, fmt.Errorf("invalid source ID")
	}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			d.Incomplete = true
			return nil
		}
		if entry.IsDir() || filepath.Ext(path) != ".jsonl" {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			d.Incomplete = true
			return nil
		}
		defer f.Close()
		session, account := "", ""
		scanner := bufio.NewScanner(f)
		scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
		for scanner.Scan() {
			line := scanner.Bytes()
			if !bytes.Contains(line, []byte(`"session_meta"`)) && !bytes.Contains(line, []byte(`"token_count"`)) {
				continue
			}
			var e struct {
				Timestamp time.Time       `json:"timestamp"`
				Type      string          `json:"type"`
				Payload   json.RawMessage `json:"payload"`
			}
			if json.Unmarshal(line, &e) != nil {
				d.Incomplete = true
				continue
			}
			if e.Type == "session_meta" {
				var m struct {
					ID        string `json:"id"`
					SessionID string `json:"session_id"`
					Account   string `json:"creator_account_id"`
				}
				if json.Unmarshal(e.Payload, &m) != nil {
					d.Incomplete = true
					continue
				}
				id := m.ID
				if id == "" {
					id = m.SessionID
				}
				if id != "" {
					session = Hash(id)
				}
				if m.Account != "" {
					account = Hash(m.Account)
				}
				continue
			}
			if e.Type != "event_msg" {
				continue
			}
			var p struct {
				Type string `json:"type"`
				Info *struct {
					Total *Tokens `json:"total_token_usage"`
					Last  *Tokens `json:"last_token_usage"`
				} `json:"info"`
				Limits *struct {
					ID        string   `json:"limit_id"`
					Primary   *Window  `json:"primary"`
					Secondary *Window  `json:"secondary"`
					Credits   *Credits `json:"credits"`
				} `json:"rate_limits"`
			}
			if json.Unmarshal(e.Payload, &p) != nil {
				d.Incomplete = true
				continue
			}
			if p.Type != "token_count" {
				continue
			}
			if session == "" || e.Timestamp.IsZero() {
				d.Incomplete = true
				continue
			}
			o := Observation{Session: session, Account: account, At: e.Timestamp.UTC()}
			if p.Info != nil {
				o.Total = p.Info.Total
				o.Last = p.Info.Last
				// Older clients sometimes report incompatible last-usage totals.
				// Keep valid cumulative counters instead of dropping the event.
				if o.Total != nil && !o.Total.Valid() {
					o.Total = nil
					d.Incomplete = true
				}
				if o.Last != nil && !o.Last.Valid() {
					o.Last = nil
					d.Incomplete = true
				}
			}
			if p.Limits != nil && p.Limits.ID == "codex" {
				o.LimitID = "codex"
				o.Credits = p.Limits.Credits
				for _, w := range []*Window{p.Limits.Primary, p.Limits.Secondary} {
					if w != nil && (w.Minutes == 300 || w.Minutes == 10080) {
						o.Windows = append(o.Windows, *w)
					}
				}
				sort.Slice(o.Windows, func(i, j int) bool { return o.Windows[i].Minutes < o.Windows[j].Minutes })
			}
			o.ID = EventID(o)
			probe := Dataset{Version: Version, Source: source, ExportedAt: d.ExportedAt, Observations: []Observation{o}}
			if probe.Validate() != nil {
				d.Incomplete = true
				continue
			}
			d.Observations = append(d.Observations, o)
		}
		if scanner.Err() != nil {
			d.Incomplete = true
		}
		return nil
	})
	if len(d.Observations) == 0 {
		d.Incomplete = true
	}
	d.ExportedAt = time.Now().UTC()
	return d, err
}
