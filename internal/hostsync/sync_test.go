package hostsync

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dj/codex-top/internal/ledger"
)

func synthetic(source string, n int64, at time.Time) ledger.Dataset {
	tok := &ledger.Tokens{Input: n * 8, Cached: n * 4, Output: n * 2, Reasoning: n, Total: n * 10}
	o := ledger.Observation{Session: ledger.Hash(source), At: at, Total: tok, Last: tok}
	o.ID = ledger.EventID(o)
	return ledger.Dataset{Version: 1, Source: source, ExportedAt: at, Observations: []ledger.Observation{o}}
}
func testConfig() Config {
	return Config{Source: "local", TimeoutSeconds: 1, Peer: &Peer{Host: "peer", Source: "peer", ExportPath: ".local/share/codex-top/exports/peer.json"}}
}
func incoming(d ledger.Dataset) Fetch {
	return func(_ context.Context, _ Peer, path string) error { return ledger.WritePrivateJSON(path, d) }
}
func TestOfflineRecoveryAndRetainedMetadata(t *testing.T) {
	root := t.TempDir()
	sessions := filepath.Join(root, "missing-sessions")
	c := testConfig()
	at := time.Now().UTC().Add(-time.Minute)
	// A previously collected local snapshot survives unavailable/deleted raw logs.
	local := synthetic("local", 2, at)
	if _, e := ledger.WriteExport(root, local); e != nil {
		t.Fatal(e)
	}
	peer := synthetic("peer", 3, at)
	s, e := Run(context.Background(), root, sessions, c, incoming(peer))
	if e != nil || s.State != "ok" {
		t.Fatalf("initial: %s %v", s.State, e)
	}
	path := filepath.Join(root, "imports", "peer.json")
	before, _ := os.ReadFile(path)
	fail := func(_ context.Context, _ Peer, path string) error {
		os.WriteFile(path, []byte("partial secret raw content"), 0600)
		return errors.New("private remote diagnostic")
	}
	s, e = Run(context.Background(), root, sessions, c, fail)
	if e == nil || s.State != "peer-unavailable" || s.LastSuccess.IsZero() || s.LocalExport.IsZero() || strings.Contains(e.Error(), "private") {
		t.Fatal("offline handling failed")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("damaged last-good import")
	}
	retained, e := ledger.ReadDataset(filepath.Join(root, "exports", "local.json"))
	if e != nil || len(retained.Observations) != 1 {
		t.Fatal("lost retained local metadata")
	}
	next := synthetic("peer", 5, at.Add(30*time.Second))
	// The next observation is cumulative; last usage is the increment.
	next.Observations[0].Last = synthetic("unused", 2, at).Observations[0].Last
	next.Observations[0].ID = ledger.EventID(next.Observations[0])
	if _, e = Run(context.Background(), root, sessions, c, incoming(next)); e != nil {
		t.Fatal(e)
	}
	if _, e = Run(context.Background(), root, sessions, c, incoming(peer)); e != nil {
		t.Fatal(e)
	} // out of order
	if _, e = Run(context.Background(), root, sessions, c, incoming(next)); e != nil {
		t.Fatal(e)
	} // duplicate
	imported, e := ledger.ReadDataset(path)
	if e != nil {
		t.Fatal(e)
	}
	report := ledger.Aggregate([]ledger.Dataset{retained, imported}, time.Now())
	if report.Total.Total != 70 {
		t.Fatalf("recovery/dedup total=%d want 70", report.Total.Total)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatal("nonprivate import")
	}
	entries, _ := os.ReadDir(filepath.Join(root, "imports"))
	if len(entries) != 1 {
		t.Fatal("partial transfer left behind")
	}
}
func TestBadPeerAndTimeoutPreserveLastGood(t *testing.T) {
	for _, kind := range []string{"invalid", "wrong-source", "future", "timeout"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			c := testConfig()
			d := synthetic("peer", 1, time.Now().UTC().Add(-time.Minute))
			Run(context.Background(), root, "missing", c, incoming(d))
			path := filepath.Join(root, "imports", "peer.json")
			before, _ := os.ReadFile(path)
			fetch := incoming(d)
			switch kind {
			case "invalid":
				fetch = func(_ context.Context, _ Peer, p string) error {
					return os.WriteFile(p, []byte(`{"prompt":"never import this"}`), 0600)
				}
			case "wrong-source":
				fetch = incoming(synthetic("other", 1, d.ExportedAt))
			case "future":
				fetch = incoming(synthetic("peer", 1, time.Now().UTC().Add(time.Hour)))
			case "timeout":
				fetch = func(ctx context.Context, _ Peer, _ string) error { <-ctx.Done(); return ctx.Err() }
			}
			ctx := context.Background()
			if kind == "timeout" {
				cancelCtx, cancel := context.WithTimeout(ctx, 10*time.Millisecond)
				defer cancel()
				ctx = cancelCtx
			}
			s, e := Run(ctx, root, "missing", c, fetch)
			if e == nil || s.State == "ok" {
				t.Fatal("accepted failed transfer")
			}
			after, _ := os.ReadFile(path)
			if string(before) != string(after) {
				t.Fatal("replaced last-good on failure")
			}
		})
	}
}
func TestLockAndLocalOnly(t *testing.T) {
	root := t.TempDir()
	release, e := lock(root)
	if e != nil {
		t.Fatal(e)
	}
	_, e = Run(context.Background(), root, "missing", testConfig(), nil)
	if !errors.Is(e, ErrBusy) {
		t.Fatal("concurrent sync was allowed")
	}
	release()
	c := testConfig()
	c.Peer = nil
	s, e := Run(context.Background(), root, "missing", c, func(context.Context, Peer, string) error { t.Fatal("local-only contacted network"); return nil })
	if e != nil || s.State != "local-only" {
		t.Fatal("local-only failed")
	}
	stored, e := ReadStatus(root)
	if e != nil || stored.State != s.State {
		t.Fatal("status not persisted")
	}
}
func TestTransportAndConfiguration(t *testing.T) {
	c := testConfig()
	args := strings.Join(rsyncArgs(*c.Peer, "destination"), " ")
	for _, v := range []string{"StrictHostKeyChecking=yes", "BatchMode=yes", "UpdateHostKeys=no", "--max-size=128m", "--timeout=10", "peer:.local/share"} {
		if !strings.Contains(args, v) {
			t.Fatalf("missing security option %s", v)
		}
	}
	for _, arg := range rsyncArgs(*c.Peer, "destination") {
		if arg == "--protect-args" || arg == "--secluded-args" || arg == "-s" {
			t.Fatal("secluded arguments bypass restricted server path inspection")
		}
	}
	for _, host := range []string{"-oProxyCommand=bad", "peer;bad", "peer\nbad"} {
		c := testConfig()
		c.Peer.Host = host
		if c.Validate() == nil {
			t.Fatal("unsafe host accepted")
		}
	}
	for _, path := range []string{"../exports/peer.json", "/exports/other.json", "/exports/peer.json;bad", "/space path/peer.json", "/$(id)/peer.json", "/`id`/peer.json", "/exports/*/peer.json", "/exports\n/peer.json", "-option/peer.json"} {
		c := testConfig()
		c.Peer.ExportPath = path
		if c.Validate() == nil {
			t.Fatal("unsafe path accepted")
		}
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	os.MkdirAll(filepath.Join(dir, "codex-top"), 0700)
	os.WriteFile(filepath.Join(dir, "codex-top", "config.json"), []byte(`{"source_id":"local","timeout_seconds":3}`), 0600)
	loaded, e := LoadConfig()
	if e != nil || loaded.Source != "local" || loaded.TimeoutSeconds != 3 {
		t.Fatal("config load failed")
	}
}
func TestTriggerDoesNotReadLogsOrContactPeer(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "systemctl")
	os.WriteFile(script, []byte("#!/bin/sh\n[ \"$*\" = '--user start --no-block codex-top-sync.service' ]\n"), 0700)
	t.Setenv("PATH", dir)
	if !Trigger(context.Background()) {
		t.Fatal("trigger contract incorrect")
	}
	os.WriteFile(script, []byte("#!/bin/sh\nexit 1\n"), 0700)
	if Trigger(context.Background()) {
		t.Fatal("missing-service trigger not reported")
	}
}

