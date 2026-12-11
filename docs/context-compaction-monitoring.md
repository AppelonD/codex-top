# CT-004 / CT-005 — Context Window and Compaction Monitoring

COMPLETED / ACCEPTED (2026-12-11), based on accepted CT-008. Merged into main;
brat-girl rollout uses the existing versioned user installer with rollback.
No database, new service, v2 synchronization or runtime configuration change.
Workshop rollout remains separate; the feature branch is retained.

## Read-only CLI

Build a separate test executable; do not overwrite the installed command:

```sh
go build -o /tmp/codex-top-context ./cmd/codex-top
/tmp/codex-top-context --context
/tmp/codex-top-context --context --watch
/tmp/codex-top-context --context --metadata-json
/tmp/codex-top-context --context \
  --since 2026-01-02T00:00:00+01:00 --until 2026-01-02T12:00:00+01:00
```

`--metadata-session <pseudonymous-id>` and `--metadata-import <snapshot>` remain
repeatable CT-008 options. Terminal output shows sessions with observed activity
in the requested interval, up to three recent compaction/history entries and
three local lifecycle spans per session. JSON contains the full selected history
and as-of observations, including inactive selected sessions. Timestamps have
explicit UTC offsets; JSON observations are UTC. The existing boxed/color/
NO_COLOR/plain-output design is reused, with wrapping for narrow terminals.

The read-only watch refreshes every five seconds and handles SIGTERM/Ctrl-C.
It never triggers sync and cannot be combined with metadata export. Existing v1
normal/watch behavior and CT-008 view/export commands remain available unchanged.

## CT-004: measurements, window state and unknowns

Every derived measurement carries its observation timestamp, window identity when
known, and provenance. The report separates:

- **Capacity:** explicitly reported `model_context_window` from native turn-start
  or token-count metadata. It is not inferred from model names or usage totals.
- **Request input:** native per-response input tokens; legacy last-request input
  is a fallback when native request observations are unavailable. This is not
  actual occupancy, even when most input was cached.
- **Occupancy:** a distinct optional CT-008 measurement. No supported local native
  event in the examined schema supplies an explicit occupied-context count.
  It is therefore displayed as `unknown`, never inferred from request input,
  cumulative counters, retained history lengths or context guidance text.

A utilization percentage is produced only when one explicit context sample
contains both valid occupancy and positive capacity for a known matching window.
Independent samples are not joined to create a ratio; zero capacity, missing
occupancy, unknown window identity or occupancy above capacity suppress it.
Synthetic explicit-sample tests exercise the supported calculation; this is not
an assertion that the current logs provide such native occupancy samples.

Capacity/occupancy/request state is invalidated on a window transition. A model
change invalidates prior model measurements. A later request without a new
occupancy measurement cannot make old occupancy appear current. Capacity changes
do not inherit an incompatible occupancy value. Measurements retain their own
observation times and do not become fresh through transfer or display.

`STALE` means the latest context observation (or legacy request proxy when that
is all that exists) is over 15 minutes before evaluation. This is a UI policy,
not proof of live server state. Missing observations are explicitly unavailable;
zero observed compaction events does not prove complete log coverage.

## CT-005: event history versus markers and lifecycle

The full derived `context_monitoring` JSON contains per-session:

- Observed window transitions, timestamps and provenance.
- Actual `compacted` events with previous/target window IDs and native ordinal.
- Separate `response_item/compaction` history markers; these are not counted as
  new compactions or treated as evidence of compaction timing.
- Explicit before/after occupancy and duration only if supplied in supported
  typed metadata. Current local `compacted` events do not supply those fields.
- Nearest observed request-input samples on the explicitly matching before/after
  windows. They retain their times and are labeled **proxies**, never occupancy,
  released tokens, compression ratios or compaction duration.

Duplicate snapshots are deduplicated by CT-008. Replayed actual events with the
same known target-window identity are collapsed, including events first observed
before the selected interval. Inconsistent replays flag conflict and suppress
ambiguous measurements. Context observations and an explicit compacted relation
for the same transition do not create two window-change entries. Missing IDs
remain unknown; without identity, only exact-record deduplication is possible.

### Additional native evidence found

Read-only schema investigation across local sessions found:

- `session_meta.context_window` contains a window ID, not occupancy.
- `token_count.info` supplies capacity and usage counters, not occupancy.
- `compacted` supplies window relationships, ordinal and retained-history/
  latest-usage metadata. Embedded cumulative/request counters are not occupancy
  and are not another billable response. History content is not inspected.
- `item_completed/ContextCompaction` has an item ID/type and sometimes explicit
  `started_at_ms` / `completed_at_ms` lifecycle endpoints. It has no occupancy
  fields or explicit window/event identity link. Some items lack endpoints.

Valid lifecycle endpoints provide an **observed item span**, not a proven internal
model/server compaction duration. These spans are shown separately, with native
provenance and unknown duration when endpoints are absent. They are never joined
to a window event merely by nearby timestamps, nor added to actual-event counts.
No endpoint timestamps are borrowed from neighboring requests or messages.

## Schema/privacy compatibility

Persisted CT-008 schema v2, record hashes for unchanged facts and the v1 adapter
remain unchanged. Window/event/request monitoring is derived from existing typed
records; report JSON gains `context_monitoring`, not snapshot schema fields.

The newly discovered native item lifecycle is transient typed local evidence
(`Dataset.LocalCompactions`, excluded from JSON). It is explicitly reported only
as `local_compaction_item_spans`. Existing v2 snapshots cannot represent its
source semantics without extending their strict contract. It is therefore **not
silently exported, retained or synchronized**; after importing a v1/v2 snapshot,
these local-only spans are unavailable. A future protocol extension needs separate
approval. Actual window compaction events and existing typed fields still round
trip normally. The active v1 synchronization stream is untouched.

For copied/inherited native usage whose authoritative thread differs from its
containing logfile, request-input measurements no longer borrow that logfile's
window ID. Unknown window attribution stays unknown. No project names, prompts,
responses, commands, outputs, encrypted contents, history bodies or authentication
are added to reports or metadata. Hashes are private linkable pseudonyms.

## Verification

```sh
gofmt -l cmd internal
go vet ./...
go test -count=1 ./...
go build -o /tmp/codex-top-context ./cmd/codex-top
./scripts/test-metadata-cli.sh /tmp/codex-top-context
./scripts/test-cli.sh /tmp/codex-top-context
```

Synthetic regressions cover unknown versus explicit occupancy; zero/invalid
capacity and independent samples; model/window changes; stale/v1-only evidence;
actual events, markers, replay/conflict and interval baselines; request proxies;
native lifecycle preservation/privacy and its deliberate absence from snapshots;
plain/color/narrow terminal output; read-only watch termination; and active-sync
isolation. Existing accounting, hierarchy, v1/v2 and normal CLI tests remain in use.

Read-only local verification matched the previously established private morning
baseline (capacity, request input, unknown occupancy, markers and token totals).
Historical actual compaction events and available lifecycle endpoints for the same
sessions were also matched against native metadata without exporting raw data or
writing report files. Exact private counters, identities and measurements are not
committed. No installation, peer access, active-sync trigger or deployment was
used for verification.

This implements CT-004/005 monitoring **of available evidence**, not nonexistent
native occupancy or internal compaction metrics. CT-006/007 semantic activity and
FinOps consumers, monetization, context estimation and runtime rollout remain
outside this development round.
