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
	dir := filepath.Join(root, "exports")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, ".export-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(d)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, d.Source+".json")
	return path, os.Rename(f.Name(), path)
}
func ReadImport(r io.Reader) (Dataset, error) {
	var d Dataset
	dec := json.NewDecoder(io.LimitReader(r, 128*1024*1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return d, fmt.Errorf("invalid metadata export")
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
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
