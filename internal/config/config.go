package config

import (
	"fmt"
	"os"
	"path/filepath"
)

func FindCodexHome() (string, error) {
	if value := os.Getenv("CODEX_HOME"); value != "" {
		return value, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}

	return filepath.Join(home, ".codex"), nil
}
