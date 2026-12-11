# CT-008 — Unified Session Metadata

Development foundation for CT-004/005 and future CT-006/007 consumers. Go standard
library only; no database, service, installation, activity classifier or runtime
sync change. CT-008 is **COMPLETED / ACCEPTED** as a development foundation
(2026-12-11), merged into main and still opt-in. Acceptance is not runtime rollout;
the development branch is retained. CT-004/005/006/007 consumer implementation
has not started.

## Boundaries

The existing dashboard, `--export`, `--combined`, `--sync`, user timer and schema
v1 are unchanged. CT-008 lives in `internal/sessionmeta`; the main CLI only
routes explicitly requested metadata options to it. No installed binary or active
configuration is updated by building or running the read-only metadata view.

```sh
go build -o /tmp/codex-top-ct008 ./cmd/codex-top
/tmp/codex-top-ct008 --session-metadata
/tmp/codex-top-ct008 --session-metadata --metadata-json \
  --since 2026-01-02T00:00:00+01:00 --until 2026-01-02T12:00:00+01:00
```

Defaults are today's local midnight through evaluation time. Stored timestamps
are UTC. `--metadata-session <pseudonymous-session-id>` is repeatable and limits
ingestion/reporting to selected native sessions. No project names or prompt text
are used to classify activity. Import additional explicit snapshots with
`--metadata-import /private/path/snapshot.json` (repeatable; accepts v1 and v2).
Without `--metadata-export`, metadata analysis does not write application state.
It never invokes rsync, systemd or the synchronization/collection worker.

## Typed allowlisted schema v2

The envelope contains `version=2`, operator-provided `source_id`, `exported_at`,
coverage/quality flags, sessions and typed records. Records have a UTC emission
`at`, stable ID, session and optional turn/root/parent/response references,
`kind`, `provenance`, quality flags and **exactly one** typed measurement payload.
There is no arbitrary payload map in the persisted model.

| Entity/record | Preserved measurements | Explicitly not inferred |
| --- | --- | --- |
| Session | Pseudonymous ID/parent, agent/guardian/child/unknown role | Task name, project, physical execution host |
| Turn | Own/root/parent IDs, native start/end, duration, TTFT, trigger/outcome | Human work time, deployment or Git success |
| Usage | Native request, native turn/thread cumulative; separate legacy request/thread counters; optional cache-write count | Shared baseline across native/legacy streams, billed cost |
| Context | Window ID, capacity, model, separately typed request-input size | Occupancy from request-input or cumulative tokens |
| Compaction | Actual event versus response/history marker; first/previous/current window and ordinal | Start/end, duration or before/after occupancy when absent |
| Span | Call/item ID, allowlisted tool category, endpoints, native duration, requested sleep, status/exit code | Command text, terminal output, CPU/GPU work, activity semantics |
| Account | Pseudonymous account, codex quota windows, observed credits | Per-request credit debit, payment source, sums across hosts |

Optional pointers represent unavailable measurements. An omitted/null value is
unknown, not zero. Zero is retained when explicitly measured. Request-input and
occupancy have different fields; occupancy remains absent for the currently
supported local events. Future fields for compaction occupancy/duration likewise
remain absent unless an explicit supported measurement is introduced.

Session/account hashes deliberately match v1 so old observations can be joined.
Turn, response, window, item and call IDs use type-specific hash domains. Record
IDs hash canonical allowlisted metadata without the source label, preserving
identity across copied snapshots. These are linkable private pseudonyms, not
encryption, proof of execution host or anonymized public information.

## Ingestion and provenance

The reader consumes technical fields only from session metadata, native
`token_usage_record`, legacy `token_count`, turn lifecycle/context, explicit
compaction, matched tool calls/returns and selected completed item types.
Messages, reasoning text, commands, custom tool input code, raw output, cwd,
projects, instructions, encrypted content, authentication and replacement/retained
conversation histories have no destination field and are never exported.
Only numeric `duration_ms` is extracted from explicit sleep arguments.
Unknown tool names become `other`, not arbitrary free text.

Guardian role requires the explicit `guardian_review` trigger. Native thread IDs
outrank a containing copied logfile's session identity; missing metadata for that
thread remains unknown. Legacy usage is not assigned the reader's currently
active turn: it has no authoritative request/turn identity.

`at` is the event emission timestamp, not necessarily execution, model-generation
or billing time. Delayed token-count events must not be joined to native usage by
exact timestamp. Retain the native response/turn relationships and keep legacy
records as separate evidence. Native counter objects require the full token field
set; absent fields cannot silently become measured zeroes.

