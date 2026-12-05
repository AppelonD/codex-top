// Package ledger contains only transport-safe technical usage metadata.
package ledger

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"time"
)

const Version = 1

type Tokens struct {
	Input     int64 `json:"input_tokens"`
	Cached    int64 `json:"cached_input_tokens"`
	Output    int64 `json:"output_tokens"`
	Reasoning int64 `json:"reasoning_output_tokens"`
	Total     int64 `json:"total_tokens"`
}

func (t Tokens) Add(u Tokens) Tokens {
	return Tokens{t.Input + u.Input, t.Cached + u.Cached, t.Output + u.Output, t.Reasoning + u.Reasoning, t.Total + u.Total}
}
func (t Tokens) Sub(u Tokens) Tokens {
	return Tokens{t.Input - u.Input, t.Cached - u.Cached, t.Output - u.Output, t.Reasoning - u.Reasoning, t.Total - u.Total}
}
func (t Tokens) Valid() bool {
	return t.Total >= 0 && t.Input >= 0 && t.Cached >= 0 && t.Cached <= t.Input && t.Output >= 0 && t.Reasoning >= 0 && t.Reasoning <= t.Output && t.Total == t.Input+t.Output
}

type Window struct {
	Minutes int64   `json:"window_minutes"`
	Used    float64 `json:"used_percent"`
	Reset   int64   `json:"resets_at"`
}
type Credits struct {
	Has       bool    `json:"has_credits"`
	Unlimited bool    `json:"unlimited"`
	Balance   *string `json:"balance,omitempty"`
}
type Observation struct {
	ID      string    `json:"id"`
	Session string    `json:"session"`
	Account string    `json:"account,omitempty"`
	At      time.Time `json:"timestamp"`
	Total   *Tokens   `json:"total_token_usage,omitempty"`
	Last    *Tokens   `json:"last_token_usage,omitempty"`
	LimitID string    `json:"limit_id,omitempty"`
	Windows []Window  `json:"windows,omitempty"`
	Credits *Credits  `json:"credits,omitempty"`
}
type Dataset struct {
	Version      int           `json:"version"`
	Source       string        `json:"source_id"`
	ExportedAt   time.Time     `json:"exported_at"`
	Incomplete   bool          `json:"incomplete"`
	Observations []Observation `json:"observations"`
}

var sourcePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
var balancePattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

func ValidSource(s string) bool { return sourcePattern.MatchString(s) }
func Hash(s string) string {
	b := sha256.Sum256([]byte("codex-top-v1:" + s))
	return hex.EncodeToString(b[:])
}

// EventID deliberately excludes session/account: copied fork prefixes retain identity.
func EventID(o Observation) string {
	o.ID = ""
	o.Session = ""
	o.Account = ""
	b, _ := json.Marshal(o)
	return Hash(string(b))
}
func validHash(s string) bool { b, e := hex.DecodeString(s); return e == nil && len(b) == 32 }
func (d Dataset) Validate() error {
	if d.Version != Version || !ValidSource(d.Source) || d.ExportedAt.IsZero() || d.ExportedAt.Location() != time.UTC {
		return fmt.Errorf("invalid export header or unsupported version")
	}
	for _, o := range d.Observations {
		if !validHash(o.ID) || !validHash(o.Session) || (o.Account != "" && !validHash(o.Account)) || o.At.IsZero() || o.At.Location() != time.UTC || o.ID != EventID(o) {
			return fmt.Errorf("invalid observation identity or UTC timestamp")
		}
		if o.Total != nil && !o.Total.Valid() || o.Last != nil && !o.Last.Valid() {
			return fmt.Errorf("invalid token counters")
		}
		if o.LimitID != "" && o.LimitID != "codex" {
			return fmt.Errorf("unsupported limit ID")
		}
		for _, w := range o.Windows {
			if (w.Minutes != 300 && w.Minutes != 10080) || math.IsNaN(w.Used) || math.IsInf(w.Used, 0) || w.Used < 0 || w.Used > 100 || w.Reset <= 0 {
				return fmt.Errorf("invalid quota window")
			}
		}
		if o.Credits != nil && o.Credits.Balance != nil {
			if !validBalance(*o.Credits.Balance) {
				return fmt.Errorf("invalid credits balance")
			}
		}
	}
	return nil
}
func validBalance(s string) bool {
	return len(s) <= 64 && balancePattern.MatchString(s)
}
