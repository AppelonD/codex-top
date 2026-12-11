# codex-top

> See your Codex usage at a glance.

When you work with an AI coding assistant, it is easy to lose track of how
much capacity you have used—and when it will be available again. Codex CLI
keeps useful usage observations in local session logs, but those observations
are not presented as a simple, human-readable overview.

`codex-top` turns that local history into a small terminal dashboard. It shows
your observed 5-hour and weekly quotas, reset times, daily token usage, and
multi-host usage totals without sending your data anywhere.

## Features

- Official 5-hour (300-minute) and weekly (10,080-minute) quota observations
- Remaining percentage, reset time, observation time, stale/conflict indicators
- Today's input, cached/uncached input, output, reasoning and cache hit ratio
- Session-based cumulative accounting with duplicate/fork-prefix suppression
- Per-source and combined usage from private, transport-independent JSON exports
- Latest observed credits balance (not billed usage or payment attribution)
- Terminal dashboard, plain redirected output, `NO_COLOR` and `--watch`

Only locally observed data is available. `INCOMPLETE` indicates partial coverage;
missing logs and activity not yet exported by another machine cannot be recovered.

## Requirements

- Go 1.26.5 or newer
- OpenAI Codex CLI
- Local Codex session data under `~/.codex`, or another directory configured by
  `CODEX_HOME`

## Installation

Build from source:

```bash
git clone https://github.com/AppelonD/codex-top.git
cd codex-top
go build -o codex-top ./cmd/codex-top
```

## Quick start

Run the dashboard after using Codex CLI:

```bash
./codex-top
```

Refresh it every five seconds:

```bash
./codex-top --watch
```

For scripts or redirected output:

```bash
./codex-top | less
NO_COLOR=1 ./codex-top
```

If your Codex data is stored somewhere else:

```bash
CODEX_HOME=/path/to/.codex ./codex-top
```

## Permanent installation and automatic synchronization

See [operations and AI LAB integration contract](docs/operations.md) for
version/checksum-verified user installation, rollback, private configuration,
five-minute systemd user timer, offline recovery and the optional `--trigger`.

```bash
./scripts/install.sh
codex-top --version
# Configure the private peer as described in operations, then opt in:
./scripts/install-timer.sh
codex-top --status
codex-top --combined
```

No peer installation, AI LAB skill edit or Linger change is performed by these
commands. Automatic pulls read only the peer's already-exported metadata.

## Multi-host export and import

Build a separate test binary without replacing an installed/older binary:

```bash
go build -o codex-top-test ./cmd/codex-top
./codex-top-test --source brat-girl
```

Use a stable, public-safe source ID per machine (default: short hostname).
Only letters, digits, dot, underscore and hyphen are accepted. Do not put a
project name or personal identifier in the source ID.

Export local observations and show today's local usage:

```bash
./codex-top-test --source brat-girl --export
```

Data lives under `${XDG_DATA_HOME:-$HOME/.local/share}/codex-top`:

- `exports/brat-girl.json`: version 1 metadata snapshot, replaced atomically
- `imports/*.json`: received snapshots, read only with `--combined`

Copy a peer export into `imports/`; importing means reading those files, not
appending their counters to a database. Then display local and imported usage:

```bash
./codex-top-test --source brat-girl --combined
./codex-top-test --source brat-girl --combined --watch
```

Example manual rsync over SSH, run on brat-girl after Workshop has exported.
Replace `USER@Workshop` with the actual SSH login/host. The remote path in this
example assumes the default XDG location on Workshop; adjust if it differs.

```bash
data_dir="${XDG_DATA_HOME:-$HOME/.local/share}/codex-top"
install -d -m 700 "$data_dir/imports"
rsync -av --chmod=F600 -- 'USER@Workshop:.local/share/codex-top/exports/Workshop.json' "$data_dir/imports/Workshop.json"
./codex-top-test --source brat-girl --combined
```

In the other direction, run on Workshop after brat-girl has exported:

```bash
data_dir="${XDG_DATA_HOME:-$HOME/.local/share}/codex-top"
install -d -m 700 "$data_dir/imports"
rsync -av --chmod=F600 -- 'USER@brat-girl:.local/share/codex-top/exports/brat-girl.json' "$data_dir/imports/brat-girl.json"
./codex-top-test --source Workshop --combined
```

Repeated copies/imports do not increase usage. Re-export before manual transfers;
optional automatic collection/pulls are described in the operations guide. No
external API calls, database or application daemon is used.
Do not commit either exports or imports. They remain personal usage metadata.

## Accounting semantics and limitations

- The day uses the displaying machine's local timezone; stored times are UTC.
  Align timezone settings across hosts for comparable daily reports.
- Cumulative counters are differenced per pseudonymous session, including the
  last pre-midnight baseline when present. Repeated totals contribute zero.