Malformed local metadata produces coverage flags; valid sibling observations
remain usable. Invalid record payloads cannot escape validation. Imported
metadata is strict: unsupported versions, unknown/nested fields, invalid IDs,
tokens or payload/provenance combinations are rejected. Limits remain 128 MiB.

## Accounting and relationship views

- Prefer valid native requests, deduplicated globally by response ID. Copied
  records/files/hosts do not multiply usage. Conflicting counters for one response
  are excluded from known native totals and explicitly flagged, not arbitrarily
  added or replaced by legacy totals.
- When a session has native request evidence, do not add its legacy usage. Compare
  with legacy cumulative deltas where available; disagreement or emission-boundary
  gaps flag incomplete coverage. Native counter offsets are not reset/merged into
  a legacy stream, and missing native requests are not silently guessed from it.
- Legacy-only sessions use their own cumulative baseline, including pre-interval
  observations. An unknown first baseline or reset falls back conservatively to
  last usage and marks uncertainty. Different cumulative values at an equal
  timestamp do not imply an ordered reset: additional ambiguous contributions are
  excluded and marked incomplete. Identical timestamp/counter fork-prefix facts
  are deduplicated, including known legacy copies of native sessions' prefixes.
  Legacy copy detection has no native response identity: shared attribution is
  explicitly uncertain; rewritten identifiers/timestamps cannot be reconstructed.
- Own session totals sum once to the global total. Agent, guardian and other
  buckets partition that total. Inclusive session/root-turn views add descendant
  requests only once; never sum inclusive views again. Missing parents, role
  conflicts and parent cycles are flagged rather than fabricating a root.
- `observed_by` lists source labels holding metadata. For a copied response in
  different sessions, one deterministic contribution is selected and attribution
  ambiguity is visible. This does not establish which physical host executed it.
- Token total is input+output. Cached input is a subset of input, reasoning a
  subset of output. Cache-write metadata is retained separately, not added to
  total. Uncached input and any cache hit ratio are derived, not independent spend.

Request/turn/account/compaction records in a report interval are selected by
emission timestamp; legacy baselines and latest known capacity may predate it.
Span summary counters refer to included emitted spans, not clipped CPU-active
work within an arbitrary time slice. Native command duration, tool wall-clock
union and explicit requested/observed sleep are separate measurements. Matched
open/closed observations for a call are coalesced, overlapping tool intervals
are unioned, and completed item records are not added as a second sleep charge.

## Compatibility and explicit shadow exports

```sh
/tmp/codex-top-ct008 --session-metadata --metadata-export
```

Only this explicit option publishes v2 at
`${XDG_DATA_HOME:-$HOME/.local/share}/codex-top/metadata-v2/exports/<source>.json`.
Files/directories are private (0600/0700). Publication is locked, bounded, atomic
and merges retained same-source observations. Shadow-directory symlinks are
rejected; active `exports/`, `imports/`, history, configuration and sync status
are untouched. Only local observations are exported, not forwarded imports.
The report's time interval does **not** prune exported selected-session history.

The new decoder upgrades validated v1 snapshots to legacy records with unknown
session role/structure. It does not invent turns, response IDs, capacity or spans.
When native v2 data for the same session exists, imported v1 counters remain
fallback/reconciliation evidence, not another charge. The old v1 decoder remains
strict and intentionally cannot read v2. V2 is not placed in the active sync
stream; protocol rollout/negotiation is a separate approved task.

## Verification and current limits

```sh
gofmt -l cmd internal
go vet ./...
go test -count=1 ./...
go build -o /tmp/codex-top-ct008 ./cmd/codex-top
./scripts/test-metadata-cli.sh /tmp/codex-top-ct008
./scripts/test-cli.sh /tmp/codex-top-ct008
```

Synthetic tests cover both schemas, unknown fields/counters, copies, response
conflicts, native/legacy offsets, missing/reset baselines, guardian hierarchies,
missing parents/cycles, compaction markers versus events, context unknowns,
open/closed spans, overlap, explicit wait, privacy and shadow export isolation.
The existing CLI/accounting/sync regressions remain in use.

Local read-only acceptance additionally matched the previously established private
four-session morning baseline: all token fields, native response and turn counts,
agent/guardian split, capacities, command items, command duration and explicit
sleep duration. Measurements/IDs/snapshots are not committed; no private dataset
was exported for this verification. This is parser/accounting acceptance, not a
runtime rollout or an assertion of complete real-world usage coverage.

CT-004/005 can now consume typed context/compaction evidence. CT-006/007 can
consume requests, parent/root attribution, spans and account observations. Actual
occupancy/compaction savings, semantic activity labels, billed credit attribution,
advanced activity/idle interpretation and active v2 peer synchronization remain
unimplemented and require separately scoped approval.
