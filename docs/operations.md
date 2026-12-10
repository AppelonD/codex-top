# CT-001–003: user installation, private sync and optional trigger

Linux, Go standard library; no database, web API, custom daemon or AI LAB
repository dependency. Existing version-1 metadata and token accounting remain
the contract. Installation on a peer is separately authorized, never performed
by `--sync`, the timer or the trigger.

## CT-001: permanent user installation and rollback

Requirements: Go >=1.26.5 for building, Git, coreutils, util-linux `flock`, and a
user-writable `~/.local/bin` on PATH. SSH/rsync and a running systemd user manager
are needed only for automatic peer synchronization. No root installation.

From a clean checkout at the intended commit:

```sh
./scripts/install.sh
codex-top --version
codex-top --combined
```

The stable command is `~/.local/bin/codex-top`, pointing through
`${XDG_DATA_HOME:-$HOME/.local/share}/codex-top/current` to a versioned release.
Each release contains the binary, source `VERSION` and `SHA256SUMS`. The build
uses `-trimpath`, embeds the source SHA and labels dirty builds explicitly.
The installer verifies checksums, publishes symlinks atomically and preserves a
previous executable/release. Existing repo binaries and private data are not
changed. `CODEX_TOP_BIN_DIR` overrides the binary directory for testing; the
provided user service deliberately uses the standard `~/.local/bin` location.

```sh
systemctl --user stop codex-top-sync.service
./scripts/install.sh --rollback
codex-top --version
# Reinstall the checkout's release (or roll back again to swap the two releases):
./scripts/install.sh
```

Rollback restores the binary, not configuration, units or observations; v1 data
is retained. An older legacy executable may not support new CLI flags: disable
the timer before returning to such a release. The service/timer installer backs
up replaced units as `.previous`. First installation without an older binary has
no rollback target until a second distinct release is installed. No shell
profile edits are made; add `~/.local/bin` to PATH if your shell does not do so.

## CT-002: configuration, retention and pull-only synchronization

Opt in with a mode0600 file at
`${XDG_CONFIG_HOME:-$HOME/.config}/codex-top/config.json` (parent mode0700):

```json
{
  "source_id": "this-host",
  "timeout_seconds": 20,
  "peer": {
    "ssh_host": "trusted-peer-alias",
    "source_id": "other-host",
    "export_path": ".local/share/codex-top/exports/other-host.json"
  }
}
```

Use the existing SSH alias/trust, actual source ID, and the peer's actual XDG
export path. Relative remote paths are relative to its SSH user's home. Paths
with spaces, parent traversal or shell syntax are deliberately unsupported.
No peer block means local-only collection. `--source` explicitly overrides the
local source ID; do not casually rename sources once retained data exists.

```sh
codex-top --sync       # local collection first; then one bounded peer pull
codex-top --status     # private JSON status; no network or session-log scan
codex-top --combined   # local/live + retained local metadata + peer imports
```

Local collection merges allowlisted observations into `exports/<source>.json`
before networking. It retains previously collected observations even if source
logs disappear later; it cannot recover logs never collected/exported. Stable
IDs, not filenames/copy counts, drive deduplication. No raw events, prompts,
responses, private session paths, projects or authentication fields are stored.

Peer pulls read exactly one configured export using rsync over SSH. They never
write on the peer, run remote codex-top, copy CODEX_HOME/keys, upload data or use
Git as transport. SSH is non-interactive, requires an already trusted host key,
disables host-key updates, and has bounded connection/transfer timeouts. No keys,
SSH trust or remote installations are created automatically.

For unattended pulls, an operator can provision a dedicated SSH key with
`restrict,command=".../rrsync -ro /absolute/export-directory"` on the exporting
host, using its distribution-provided `rrsync` helper. Pin the host key through
an independently trusted channel, retain strict checking, and use an explicit
SSH alias/identity. With that restricted root, configure the peer export path as
`./source-id.json`. Back up existing configuration; do not replace login keys or
grant access to raw sessions. Provisioning is not performed by codex-top.

The transport deliberately does not use rsync's `--protect-args`/`-s`: those
secluded arguments hide the requested path from `rrsync`, which rejects them.
Configuration accepts only narrow host/path characters, no whitespace, shell
expansion, parent traversal or option-leading paths. These restrictions are
required for compatibility with read-only forced commands; do not relax them
to accommodate arbitrary remote paths.

