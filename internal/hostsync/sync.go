package hostsync

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/dj/codex-top/internal/ledger"
)

var ErrBusy = errors.New("sync/export already running")

type Status struct {
	State          string    `json:"state"`
	Attempt        time.Time `json:"attempt_at"`
	LocalExport    time.Time `json:"local_export_at"`
	LastSuccess    time.Time `json:"last_success_at"`
	ReceivedExport time.Time `json:"received_export_at"`
	Peer           string    `json:"peer_source,omitempty"`
}

func ReadStatus(root string) (Status, error) {
	var s Status
	f, e := os.Open(filepath.Join(root, "state", "sync.json"))
	if os.IsNotExist(e) {
		s.State = "never-run"
		return s, nil
	}
	if e != nil {
		return s, fmt.Errorf("cannot read sync status")
	}
	defer f.Close()
	if e := decodeStatus(f, &s); e != nil {
		return s, e
	}
	return s, nil
}
func lock(root string) (func(), error) {
	dir := filepath.Join(root, "state")
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	f, e := os.OpenFile(filepath.Join(dir, "sync.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		f.Close()
		if errors.Is(e, syscall.EWOULDBLOCK) {
			return nil, ErrBusy
		}
		return nil, e
	}
	return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil
}
func retain(root, sessions, source string) (ledger.Dataset, error) {
	d, e := ledger.ReadLocal(sessions, source)
	if e != nil {
		return d, e
	}
	old, e := ledger.ReadDataset(filepath.Join(root, "exports", source+".json"))
	if e == nil {
		d, e = ledger.Merge(old, d)
	} else if os.IsNotExist(e) {
		e = nil
	}
	if e != nil {
		return d, fmt.Errorf("cannot validate retained local archive")
	}
	_, e = ledger.WriteExport(root, d)
	return d, e
}

// Export serializes with synchronization and retains already collected metadata.
func Export(root, sessions, source string) (ledger.Dataset, error) {
	release, e := lock(root)
	if e != nil {
		return ledger.Dataset{}, e
	}
	defer release()
	return retain(root, sessions, source)
}

type Fetch func(context.Context, Peer, string) error

// Run always persists local observations before attempting network I/O. Failed
// transfers never replace last-good imports; all errors returned are content-free.
func Run(ctx context.Context, root, sessions string, c Config, fetch Fetch) (Status, error) {
	if e := c.Validate(); e != nil {
		return Status{}, e
	}
	release, e := lock(root)
	if e != nil {
		if errors.Is(e, ErrBusy) {
			return Status{State: "busy"}, ErrBusy
		}
		return Status{State: "lock-error"}, fmt.Errorf("cannot acquire private sync lock")
	}
	defer release()
	s, e := ReadStatus(root)
	if e != nil {
		s = Status{}
	}
	previousPeer := s.Peer
	s.Attempt = time.Now().UTC()
	s.State = "local-error"
	s.Peer = ""
	if c.Peer != nil {
		s.Peer = c.Peer.Source
	}
	if previousPeer != s.Peer {
		s.LastSuccess = time.Time{}
		s.ReceivedExport = time.Time{}
	}
	finish := func(state string, cause error) (Status, error) {
		s.State = state
		if e := ledger.WritePrivateJSON(filepath.Join(root, "state", "sync.json"), s); e != nil {
			return s, fmt.Errorf("cannot persist sync status")
		}
		if cause != nil {
			return s, fmt.Errorf("sync: %s (local operation remains available)", state)
		}
		return s, nil
	}
	d, e := retain(root, sessions, c.Source)
	if e != nil {
		return finish("local-error", e)
	}
	s.LocalExport = d.ExportedAt
	if c.Peer == nil {
		return finish("local-only", nil)
	}
	deadline, cancel := context.WithTimeout(ctx, time.Duration(c.TimeoutSeconds)*time.Second)
	defer cancel()
	dir := filepath.Join(root, "imports")
	if e = os.MkdirAll(dir, 0700); e != nil {
		return finish("import-error", e)
	}
	f, e := os.CreateTemp(dir, ".incoming-*")
	if e != nil {
		return finish("import-error", e)
	}
	path := f.Name()
	f.Close()
	defer os.Remove(path)
	if fetch == nil {
		fetch = FetchRsync
	}
	if e = fetch(deadline, *c.Peer, path); e != nil {
		if deadline.Err() != nil {
			return finish("timeout", e)
		}
		return finish("peer-unavailable", e)
	}
	candidate, e := ledger.ReadDataset(path)
	if e != nil {
		return finish("invalid-peer-data", e)
	}
	if candidate.Source != c.Peer.Source {
		return finish("wrong-source", fmt.Errorf("source mismatch"))
	}
	if candidate.ExportedAt.After(time.Now().UTC().Add(5 * time.Minute)) {
		return finish("peer-clock-skew", fmt.Errorf("future snapshot"))
	}
	receivedAt := candidate.ExportedAt
	target := filepath.Join(dir, c.Peer.Source+".json")
	old, e := ledger.ReadDataset(target)
	if e == nil {
		candidate, e = ledger.Merge(old, candidate)
	} else if os.IsNotExist(e) {
		e = nil
	}
	if e != nil {
		return finish("invalid-retained-import", e)
	}
	if e = ledger.WritePrivateJSON(target, candidate); e != nil {
		return finish("import-error", e)
	}
	s.LastSuccess = time.Now().UTC()
	s.ReceivedExport = receivedAt
	return finish("ok", nil)
}
