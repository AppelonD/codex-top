package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/dj/codex-top/internal/codexlog"
	"github.com/dj/codex-top/internal/config"
	"github.com/dj/codex-top/internal/output"
	"github.com/dj/codex-top/internal/usage"
)

func main() {
	codexHome, err := config.FindCodexHome()
	if err != nil {
		fatal(err)
	}

	observations, err := codexlog.ReadObservations(filepath.Join(codexHome, "sessions"), os.Stderr)
	if err != nil {
		fatal(err)
	}

	if len(observations) == 0 {
		fatal(errors.New("no token_count events were found"))
	}

	dashboard := usage.BuildDashboard(observations)
	output.PrintDashboard(os.Stdout, dashboard)
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "codex-top: %v\n", err)
	os.Exit(1)
}