- Without an initial baseline, only the last request's usage is counted; unless
  it equals the cumulative total, coverage is incomplete. Counter resets or
  incompatible component deltas similarly fall back to last usage and mark the
  result incomplete. Missing/invalid counters or unreadable logs are flagged.
- Copied sessions are merged by stable session and observation identities.
  Exact fork-prefix token observations (same UTC timestamp and counters) are
  counted once even across different session IDs. Rewritten timestamps or
  missing ancestry cannot be reliably reconstructed and may reduce coverage.
- Shared observations are attributed to the lexicographically first source ID,
  not asserted to have executed on that host. Source totals sum to the combined
  total. A source is an operator-provided label, not a trusted machine identity.
- Input includes cached input; uncached input is input minus cached input.
  Output includes reasoning. Total is input plus output, never the sum of all
  displayed categories. Cache hit ratio is cached input divided by input.
- Quotas use `limit_id=codex` and window duration, not primary/secondary position.
  Credits and quotas use the newest applicable observation, never host sums.
  Incompatible equal-time observations or different latest per-source/selected
  account pseudonyms are marked as conflicts. There is no account-selection UI yet.
- Observations older than 15 minutes (or expired quota resets) are marked stale.
  This is a display policy, not an assertion about server-side validity.
- Tokens are observations, not billed cost. Credits balance does not establish
  which request used credits, how much was debited, or the payment source.
- No completed-user-turn count is inferred from token events. The old local
  trend history is not updated by this version; advanced history is deferred.
- Imports are size-limited, strictly versioned and validated. Unsupported or
  malformed files fail the combined view explicitly rather than silently
  producing an apparently complete total. Import only trusted peer exports.

## Export format (version 1)

A JSON envelope contains `version`, `source_id`, `exported_at`, `incomplete`
and `observations`. Each observation contains a UTC timestamp, pseudonymous
session/account IDs, a stable observation ID, optional cumulative/last token
counters, allowlisted quota windows and optional credits fields. There are no
raw events, prompts, responses, authentication fields, file paths or projects.

IDs are SHA-256 hashes with a format-specific domain prefix. Session/account
IDs hash the native opaque identifiers (not paths); copied metadata therefore
retains identity across hosts. Observation IDs hash canonical allowlisted
metadata excluding session/account identity. These are stable pseudonyms,
not encryption or anonymization; protect exports as private files. Files are
created with mode 0600 and export directories with mode 0700. Preserve private
permissions on existing/import directories too.

## Privacy

`codex-top` reads Codex session files locally. It does not send prompts,
responses, session content, authentication data, or telemetry anywhere.

Exports are created with `--export` or `--sync`. Combined mode reads private imports;
ordinary display/watch does not write history. The legacy history file, if any,
is left untouched. Generated binaries and runtime directories are Git-ignored.
Never attach personal exports or raw session logs to public issues or PRs.

## CT-008 — accepted metadata foundation

The opt-in [unified session metadata foundation](docs/unified-session-metadata.md)
is COMPLETED / ACCEPTED as a development foundation and adds native request/turn
attribution, guardian separation, context/compaction
metadata and tool spans. It has a v1 compatibility reader and an explicit,
private shadow schema-v2 export. It does not upgrade the installed application
or change the active v1 synchronization stream. See the document for preview
commands, quality semantics and remaining limitations.

## CT-004 / CT-005 development preview

The read-only [context/compaction monitor](docs/context-compaction-monitoring.md)
adds a compact `--context` view, watch mode and timestamped history using CT-008.
Actual occupancy is explicitly unknown when native measurements are unavailable;
request input is never presented as occupancy. Available local compaction item
spans are distinguished from internal compaction duration. This branch is not
installed or connected to active synchronization.

## Roadmap

See [development status and future backlog](docs/development-status.md) for
installation/sync status, optional AI LAB integration, context/compaction
monitoring and the Go/Rust decision boundary. Context/compaction monitoring is a
development preview; runtime rollout and context estimation are not implemented.
Go is retained.

- **CT-008 — COMPLETED / ACCEPTED:** unified metadata foundation, opt-in schema v2
  and v1 compatibility. Merged into main; no installation or active-sync rollout.
- **CT-004/005 — development implementation, awaiting approval:** context-window
  observations, compaction/window history and explicit unknowns. No runtime rollout.
- **CT-006/007 — not implemented:** future session/activity FinOps consumers remain
  separately scoped work.

The following ideas are planned, but are not available yet:

- Export usage history to CSV
- Model-level usage statistics
- An optional interactive TUI
- More detailed historical views and trends

The project will continue to prioritize local-only operation, clear output,
and compatibility with Codex CLI session formats.

## Contributing

Issues, fixes, documentation improvements, and ideas are welcome. Before
opening a pull request, run:

```bash
gofmt -w .
go test ./...
go build ./...
```

Please do not include raw Codex session files in issues or pull requests;
they may contain sensitive conversation data.

## License

This project is licensed under the [GNU General Public License v3.0-only](LICENSE).
