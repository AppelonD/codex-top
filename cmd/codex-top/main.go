package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/dj/codex-top/internal/config"
	"github.com/dj/codex-top/internal/ledger"
	"github.com/dj/codex-top/internal/output"
)

func main() {
	host, _ := os.Hostname()
	host = strings.SplitN(host, ".", 2)[0]
	watch := flag.Bool("watch", false, "refresh every 5 seconds")
	source := flag.String("source", host, "stable public-safe source ID (letters, digits, dot, underscore, hyphen)")
	export := flag.Bool("export", false, "write local metadata to private exports/<source>.json")
	combined := flag.Bool("combined", false, "include private imports/*.json")
	flag.Parse()
	if flag.NArg() != 0 {
		fatal(fmt.Errorf("unexpected positional arguments"))
	}
	if *watch && *export {
		fatal(fmt.Errorf("--watch and --export cannot be combined"))
	}
	home, err := config.FindCodexHome()
	if err != nil {
		fatal(err)
	}
	dataHome, err := ledger.DataHome()
	if err != nil {
		fatal(err)
	}
	run := func() error {
		local, err := ledger.ReadLocal(filepath.Join(home, "sessions"), *source)
		if err != nil {
			return err
		}
		if *export {
			path, err := ledger.WriteExport(dataHome, local)
			if err != nil {
				return err
			}
			fmt.Fprintln(os.Stdout, "Exported local metadata:", path)
		}
		datasets := []ledger.Dataset{local}
		if *combined {
			imports, err := ledger.ReadImports(dataHome)
			if err != nil {
				return err
			}
			datasets = append(datasets, imports...)
		}
		now := time.Now()
		report := ledger.Aggregate(datasets, now)
		if *watch {
			output.ClearScreen(os.Stdout)
		}
		output.PrintReport(os.Stdout, report, now)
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
