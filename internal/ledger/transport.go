package ledger

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func DataHome() (string, error) {
	root := os.Getenv("XDG_DATA_HOME")
	if root == "" {
		h, e := os.UserHomeDir()
		if e != nil {
			return "", e
		}
		root = filepath.Join(h, ".local", "share")
	}
	return filepath.Join(root, "codex-top"), nil
}

// WriteExport writes local observations only, atomically, with private permissions.
func WriteExport(root string, d Dataset) (string, error) {
	if err := d.Validate(); err != nil {
		return "", err
	}
	path := filepath.Join(root, "exports", d.Source+".json")
	return path, WritePrivateJSON(path, d)
}

func ReadImport(r io.Reader) (Dataset, error) {
	var d Dataset
	limited := &io.LimitedReader{R: r, N: 128*1024*1024 + 1}
	dec := json.NewDecoder(limited)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return d, fmt.Errorf("invalid metadata export")
	}
	var extra any
	if dec.Decode(&extra) != io.EOF || limited.N <= 0 {
		return d, fmt.Errorf("trailing export data")
	}
	return d, d.Validate()
}
func ReadImports(root string) ([]Dataset, error) {
	paths, err := filepath.Glob(filepath.Join(root, "imports", "*.json"))
	if err != nil {
		return nil, err
	}
	var result []Dataset
	for _, p := range paths {
		f, e := os.Open(p)
		if e != nil {
			return nil, fmt.Errorf("cannot open metadata import")
		}
		d, e := ReadImport(f)
		f.Close()
		if e != nil {
			return nil, e
		}
		result = append(result, d)
	}
	return result, nil
}
