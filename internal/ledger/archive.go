package ledger

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
)

// ReadDataset reads only the validated transport schema, never raw session data.
func ReadDataset(path string) (Dataset, error) {
	f, err := os.Open(path)
	if err != nil {
		return Dataset{}, err
	}
	defer f.Close()
	return ReadImport(f)
}

// Merge preserves all observed metadata from the same source, including logs
// which have since disappeared. It never asserts that missing coverage healed.
func Merge(a, b Dataset) (Dataset, error) {
	if err := a.Validate(); err != nil {
		return b, err
	}
	if err := b.Validate(); err != nil {
		return b, err
	}
	if a.Source != b.Source {
		return b, fmt.Errorf("source mismatch")
	}
	result := b
	result.Incomplete = a.Incomplete || b.Incomplete
	if a.ExportedAt.After(result.ExportedAt) {
		result.ExportedAt = a.ExportedAt
	}
	seen := make(map[string]Observation)
	for _, d := range []Dataset{a, b} {
		for _, o := range d.Observations {
			seen[o.Session+":"+o.Account+":"+o.ID] = o
		}
	}
	result.Observations = make([]Observation, 0, len(seen))
	for _, o := range seen {
		result.Observations = append(result.Observations, o)
	}
	sort.Slice(result.Observations, func(i, j int) bool {
		a, b := result.Observations[i], result.Observations[j]
		if !a.At.Equal(b.At) {
			return a.At.Before(b.At)
		}
		if a.Session != b.Session {
			return a.Session < b.Session
		}
		if a.Account != b.Account {
			return a.Account < b.Account
		}
		return a.ID < b.ID
	})
	return result, nil
}

// WritePrivateJSON publishes on the destination filesystem, with private modes.
func WritePrivateJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".metadata-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	encErr := json.NewEncoder(&boundedWriter{w: f, remaining: 128 * 1024 * 1024}).Encode(value)
	if encErr == nil {
		encErr = f.Sync()
	}
	closeErr := f.Close()
	if encErr != nil {
		return encErr
	}
	if closeErr != nil {
		return closeErr
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

// Keep retained/merged snapshots readable by the same bounded importer.
type boundedWriter struct {
	w         io.Writer
	remaining int64
}

func (w *boundedWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.remaining {
		return 0, fmt.Errorf("metadata exceeds 128 MiB limit")
	}
	n, e := w.w.Write(p)
	w.remaining -= int64(n)
	return n, e
}