func TestRealSubprocessDeadlines(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "rsync"), []byte("#!/bin/sh\n/bin/sleep 30 &\nprintf '%s' \"$!\" > \"$TEST_CHILD_PID\"\nwait\n"), 0700)
	os.WriteFile(filepath.Join(dir, "systemctl"), []byte("#!/bin/sh\nexec /bin/sleep 30\n"), 0700)
	t.Setenv("PATH", dir)
	pidFile := filepath.Join(dir, "child.pid")
	t.Setenv("TEST_CHILD_PID", pidFile)
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	started := time.Now()
	if FetchRsync(ctx, *testConfig().Peer, filepath.Join(dir, "received")) == nil {
		t.Fatal("deadline ignored")
	}
	if time.Since(started) > 2*time.Second {
		t.Fatal("transport deadline blocked")
	}
	pid, e := os.ReadFile(pidFile)
	if e != nil {
		t.Fatal("fake SSH child did not start")
	}
	for i := 0; i < 100; i++ {
		stat, e := os.ReadFile("/proc/" + string(pid) + "/stat")
		if os.IsNotExist(e) || (e == nil && strings.Contains(string(stat), ") Z ")) {
			break
		}
		if i == 99 {
			t.Fatal("SSH subprocess survived timeout")
		}
		time.Sleep(10 * time.Millisecond)
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel2()
	if Trigger(ctx2) {
		t.Fatal("trigger ignored dispatch deadline")
	}
}
