// Package hostsync implements bounded, pull-only, private metadata synchronization.
package hostsync

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dj/codex-top/internal/ledger"
)

type Peer struct {
	Host       string `json:"ssh_host"`
	Source     string `json:"source_id"`
	ExportPath string `json:"export_path"`
}
type Config struct {
	Source         string `json:"source_id"`
	Peer           *Peer  `json:"peer,omitempty"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

var hostPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,253}$`)
var pathPattern = regexp.MustCompile(`^[A-Za-z0-9_/.-]+$`)

func (c Config) Validate() error {
	if !ledger.ValidSource(c.Source) || c.TimeoutSeconds < 1 || c.TimeoutSeconds > 30 {
		return fmt.Errorf("invalid source or timeout (1-30 seconds)")
	}
	if p := c.Peer; p != nil {
		// Deliberately narrow SSH alias and path syntax; never execute a shell locally.
		if !hostPattern.MatchString(p.Host) || !ledger.ValidSource(p.Source) || p.Source == c.Source || !pathPattern.MatchString(p.ExportPath) || strings.HasPrefix(p.ExportPath, "-") || strings.Contains(p.ExportPath, " ") || !strings.HasSuffix(p.ExportPath, "/"+p.Source+".json") {
			return fmt.Errorf("invalid peer configuration")
		}
		for _, part := range strings.Split(p.ExportPath, "/") {
			if part == ".." {
				return fmt.Errorf("parent traversal is not allowed")
			}
		}
	}
	return nil
}
func DefaultConfig() Config {
	host, _ := os.Hostname()
	host = strings.SplitN(host, ".", 2)[0]
	return Config{Source: host, TimeoutSeconds: 20}
}
func LoadConfig() (Config, error) {
	c := DefaultConfig()
	root := os.Getenv("XDG_CONFIG_HOME")
	if root == "" {
		h, e := os.UserHomeDir()
		if e != nil {
			return c, e
		}
		root = filepath.Join(h, ".config")
	}
	f, e := os.Open(filepath.Join(root, "codex-top", "config.json"))
	if os.IsNotExist(e) {
		return c, c.Validate()
	}
	if e != nil {
		return c, fmt.Errorf("cannot read codex-top config")
	}
	defer f.Close()
	dec := json.NewDecoder(io.LimitReader(f, 65536))
	dec.DisallowUnknownFields()
	if dec.Decode(&c) != nil {
		return c, fmt.Errorf("invalid codex-top config")
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		return c, fmt.Errorf("trailing config data")
	}
	return c, c.Validate()
}
