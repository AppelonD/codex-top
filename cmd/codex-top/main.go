package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/dj/codex-top/internal/codexlog"
	"github.com/dj/codex-top/internal/config"
	"github.com/dj/codex-top/internal/history"
	"github.com/dj/codex-top/internal/output"
	"github.com/dj/codex-top/internal/usage"
)

func main() {
	watch := flag.Bool("watch", false, "refresh the dashboard every 5 seconds")
	flag.Parse()

	codexHome, err := config.FindCodexHome()
	if err != nil {
		fatal(err)
	}

	if !*watch {
		dashboard, err := readDashboard(codexHome)
		if err != nil {
			fatal(err)
		}
		output.PrintDashboard(os.Stdout, dashboard)
		return
	}

	watchDashboard(codexHome)
}

func readDashboard(codexHome string) (usage.Dashboard, error) {
	observations, err := codexlog.ReadObservations(filepath.Join(codexHome, "sessions"), os.Stderr)
	if err != nil {
		return usage.Dashboard{}, err
	}
	if len(observations) == 0 {
		return usage.Dashboard{}, errors.New("no token_count events were found")
	}

	store, err := history.NewDefaultStore()
	if err != nil {
		return usage.Dashboard{}, err
	}
	if _, err := store.RecordLatest(observations); err != nil {
		return usage.Dashboard{}, err
	}
	trends, err := store.Trends()
	if err != nil {
		return usage.Dashboard{}, err
	}
	return usage.BuildDashboard(observations, trends), nil
}

func watchDashboard(codexHome string) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		dashboard, err := readDashboard(codexHome)
		if err != nil {
			fmt.Fprintf(os.Stderr, "codex-top: %v\n", err)
		} else {
			output.ClearScreen(os.Stdout)
			output.PrintDashboard(os.Stdout, dashboard)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "codex-top: %v\n", err)
	os.Exit(1)
}
