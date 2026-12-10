package hostsync

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"syscall"
	"time"
)

func decodeStatus(r io.Reader, s *Status) error {
	if json.NewDecoder(io.LimitReader(r, 16384)).Decode(s) != nil {
		return fmt.Errorf("invalid sync status")
	}
	return nil
}
func rsyncArgs(p Peer, dest string) []string {
	ssh := "ssh -o BatchMode=yes -o StrictHostKeyChecking=yes -o UpdateHostKeys=no -o ConnectTimeout=5 -o ConnectionAttempts=1 -o ServerAliveInterval=5 -o ServerAliveCountMax=1 -o ControlMaster=no -o ControlPath=none"
	// Config.Validate permits no shell syntax or whitespace in host/path. Keep
	// remote arguments visible to a forced read-only rrsync command: secluded
	// arguments (--protect-args/-s) prevent its path checks and are rejected.
	return []string{"--max-size=128m", "--timeout=10", "--chmod=F600", "-e", ssh, "--", p.Host + ":" + p.ExportPath, dest}
}
func FetchRsync(ctx context.Context, p Peer, dest string) error {
	cmd := exec.CommandContext(ctx, "rsync", rsyncArgs(p, dest)...)
	// Kill SSH children too on timeout, including manual CLI execution outside systemd.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = time.Second
	if cmd.Run() != nil {
		return fmt.Errorf("peer transfer failed")
	}
	return nil
}

// Trigger only queues the oneshot service. No logs, config or network are read.
// A warning is informational; callers must never make AI LAB depend on success.
func Trigger(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "systemctl", "--user", "start", "--no-block", "codex-top-sync.service").Run() == nil
}