Received files are staged privately, schema/size/source/clock checked and merged
with retained peer observations before atomic publication. Partial, malformed,
wrong-source or failed transfers leave the last-good import intact. Older
snapshots cannot remove newer retained observations. An existing corrupt archive
is reported, not silently discarded. Directory/file creation is 0700/0600;
JSON publication fsyncs the file and containing directory. Snapshots are bounded
to 128 MiB; exceeding this fails explicitly without pruning private history.

A nonblocking process lock serializes manual export and sync. Busy work is not
queued indefinitely. There is one timer job per host; no application daemon.

```sh
./scripts/install-timer.sh
systemctl --user list-timers codex-top-sync.timer
systemctl --user start --no-block codex-top-sync.service
```

The calendar timer runs every five minutes (`Persistent=true` catches missed
calendar runs when the user manager resumes). One job has a 45-second systemd
limit; network time is 1–30 seconds from config. Network subprocess groups are
killed on timeout. No Linger changes: execution requires an active user manager;
a sleeping/offline machine cannot collect or transfer until running again.
Both hosts need separate installation/export scheduling for fully automatic
bidirectional fresh data. One installed host can only fetch the peer's latest
already-exported snapshot; no remote log parsing is attempted.

### Status and failure semantics

`state/sync.json` contains only operational metadata: state, attempt time, local
export time, last successful pull time, received snapshot export time and peer
source label. It never contains SSH diagnostics, host/path config or usage values.
Private journal output uses fixed status codes, not transport stderr.

- `ok`: validated pull published. This is **not** fresh usage coverage.
- `local-only`: collection succeeded; no peer configured.
- `peer-unavailable` / `timeout`: local export persisted; retry next timer tick.
- `invalid-peer-data`, `wrong-source`, `peer-clock-skew`: candidate rejected.
- `local-error`, `import-error`, `invalid-retained-import`: local persistence or
  retained-data problem; operator attention needed. No automatic data deletion.
- A busy lock exits nonzero without replacing the active worker's status.

`--sync` exits nonzero on errors, zero on successful pull/local-only operation.
`--status` and display never perform network I/O. Display still works locally
when imports are invalid; it warns and marks coverage incomplete rather than
blocking all usage output. Quota/credit observations are never host sums.
Observation age/stale/incomplete/conflict indicators remain independent of
successful collection, transfer, timer execution or Git handoff.

## CT-003: optional, non-blocking AI LAB integration contract

The **only** integration contract is this optional external CLI call:

```sh
if command -v codex-top >/dev/null 2>&1; then
    codex-top --trigger || :
else
    printf '%s\n' '[info] codex-top unavailable; continuing' >&2
fi
```

`--trigger` dispatches `systemctl --user start --no-block
codex-top-sync.service`, with a two-second dispatch deadline. It does not parse
logs, read config, wait for transfer completion or run synchronous fallback sync.
Missing systemd/unit or dispatch failure produces an informational message and
exit zero. Invalid CLI syntax is still an error. Repeated triggers coalesce in
the same oneshot unit; the timer eventually collects activity arriving during a
running job. Queued work is **not** a sync-success acknowledgement.

AI LAB start/handoff, production safety and Git portability must never depend on
codex-top presence, data completeness or sync success. Any future AI LAB caller
must report Git and metadata outcomes separately and must not copy reports,
exports or private status into its repository. No AI LAB skill, hook or helper
is installed/modified by codex-top. Head and unrelated projects are out of scope.

## Regression verification

```sh
gofmt -w cmd internal
go vet ./...
go test ./...
./scripts/test-install.sh
go build -o codex-top-test ./cmd/codex-top
./scripts/test-cli.sh "$PWD/codex-top-test"
systemd-analyze verify --user systemd/codex-top-sync.service systemd/codex-top-sync.timer
```

Synthetic tests cover offline collection and recovery, retained deleted-log
observations, duplicate/out-of-order imports, partial/bad/wrong-source/future
transfers, private modes, locks, deadlines, config validation, SSH arguments,
trigger dispatch and install/checksum/rollback/reinstall. Existing accounting,
quota, fork and privacy tests remain in use. Private acceptance outputs belong
under the XDG data directory, never in Git.
