package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/dj/codex-top/internal/config"
	"github.com/dj/codex-top/internal/hostsync"
	"github.com/dj/codex-top/internal/ledger"
	"github.com/dj/codex-top/internal/output"
)

var version = "development"

func main() {
	watch := flag.Bool("watch", false, "refresh every 5 seconds")
	source := flag.String("source", "", "stable public-safe source ID (letters, digits, dot, underscore, hyphen)")
	export := flag.Bool("export", false, "write local metadata to private exports/<source>.json")
	combined := flag.Bool("combined", false, "include private imports/*.json")
	syncMode := flag.Bool("sync", false, "retain local metadata, then pull the configured peer (bounded)")
	statusMode := flag.Bool("status", false, "show private synchronization status without network access")
	trigger := flag.Bool("trigger", false, "queue background sync; informational/fail-open")
	showVersion := flag.Bool("version", false, "show build/source version")
	contextMode := flag.Bool("context", false, "read-only context window and compaction monitoring (CT-004/005)")
	metadata := flag.Bool("session-metadata", false, "opt-in unified session metadata view; no sync or state writes")
	metadataJSON := flag.Bool("metadata-json", false, "print unified analysis as JSON")
	metadataExport := flag.Bool("metadata-export", false, "explicitly write a shadow schema-v2 export (never active sync files)")
	since := flag.String("since", "", "unified analysis start (RFC3339 with offset)")
	until := flag.String("until", "", "unified analysis end (RFC3339 with offset)")
	var metadataImports, metadataIDs []string
	flag.Func("metadata-import", "read an additional v1/v2 metadata snapshot (repeatable)", func(s string) error { metadataImports = append(metadataImports, s); return nil })
	flag.Func("metadata-session", "select a pseudonymous session ID (repeatable)", func(s string) error { metadataIDs = append(metadataIDs, s); return nil })
	flag.Parse()
	if *contextMode {
		*metadata = true
	}
	if !*metadata && (*metadataJSON || *metadataExport || *since != "" || *until != "" || len(metadataImports) > 0 || len(metadataIDs) > 0) {
		fatal(fmt.Errorf("metadata options require --session-metadata"))
	}
	if flag.NArg() != 0 {
		fatal(fmt.Errorf("unexpected positional arguments"))
	}

	modes := 0
	for _, v := range []bool{*syncMode, *statusMode, *trigger, *showVersion, *metadata} {
		if v {
			modes++
		}
	}
	if modes > 1 || (modes > 0 && ((*watch && !*metadata) || *export || *combined)) {
		fatal(fmt.Errorf("incompatible modes"))
	}
	if *showVersion {
		fmt.Println("codex-top", version)
		return
	}
	if *trigger {
		if hostsync.Trigger(context.Background()) {
			fmt.Println("codex-top: sync queued (not a success confirmation)")
		} else {
			fmt.Println("codex-top: sync trigger unavailable; workflow may continue")
		}
		return
	}
	if *watch && *metadataExport {
		fatal(fmt.Errorf("metadata watch is read-only; export separately"))
	}
	if *watch && *export {
		fatal(fmt.Errorf("--watch and --export cannot be combined"))
	}
	cfg, cfgErr := hostsync.LoadConfig()
	if cfgErr != nil {
		if *syncMode {
			fatal(cfgErr)
		}
		fmt.Fprintln(os.Stderr, "codex-top: invalid configuration; using local source defaults")
		cfg = hostsync.DefaultConfig()
	}
	if *source != "" {
		cfg.Source = *source
	}
	if !ledger.ValidSource(cfg.Source) {
		fatal(fmt.Errorf("invalid source ID"))
	}
	home, err := config.FindCodexHome()
	if err != nil {
		fatal(err)
	}
	dataHome, err := ledger.DataHome()
	if err != nil {
		fatal(err)
	}
	if *metadata {
		if e := runMetadata(home, dataHome, cfg.Source, *since, *until, metadataImports, metadataIDs, *metadataJSON, *metadataExport, *contextMode, *watch); e != nil {
			fatal(e)
		}
		return
	}
	if *statusMode {
		s, e := hostsync.ReadStatus(dataHome)
		if e != nil {
			fatal(e)
		}
		json.NewEncoder(os.Stdout).Encode(s)
		return
	}
	if *syncMode {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		status, e := hostsync.Run(ctx, dataHome, filepath.Join(home, "sessions"), cfg, nil)
		fmt.Fprintln(os.Stdout, "Sync:", status.State)
		if e != nil {
			fatal(e)
		}
		return
	}
	run := func() error {
		sessions := filepath.Join(home, "sessions")
		var local ledger.Dataset
		var err error
		if *export {
			local, err = hostsync.Export(dataHome, sessions, cfg.Source)
		} else {
			local, err = ledger.ReadLocal(sessions, cfg.Source)
		}
		if err != nil {
			return err
		}
		datasets := []ledger.Dataset{local}
		if !*export {
			retained, e := ledger.ReadDataset(filepath.Join(dataHome, "exports", cfg.Source+".json"))
			if e == nil {
				datasets = append(datasets, retained)
			} else if !os.IsNotExist(e) {
				datasets[0].Incomplete = true
				fmt.Fprintln(os.Stderr, "codex-top: retained local metadata unavailable; live data only")
			}
		}
		if *combined {
			imports, e := ledger.ReadImports(dataHome)
			if e != nil {
				datasets[0].Incomplete = true
				fmt.Fprintln(os.Stderr, "codex-top: imports unavailable/invalid; local view remains available")
			} else {
				datasets = append(datasets, imports...)
			}
		}
		now := time.Now()
		report := ledger.Aggregate(datasets, now)
		if *watch {
			output.ClearScreen(os.Stdout)
		}
		output.PrintReport(os.Stdout, report, now)
		if s, e := hostsync.ReadStatus(dataHome); e == nil {
			last := "never"
			if !s.LastSuccess.IsZero() {
				last = s.LastSuccess.Format(time.RFC3339)
			}
			fmt.Fprintf(os.Stdout, "Sync: %s; last successful pull: %s (not usage freshness)\n", s.State, last)
		}
		return nil
	}

	if !*watch {
		if err := run(); err != nil {
			fatal(err)
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		if err := run(); err != nil {
			fmt.Fprintln(os.Stderr, "codex-top:", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func fatal(err error) { fmt.Fprintln(os.Stderr, "codex-top:", err); os.Exit(1) }
