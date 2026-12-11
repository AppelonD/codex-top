package sessionmeta

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"syscall"

	"github.com/dj/codex-top/internal/ledger"
)

// Decode accepts existing v1 snapshots without inventing identities/relations.
// v1 remains the default application's and running synchronizer's schema.
func Decode(r io.Reader) (Dataset, error) {
	b, e := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if e != nil || len(b) > MaxBytes {
		return Dataset{}, fmt.Errorf("unified metadata exceeds limit or cannot be read")
	}
	var h struct {
		Version int `json:"version"`
	}
	if json.Unmarshal(b, &h) != nil {
		return Dataset{}, fmt.Errorf("invalid metadata header")
	}
	if h.Version == 1 {
		v, e := ledger.ReadImport(bytes.NewReader(b))
		if e != nil {
			return Dataset{}, e
		}
		return FromV1(v)
	}
	if h.Version != Version {
		return Dataset{}, fmt.Errorf("unsupported metadata schema")
	}
	var d Dataset
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if dec.Decode(&d) != nil {
		return d, fmt.Errorf("invalid unified metadata")
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		return d, fmt.Errorf("trailing metadata")
	}
	return d, d.Validate()
}
func FromV1(v ledger.Dataset) (Dataset, error) {
	if e := v.Validate(); e != nil {
		return Dataset{}, e
	}
	d := Dataset{Version: Version, Source: v.Source, ExportedAt: v.ExportedAt, Incomplete: v.Incomplete, Quality: []string{"legacy_import"}}
	sessions := map[string]bool{}
	for _, o := range v.Observations {
		if !sessions[o.Session] {
			d.Sessions = append(d.Sessions, Session{ID: o.Session, Role: "unknown"})
			sessions[o.Session] = true
		}
		r := Record{At: o.At.UTC(), Session: o.Session, Kind: "usage", Provenance: "token_count", Usage: &Usage{Stream: "legacy", Request: o.Last, Thread: o.Total}}
		r.ID = RecordID(r)
		d.Records = append(d.Records, r)
		if o.LimitID == "codex" {
			r = Record{At: o.At.UTC(), Session: o.Session, Kind: "account", Provenance: "token_count", Account: &Account{ID: o.Account, LimitID: o.LimitID, Windows: o.Windows, Credits: o.Credits}}
			r.ID = RecordID(r)
			d.Records = append(d.Records, r)
		}
	}
	sort.Slice(d.Sessions, func(i, j int) bool { return d.Sessions[i].ID < d.Sessions[j].ID })
	return d, d.Validate()
}

// Write publishes only an explicit shadow v2 export, never active exports/imports.
func Write(root string, d Dataset) (string, error) {
	if e := d.Validate(); e != nil {
		return "", e
	}
	for _, dir := range []string{filepath.Join(root, "metadata-v2"), filepath.Join(root, "metadata-v2", "exports")} {
		info, e := os.Lstat(dir)
		if e != nil && !os.IsNotExist(e) {
			return "", fmt.Errorf("cannot inspect shadow export directory")
		}
		if e == nil && (info.Mode()&os.ModeSymlink != 0 || !info.IsDir()) {
			return "", fmt.Errorf("shadow export directory must not be a symlink or file")
		}
	}
	shadow := filepath.Join(root, "metadata-v2")
	if e := os.MkdirAll(shadow, 0700); e != nil {
		return "", fmt.Errorf("cannot create shadow directory")
	}
	lock, e := os.OpenFile(filepath.Join(shadow, "write.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return "", fmt.Errorf("cannot open shadow lock")
	}
	defer lock.Close()
	if e := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		return "", fmt.Errorf("shadow export already running or lock unavailable")
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	path := filepath.Join(root, "metadata-v2", "exports", d.Source+".json")
	if f, e := os.Open(path); e == nil {
		old, e := Decode(f)
		f.Close()
		if e != nil {
			return "", e
		}
		d, e = Merge(old, d)
		if e != nil {
			return "", e
		}
	} else if !os.IsNotExist(e) {
		return "", fmt.Errorf("cannot read retained shadow metadata")
	}
	return path, ledger.WritePrivateJSON(path, d)
}

// Merge retains observations for one source. Conflicting session relationships
// are rejected; differing response records are retained for Analyze to flag.
func Merge(a, b Dataset) (Dataset, error) {
	if e := a.Validate(); e != nil {
		return b, e
	}
	if e := b.Validate(); e != nil {
		return b, e
	}
	if a.Source != b.Source {
		return b, fmt.Errorf("cannot merge different source archives")
	}
	result := b
	result.Incomplete = a.Incomplete || b.Incomplete
	if a.ExportedAt.After(result.ExportedAt) {
		result.ExportedAt = a.ExportedAt
	}
	result.Quality = append([]string{}, a.Quality...)
	for _, q := range b.Quality {
		note(&result.Quality, q)
	}
	sort.Strings(result.Quality)
	sessions := map[string]Session{}
	records := map[string]Record{}
	for _, d := range []Dataset{a, b} {
		for _, s := range d.Sessions {
			if old, ok := sessions[s.ID]; ok {
				if old.Parent != "" && s.Parent != "" && old.Parent != s.Parent {
					return b, fmt.Errorf("conflicting session parent")
				}
				if s.Parent == "" {
					s.Parent = old.Parent
				}
				if old.Role != "unknown" && s.Role != "unknown" && old.Role != s.Role {
					return b, fmt.Errorf("conflicting session role")
				}
				if s.Role == "unknown" {
					s.Role = old.Role
				}
			}
			sessions[s.ID] = s
		}
		for _, r := range d.Records {
			records[r.ID] = r
		}
	}
	result.Sessions = nil
	result.Records = nil
	for _, s := range sessions {
		result.Sessions = append(result.Sessions, s)
	}
	for _, r := range records {
		result.Records = append(result.Records, r)
	}
	sort.Slice(result.Sessions, func(i, j int) bool { return result.Sessions[i].ID < result.Sessions[j].ID })
	sort.Slice(result.Records, func(i, j int) bool {
		a, b := result.Records[i], result.Records[j]
		if !a.At.Equal(b.At) {
			return a.At.Before(b.At)
		}
		return a.ID < b.ID
	})
	return result, result.Validate()
}
