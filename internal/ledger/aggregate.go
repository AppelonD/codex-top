package ledger

import (
	"encoding/json"
	"sort"
	"time"
)

const StaleAfter = 15 * time.Minute

type SourceUsage struct {
	Source     string
	Tokens     Tokens
	Incomplete bool
	ObservedAt time.Time
}
type Quota struct {
	Window   Window
	At       time.Time
	Source   string
	Stale    bool
	Conflict bool
}
type CreditObservation struct {
	Credits  Credits
	At       time.Time
	Source   string
	Stale    bool
	Conflict bool
}
type Report struct {
	Sources    []SourceUsage
	Total      Tokens
	Incomplete bool
	Shared     bool
	Conflict   bool
	Quotas     map[int64]Quota
	Credits    *CreditObservation
}
type sourced struct {
	O      Observation
	Source string
}

func tokenID(o Observation) string {
	b, _ := json.Marshal(struct {
		At          time.Time
		Total, Last *Tokens
	}{o.At, o.Total, o.Last})
	return Hash(string(b))
}

// Aggregate computes a lower bound when the first cumulative baseline is missing.
// Time-zone day boundaries are supplied by now; export timestamps remain UTC.
func Aggregate(data []Dataset, now time.Time) Report {
	r := Report{Quotas: make(map[int64]Quota)}
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	end := start.AddDate(0, 0, 1)
	inDay := func(at time.Time) bool { return !at.Before(start) && at.Before(end) && !at.After(now) }
	sources := map[string]*SourceUsage{}
	sessions := map[string][]sourced{}
	accounts := map[string]string{}
	quotaAccounts := map[int64]string{}
	creditAccount := ""
	var all []sourced
	for _, d := range data {
		s := sources[d.Source]
		if s == nil {
			s = &SourceUsage{Source: d.Source}
			sources[d.Source] = s
		}
		s.Incomplete = s.Incomplete || d.Incomplete
		for _, o := range d.Observations {
			if o.At.After(now) {
				s.Incomplete = true
				continue
			}
			if o.At.After(s.ObservedAt) {
				s.ObservedAt = o.At
			}
			v := sourced{o, d.Source}
			all = append(all, v)
			if o.Total != nil {
				sessions[o.Session] = append(sessions[o.Session], v)
			} else if inDay(o.At) {
				s.Incomplete = true
			}
		}
	}
	// Lexicographic source attribution makes shared observations deterministic.
	less := func(a, b sourced) bool {
		if !a.O.At.Equal(b.O.At) {
			return a.O.At.Before(b.O.At)
		}
		if a.Source != b.Source {
			return a.Source < b.Source
		}
		return a.O.ID < b.O.ID
	}
	sort.Slice(all, func(i, j int) bool { return less(all[i], all[j]) })
	for _, v := range all {
		o := v.O
		if o.LimitID != "codex" {
			continue
		}
		if o.Account != "" {
			accounts[v.Source] = o.Account
		}
		for _, w := range o.Windows {
			quotaAccounts[w.Minutes] = o.Account
			prev, ok := r.Quotas[w.Minutes]
			conflict := ok && o.At.Equal(prev.At) && (prev.Conflict || prev.Window != w)
			r.Quotas[w.Minutes] = Quota{w, o.At, v.Source, now.Sub(o.At) > StaleAfter || w.Reset <= now.Unix(), conflict}
		}
		if o.Credits != nil {
			creditAccount = o.Account
			conflict := false
			if r.Credits != nil {
				a, _ := json.Marshal(r.Credits.Credits)
				b, _ := json.Marshal(o.Credits)
				conflict = o.At.Equal(r.Credits.At) && (r.Credits.Conflict || string(a) != string(b))
			}
			r.Credits = &CreditObservation{*o.Credits, o.At, v.Source, now.Sub(o.At) > StaleAfter, conflict}
		}
	}
	accountIDs := map[string]bool{}
	for _, a := range accounts {
		if a != "" {
			accountIDs[a] = true
		}
	}
	for _, a := range quotaAccounts {
		if a != "" {
			accountIDs[a] = true
		}
	}
	if creditAccount != "" {
		accountIDs[creditAccount] = true
	}
	if len(accountIDs) > 1 {
		r.Conflict = true
	}
	type contribution struct {
		Tokens    Tokens
		Source    string
		Uncertain bool
	}
	contributions := map[string]contribution{}
	keys := make([]string, 0, len(sessions))
	for k := range sessions {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		events := sessions[key]
		sort.Slice(events, func(i, j int) bool { return less(events[i], events[j]) })
		var prev *Tokens
		var prevAt time.Time
		seen := map[string]string{}
		for _, v := range events {
			o := v.O
			id := tokenID(o)
			if owner, ok := seen[id]; ok {
				if owner != v.Source {
					r.Shared = true
				}
				continue
			}
			seen[id] = v.Source
			t := *o.Total
			delta := Tokens{}
			uncertain := false
			if prev == nil {
				if o.Last != nil {
					delta = *o.Last
					uncertain = t != delta
				} else {
					uncertain = true
				}
			} else if t == *prev {
				continue // quota updates and repeated last-usage snapshots add no tokens
			} else {
				delta = t.Sub(*prev)
				if !delta.Valid() || o.At.Equal(prevAt) {
					if o.At.Equal(prevAt) && inDay(o.At) {
						r.Conflict = true
					}
					uncertain = true
					delta = Tokens{}
					if o.Last != nil {
						delta = *o.Last
					}
				}
			}
			copyTotal := t
			prev = &copyTotal
			prevAt = o.At
			if !inDay(o.At) {
				continue
			}
			if uncertain {
				sources[v.Source].Incomplete = true
			}
			if existing, ok := contributions[id]; ok {
				if existing.Source != v.Source {
					r.Shared = true
				}
				if existing.Tokens != delta {
					r.Conflict = true
					existing.Uncertain = true
				}
				// Prefer a conservative contribution if fork baselines disagree.
				if delta.Total < existing.Tokens.Total {
					existing.Tokens = delta
				}
				if v.Source < existing.Source {
					existing.Source = v.Source
				}
				existing.Uncertain = existing.Uncertain || uncertain
				contributions[id] = existing
			} else {
				contributions[id] = contribution{delta, v.Source, uncertain}
			}
		}
	}
	for _, v := range contributions {
		s := sources[v.Source]
		s.Tokens = s.Tokens.Add(v.Tokens)
		s.Incomplete = s.Incomplete || v.Uncertain
		r.Total = r.Total.Add(v.Tokens)
	}
	names := make([]string, 0, len(sources))
	for k := range sources {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		s := sources[k]
		if s.ObservedAt.Before(start) {
			s.Incomplete = true
		}
		r.Sources = append(r.Sources, *s)
		r.Incomplete = r.Incomplete || s.Incomplete
	}
	if len(sources) == 0 {
		r.Incomplete = true
	}
	for _, q := range r.Quotas {
		r.Conflict = r.Conflict || q.Conflict
	}
	if r.Credits != nil {
		r.Conflict = r.Conflict || r.Credits.Conflict
	}
	return r
}
