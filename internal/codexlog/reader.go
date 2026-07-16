package codexlog

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func ReadObservations(root string, warnings io.Writer) ([]Observation, error) {
	if warnings == nil {
		warnings = io.Discard
	}

	var observations []Observation
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".jsonl") {
			return nil
		}

		fileObservations, err := readSessionFile(path)
		if err != nil {
			fmt.Fprintf(warnings, "warning: could not read %s: %v\n", path, err)
			return nil
		}

		observations = append(observations, fileObservations...)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk sessions directory: %w", err)
	}

	return observations, nil
}

func readSessionFile(path string) ([]Observation, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var observations []Observation
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)

	for scanner.Scan() {
		line := scanner.Bytes()
		if !strings.Contains(string(line), `"token_count"`) {
			continue
		}

		var event Event
		if err := json.Unmarshal(line, &event); err != nil || event.Type != "event_msg" {
			continue
		}

		var payload TokenCountPayload
		if err := json.Unmarshal(event.Payload, &payload); err != nil || payload.Type != "token_count" {
			continue
		}

		timestamp, err := time.Parse(time.RFC3339Nano, event.Timestamp)
		if err != nil {
			continue
		}

		observations = append(observations, Observation{
			Timestamp: timestamp.Local(),
			Payload:   payload,
			File:      path,
		})
	}

	if err := scanner.Err(); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}

	return observations, nil
}
