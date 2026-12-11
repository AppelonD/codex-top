# codex-top — development status and future backlog

Updated: 2026-12-11. Repository: `AppelonD/codex-top`.
Release branch/upstream: `main` / `origin/main`.
Retained development branches: `feature/quota-finops`,
`feature/ct008-session-metadata`, `feature/ct004-ct005`.

## CT-004 / CT-005 — COMPLETED / ACCEPTED (2026-12-11)

User accepted the monitoring implementation; feature/ct004-ct005 is merged into
main. Post-merge Go regressions, both CLI suites and isolated installer rollback
checks passed. The versioned user-local main release is authorized on brat-girl,
with checksum verification, previous release retained and real rollback/reinstall
verification. Installed context, watch, JSON and existing dashboard commands are
checked locally without retaining private reports in Git.

The existing five-minute timer remains enabled/active and exports/imports remain
schema v1. At rollout verification the peer was unavailable: local collection
continued, with the last successful peer pull retained. This is not a new
Workshop connectivity acceptance. The full local `--context` scan required about
one minute; the watch interval is not a five-second end-to-end freshness guarantee
when scanning takes longer. No scan optimization is included in this release.

The existing five-minute timer and active v1 synchronization remain unchanged.
No v2 synchronization, CT-006/007 implementation, Workshop/Head rollout or AI LAB
changes are included. Workshop remains on its previous accepted release pending
separate rollout. All existing feature branches are preserved. Earlier checkpoint
statements below describe their historical dates, not current acceptance.

## CT-004 / CT-005 development checkpoint (2026-12-11)

Branch: `feature/ct004-ct005`, created from latest main
`e5ff9a726bb893aab51dba6ebf306e2c3dc19bc9`. Implemented/tested monitoring awaits
approval; no merge, installation, deployment or active synchronization change.
Existing feature branches remain intact. See
[context/compaction monitoring](context-compaction-monitoring.md).

The CT-008-based read-only `--context` view (including watch and JSON) separates
reported capacity, request-input proxy and unknown actual occupancy. It records
window transitions and compaction history, distinguishes initialization/history
markers, keeps before/after fields unknown when not measured and separately shows
available native ContextCompaction item lifecycle spans without guessing their
window association or calling them internal compaction duration.

Native schema investigation found no explicit occupancy or actual compaction
before/after occupancy fields. The additional lifecycle endpoints are transient
local evidence, deliberately not added to strict persisted schema v2. V1/v2
snapshot compatibility and active v1 collection/sync remain unchanged. No metrics
are inferred from raw conversation history or cumulative token counters.

Synthetic Go/CLI regressions and read-only local acceptance matched the known
morning baseline and native historical compaction/lifecycle metadata. Private
measurements, reports, IDs and snapshots are not committed or exported by that
check. No changes were made to installed binaries, services/timers, Workshop,
Head, comfyui-api-server or AI LAB skills. CT-006/007 are not implemented.

## CT-008 — COMPLETED / ACCEPTED (2026-12-11)

Branch: `feature/ct008-session-metadata`, created from freshly fetched main
`84fce9770c697237f581cf056f059739ecee95eb`. Existing feature branches are preserved.
The user accepted CT-008 as the completed development foundation. It is merged
into main with merge commit `fec42cd` (implementation `b138666`). This acceptance
does not authorize installation, deployment or switching active synchronization
to schema v2. Both existing development branches are retained locally/remotely.

See [CT-008 model, accounting and compatibility](unified-session-metadata.md).
The Go-only `internal/sessionmeta` foundation preserves pseudonymous session,
turn/parent/root/response attribution, native versus legacy counter streams,
agent/guardian self/inclusive usage, context capacities/unknown occupancy,
actual compaction versus history markers, tool spans/explicit wait, account
observations and measurement provenance. Strict schema v2 has a validated v1
upgrade path and a separate explicit shadow export; existing v1 runtime paths,
formats, configuration and collection/sync behavior remain unchanged.

Fresh synthetic regression tests and the existing CLI tests passed. A separate
local test binary was read-only checked against the established private morning
baseline: token components and totals for all four sessions, guardian split,
response/turn counts, capacity, compaction-marker distinction, tool/command spans,
command duration and all explicit sleeps matched. No private raw data, counters,
reports, IDs or snapshots are included in Git or exported by that check.

CT-008 is the shared foundation for CT-004, CT-005 and future CT-006/007 views;
those consumers are not declared complete by this infrastructure checkpoint.
The accepted CT-001/002 installation and timer on brat-girl are not upgraded or
reconfigured. No changes were made to Workshop, Head, AI LAB skills or
comfyui-api-server. Go, the existing ledger, privacy and the no-database/no-new-
service architecture are retained. CT-004/005/006/007 remain unimplemented as
consumer features; this acceptance covers only their shared metadata foundation.

Post-merge verification passed on main: clean `gofmt -l cmd internal`,
`go vet ./...`, uncached `go test -count=1 ./...`, a separate temporary binary
build, the CT-008 CLI v1/v2/privacy/dedup/shadow-isolation tests and the existing
CLI offline/recovery/trigger/degraded-import/retention tests. CLI fixtures and
exports were synthetic and temporary. No installed executable, live session
file, active v1 synchronization path, configuration, service or timer changed.
The current roadmap marks CT-008 complete without starting CT-004/005/006/007.

## Current handoff — Workshop CT-001/002 acceptance (2026-12-10)

**User-approved status: CT-001 — COMPLETED / ACCEPTED;
CT-002 — COMPLETED / ACCEPTED (2026-12-10).**

This acceptance covers permanent user installation, five-minute collection,
secure two-host synchronization, accounting/deduplication and controlled
offline/recovery verification on Workshop and brat-girl. The approval authorizes
integration into `main` and a normal, non-force push, not further runtime changes.
Keep `feature/quota-finops` for continued development; the limitations documented
below remain valid and are not silently reclassified as complete coverage.

### Accepted main integration — 2026-12-10

The approved work branch was merged without conflicts into the freshly fetched
`origin/main` baseline in this isolated worktree. Merge commit:
`84c395574a5c2c7819084088b302a55fdf854af8`. Fresh verification of the merged tree
passed: `gofmt -l cmd internal` (clean), `go vet ./...`, uncached
`go test -count=1 ./...`, separate temporary build, synthetic CLI
offline/recovery/trigger/degraded-import/retention tests, synthetic
install/checksum/rollback/reinstall, and static `systemd-analyze verify --user`
of the repository units. Installation tests used temporary XDG/bin directories;
no installed executable, private configuration, metadata, service or timer was
changed by this integration task. The installed implementation remains
`a64082c22c61a1ffa7613359da741684356c6d87` on both hosts. The development branch
`feature/quota-finops` is retained unchanged for subsequent work. Publication
uses normal fast-forward pushes without force; no runtime rollout accompanies it.

Fetched `origin/main`; the clean worktree matched release baseline
`57cb6a697402b5c375bceb4dce48c1971d427775` exactly. Work continued in the isolated
`agents/genoptag-codex-top-pa-workshop-l-s-seneste` branch, not in another chat's
checkout. Implementation installed on **both** hosts:
`a64082c22c61a1ffa7613359da741684356c6d87`. Later documentation commits do not
change the embedded installed version. Keep Go, schema v1 and the existing ledger;
no database, application daemon or AI LAB dependency was added.

### Installation and automatic collection

- Workshop now has a permanent `~/.local/bin/codex-top`, backed by an atomic
  versioned release/current/previous installation. PATH and source version work,
  and SHA256 manifests verify. Existing private metadata/configuration and stable
  source IDs (`Workshop`, `brat-girl`) are retained.
- Actual Workshop rollback to the clean main-baseline binary, offline display
  and reinstall of the accepted release passed. Private export/import hashes
  stayed unchanged throughout rollback. Brat-girl's previous installed release
  is retained; its source checkout was not switched or modified.
- Both persistent five-minute systemd user timers are enabled/active. Real
  calendar-triggered execution was observed on both hosts at 18:20 CET. Linger
  remains `no`; an active user manager is still required. No root unit, firewall,
  global network configuration, root installation or new agent automation exists.

### Secure two-host transport and accounting

- Both directions have completed real, validated SSH/rsync pulls. The former
  reverse peer could not resolve and its existing login keys could not sign
  unattended. Operator provisioning added a dedicated reverse key, pinned the
  locally verified Workshop host key and configured an explicit private SSH
  alias. The new key is source-address restricted, disables shell/forwarding and
  forces the distribution-provided `rrsync -ro` against only the metadata export
  directory. Existing login keys/configuration were preserved/backed up.
- A minimal Go transport fix removes `--protect-args`, which `rrsync` rejects
  because it hides the requested path. Strict host/path validation remains;
  option-leading paths are now explicitly rejected. Actual shell execution,
  parent-directory access and uploads were rejected by the restricted key.
- Both installed native CLIs produced identical frozen report bodies. A temporary
  native Go ledger evaluator from this exact source also produced byte-identical
  reports/JSON on both hosts at one explicit cutoff, using the same immutable
  metadata pair. Repeated rsync copies and same-source duplicate imports left
  every report field unchanged. Totals satisfy `total=input+output`,
  `input=cached+uncached`, valid reasoning/cache subsets and source-sum equality;
  quotas/credits are selected observations, never sums.
- Both hosts are NTP-synchronized in `Europe/Copenhagen` (CET, UTC+1). The daily
  boundary is local midnight, not UTC midnight. A transfer/export timestamp is
  not an observation timestamp and cannot repair incomplete coverage.

### Offline/recovery evidence and remaining limitations

- A controlled real transport outage was injected on **both** hosts by temporarily
  pointing only codex-top's peer at a closed SSH port. This was not a physical
  power-off or global network outage. The actual user services failed visibly
  with `peer-unavailable`; local exports advanced, last-good import hashes and
  last-success times stayed unchanged, and combined display remained available.
- Exact working configuration was restored before the next ordinary five-minute
  tick. Both ordinary timers triggered at 18:25:12 CET and finished successfully
  at 18:25:17 CET, without manual recovery sync calls. Status returned to `ok`,
  exports advanced and each host received a later peer export, including metadata
  collected during the outage. Subsequent repeated real pulls were checked
  separately from ongoing local activity.
- Exports/imports/configuration remain private (0700 directories, 0600 JSON/key/
  trust files). Personal snapshots, counters, quota/credit values, endpoint/key
  details, reports, rollback evidence and the temporary evaluator are stored only
  in each host's private XDG `codex-top/state/acceptance-ct001002-20261210` area,
  never Git. Only allowlisted metadata crosses the synchronization boundary.
- The explicit private LAN endpoint/source-address restrictions need operator
  review if addressing changes. Missing logs remain unrecoverable; retained
  incomplete/stale/conflicting observations remain visible. Fresh transfer
  success does not imply fresh peer usage. No automatic pruning was introduced.
- CT-003 remains an optional CLI trigger contract only. CT-004/005, Rust, richer
  history, billed-cost attribution and AI LAB wiring remain deferred. No changes
  in comfyui-api-server, AI LAB skills or on Head.

Validation: `go vet ./...`, uncached `go test -count=1 ./...`, installed-binary
CLI regression, synthetic installer/rollback/reinstall, real Workshop rollback,
unit verification, actual two-way private pulls, negative SSH authorization tests,
same-cutoff native parity/deduplication and real offline retention checks passed.
See [operations](operations.md) for lifecycle and rollback commands. The earlier
handoffs/checklists below are historical and superseded only for this authorized
Workshop/peer acceptance scope.

## Previous handoff — CT-001–003 implemented; brat-girl installed

Implementation/source release: `6a619dd35dd32cc347fa745b20e2cc852ac82e6c`.
See [operations and integration contract](operations.md) for precise commands,
configuration, failure semantics and rollback. This handoff commit changes only
this document; the installed binary deliberately identifies the implementation
commit, not this later documentation checkpoint. CT-001–003 are integrated into
`main`; `feature/quota-finops` is retained locally and remotely for CT-004/005.

- **CT-001:** permanent user-local executable installed on brat-girl, available on
  PATH, with source version, SHA256 manifest, atomic current/previous symlinks and
  rollback. Clean release checksum verified. Actual rollback to the provisional
  working release and reinstall of the clean release both succeeded; hashes of
  private exports/imports stayed unchanged and local display worked after rollback.
  The existing repository binary was not overwritten.
- **CT-002:** retained local metadata collection and bounded, validated SSH/rsync
  pulls implemented. The five-minute persistent systemd user timer is enabled and
  active on brat-girl, with an actual calendar-triggered job observed. It writes
  local metadata before network attempts and preserves last-good peer imports.
- **Live peer limitation:** the configured Workshop hostname is not resolvable
  from brat-girl during verification. Actual status is `peer-unavailable`, not a
  successful new transfer. The service exits nonzero as designed; the timer keeps
  retrying, and local/combined display remains available. Confirm the existing SSH
  endpoint/availability before claiming real peer recovery. No address, SSH trust
  or authentication configuration has been guessed or created.
- **CT-003:** `--trigger` dispatches the oneshot asynchronously with a bounded,
  fail-open CLI contract. Real dispatch was verified. No AI LAB skill, helper,
  hook or repository was modified or coupled to synchronization success.
- **Scope:** only codex-top source and brat-girl's own installation/configuration
  were changed. No installation or modification on Workshop or Head; no changes
  in comfyui-api-server. Linger remains `no`, unchanged. A running user manager is
  required; missed calendar runs catch up when it resumes. Fresh automatic peer
  data still requires a separately authorized exporter/timer on that peer.

Validation completed:

- `gofmt`, `go vet ./...`, `go test ./...`, separate local binary build.
- Synthetic offline/recovery, retained missing logs, duplicate/out-of-order and
  partial/malformed/wrong-source/future peer data, private modes and concurrency.
- Real subprocess timeout/group cleanup and trigger deadline tests.
- Synthetic install/checksum/rollback/reinstall, plus end-to-end CLI offline,
  recovery, missing-unit fail-open trigger and degraded-import tests.
- The same CLI regression script passed against the permanently installed binary.
- Installed user units passed `systemd-analyze verify --user`.
- Real local/combined views succeeded without a reachable peer. Personal report
  outputs and rollback hash evidence are stored only under the private XDG
  codex-top data directory (`state/acceptance-ct001003`), not in Git.

Recovery with a synthetic peer passed. A real offline-to-online Workshop transfer
is explicitly **not verified** while the endpoint is unavailable/unconfirmed.
Metadata schema v1, Go and the existing accounting rules are retained. CT-004,
CT-005, richer history, cost accounting and Rust proposals remain deferred.

## Main integration acceptance — 2026-12-10

The user authorized merging `feature/quota-finops` into `main` and pushing without
force. Before integration the working tree was clean, source/upstream matched,
and current `origin/main` was fetched. No runtime/source changes were made to
Head, Workshop, comfyui-api-server or AI LAB skills during this release task.

Fresh regression verification (not cached acceptance from the previous task):

- `gofmt -l cmd internal`: no formatting differences.
- `go vet ./...` and `go test -count=1 ./...`: passed.
- Separate temporary test binary build: passed; existing repo binaries unchanged.
- Synthetic CLI offline/recovery/fail-open-trigger/degraded-import/retention tests:
  passed, without using real peer SSH or systemd commands.
- Synthetic installation, SHA256 check, rollback and reinstall: passed in isolated
  temporary directories, without reinstalling the real user binary.
- Actual installed service/timer definitions passed `systemd-analyze verify`.

### Brat-girl installation at release acceptance

Read-only re-verification confirmed the installed release is still
`6a619dd35dd32cc347fa745b20e2cc852ac82e6c`, with a valid SHA256 manifest. The
five-minute timer is enabled/active and calendar execution is observed. Linger
remains `no`. No new installation or configuration edit was needed for merging.
Actual status remains `peer-unavailable`; local export timestamps continue to
advance, and there is no recorded successful automatic peer pull. This is not a
successful end-to-end Workshop acceptance. Earlier real rollback evidence remains
valid; that procedure was not repeated against the live installation in this task.

### Outstanding Workshop acceptance — requires separate authorization/access

- Confirm the existing reachable SSH endpoint, trusted host key, actual user and
  private export path. Update private peer configuration only when established;
  do not infer an address from the source label or bypass host-key checking.
- Install the accepted Go release user-locally on Workshop; check source version,
  binary SHA256, PATH, rollback and offline display. Preserve existing private
  metadata/configuration and use stable `source_id=Workshop`.
- Configure the reverse peer and explicitly opt in to its five-minute user timer.
  Verify 0700 directories / 0600 files, status and user-manager lifecycle without
  changing Linger. Brat-girl's timer does not install or trigger a remote exporter.
- Demonstrate a real validated automatic pull in each direction and distinguish
  transfer success from stale observation timestamps and incomplete coverage.
- Compare both native reports using the same immutable export pair and evaluation
  cutoff/day/timezone. Verify duplicate imports stay idempotent and totals obey
  `total=input+output` and `input=cached+uncached`. Never sum account quotas/credits.
- Demonstrate actual offline-to-online catch-up: collect metadata while isolated,
  reconnect, retain last-good imports on failure and recover on subsequent timer
  runs. The older manual sync and synthetic recovery tests are not a substitute
  for this new automatic two-host acceptance.

CT-003 remains only a trigger/contract in codex-top. Wiring AI LAB skills is not
part of this merge or Workshop acceptance and would need separate authorization.
Private counters, endpoints, reports and export snapshots remain outside Git.

## Historical checkpoint — 2026-12-05

The sections below preserve the earlier decisions and handoff. Their statements
that CT-001–003 were not started describe that date, not the current release.
The 2026-12-10 user authorization superseded those limits only for CT-001–003 and
brat-girl installation; AI LAB skills, Workshop installation and Head stay out of
scope. Historical implementation checkpoint:
`faecceaa39636a0c5ae3be075aa2a608254cc301`.

## Decisions and verified existing behavior

- **Keep the functioning Go implementation.** No Go-to-Rust migration, rewrite,
  new language selection, installation or runtime change is authorized.
- codex-top and AI LAB remain **independent repositories**. AI LAB records only
  a handoff pointer and integration boundary; codex-top owns this backlog.
- Existing architecture is a Go CLI with separate log parsing, usage/ledger,
  configuration/history and output packages. Version-1 exports/imports already
  support private multi-host metadata with validation, stable pseudonymous IDs,
  duplicate/fork-prefix suppression and atomic local exports. Manual SSH/rsync
  transfer is documented; automatic transfer is not implemented.
- Exports and pseudonyms are **private**, not anonymized public data. No prompts,
  responses, raw logs, authentication, session records or private measurements in
  Git. Synthetic fixtures only. No private-data copy into the AI LAB repository.

Review sources: [README](../README.md), [event types](../internal/codexlog/event.go),
[reader](../internal/codexlog/reader.go), [ledger schema](../internal/ledger/model.go)
and the existing ledger/output tests. Tracked documentation is currently the
README; its existing roadmap and limitations remain open, not silently replaced.
No tracked Rust discussion/ADR or Rust-related commit was found in the available
checkout/history. Historical chat-only Rust proposals cannot be reliably recovered
from this source review; recover any original notes before claiming a prior
architecture decision. Do not copy raw conversations into Git.

## Future tasks — documented only, not started

### CT-001 — Permanent installation on Workshop and brat-girl

Plan reproducible, version/checksum-verified installation on both peers, recording
source/build version and rollback to the previous working Go binary. Review the
current Go toolchain prerequisite and choose user-level paths only in that future
task; do not make a temporary acceptance-test checkout a permanent installation.
Preserve private data and existing configuration. Verify offline startup and
capabilities on each host. **No installation performed by this checkpoint.**

### CT-002 — Automatic secure private metadata synchronization

Build on existing allowlisted export/import contracts and existing SSH trust,
not copying `CODEX_HOME`, raw session logs or credentials. Decide an explicit
opt-in transport/trigger, host identities, atomic replacement and freshness/conflict
policy. Preserve mode 0700 directories / 0600 files, schema/size validation and
idempotent duplicate suppression. Handle offline peers, partial transfers and
stale imports visibly. Test with synthetic duplicate/fork/out-of-order/malformed
fixtures. No automatic synchronizer, daemon, keys or transport choice implemented.

### CT-003 — Optional non-blocking AI LAB start/handoff integration

Future integration with `$ailab-start` and `$ailab-handoff` must be **optional and
non-blocking**: absent codex-top, missing data, offline peers or bounded command
failure may produce a clear informational warning, never block AI LAB startup,
Git portability checks, handoff or production safety. Reuse an explicit codex-top
CLI contract rather than importing its source or storing metadata in AI LAB.
Private sync success/failure must be reported separately from Git handoff success.
Agree the contract here first; any AI LAB skill/helper change is a separately
approved task in AI LAB. No hooks or dependencies are added now.

### CT-004 — Context-window monitoring per agent/session

Investigate observable per-agent/session context capacity, occupied tokens,
utilization and observation time/source, separately from cumulative usage, quota,
cached-input and billing counters. Verify CLI versus VS Code data availability;
never infer current occupancy from cumulative token totals or assume one global
capacity. Missing attribution/capacity must be unavailable/unknown, not invented.
Support changing capacities and stale observations; protect identities privately.
The current token payload/ledger does not expose a context/compaction model.

### CT-005 — Context-compaction observations

Investigate reliable events/fields before implementation. Proposed measurements:

- Capacity and tokens before/after, with attribution/source and observation times.
- Utilization before/after: `100 * occupied / capacity` when capacity is known.
- Released context: `before - after`; reduction: `100 * (before-after) / before`.
- Compression ratio: `before / after`, only for a valid positive denominator.
- Start/end event timestamps and duration **only when the source supports them**.
  A before/after observation interval is not the true compaction duration.

Distinguish explicit compaction events from suspected occupancy drops, model/
capacity changes, new sessions and missing data; do not count cumulative usage
reductions as freed context. Preserve rounding/uncertainty and unknown fields.
Use synthetic examples for tests; validate zero denominators, event ordering,
repeat/import deduplication, capacity changes and concurrent agents.

A user-reported VS Code compaction observation was preserved in a private local
note outside Git, including displayed values and a bounded observation interval.
It is not a verified parser contract or a universal context capacity. Exact
measurements and session data are intentionally absent here. The note was initially
local-only; the later authorized manual transfer is recorded below. Automated
peer synchronization has not been implemented or exercised.

## Rust — historical considerations versus future proposals

**Decided now:** retain Go and the working package architecture. There is no
verified decision to migrate, select Rust for a component or change the native
interface. The user recalls earlier Rust architecture/use-case discussions, but
no preserved project source was found to substantiate their detailed conclusions.
Recover and classify original decisions/proposals first rather than inventing them.

**Investigation areas, not decisions:** identify what practical requirement Rust
would solve, if any; compare maintainability, parsing/ledger correctness, deployment
and measured resource needs with the current Go implementation. Keep CLI, domain
accounting, private transport and rendering boundaries explicit. Any language
comparison must preserve privacy, import/schema compatibility and accounting
semantics. No performance or safety improvement is assumed from language alone.

**Future proposals only:** an optional isolated prototype or specialized component
could be evaluated if an actual requirement justifies it; possible evaluation
areas include log/event ingestion, reusable accounting core or interactive TUI.
These are candidate study areas, not recovered historical choices or approved work.
No Rust toolchain, crates, FFI boundary, migration plan or implementation is selected.
Synthetic contract/parity tests and a reversible benchmark plan would precede any
separately approved experiment. Retaining Go may remain the final outcome.

## Existing roadmap / residual items preserved

- CSV history export, per-model usage, optional interactive TUI, detailed trends.
- Advanced history is deferred; the legacy history file remains untouched.
- No account-selection UI yet; source IDs are labels, not trusted host identity.
- Credits observations do not establish billed usage/payment attribution.
- Incomplete/stale/conflicting observations and missing logs remain visible.

## Validation and precise continuation

Documentation/source review only. No Go/Rust code changed and no new tests, build,
installation, sync, runtime, telemetry collector or service command was run.
Review documentation diff and Git privacy before the normal commit/push. Existing
ignored `codex-top-test` in the temporary acceptance checkout is not committed,
installed, replaced or certified portable by this checkpoint.

For the next session: fetch this repository's `feature/quota-finops` normally,
read this file and the README. Restore access to any private observation through
an explicitly authorized private channel (not Git); locate original Rust notes if
available. Await task-specific approval before CT-001–005 or Rust investigation.
The next AI LAB handoff must mention these open tasks and the independent codex-top
checkpoint; it must not claim private-note synchronization succeeded.


## Closing handoff — manual private sync completed (2026-12-05)

The user separately authorized one **manual** SSH/rsync export/import operation,
not installation, automation, code changes or a language migration. Used the
existing Go test binaries on Workshop and brat-girl; no permanent binary changed.

- Fresh per-host allowlisted exports retained as an immutable common input pair.
  Both native importers produced identical token/quota/credit report bodies
  (excluding evaluation-clock heading), with matching export hashes. The empty
  local session source in the frozen checks prevents ongoing session writes from
  changing the compared snapshot; ordinary combined mode also succeeds on both.
- Repeated imports of each exact source snapshot leave accounting unchanged on
  both hosts. Verified total=input+output, input=cached+uncached and cache-hit
  ratios. Quotas/credits use latest observations, never a sum across machines.
- Both sources report incomplete coverage; the peer's last usage observation is
  stale. Fresh export/transfer does not make old observations fresh or recover
  absent logs. Live totals after the common snapshot can legitimately differ.
- The private compaction note is now on **both hosts**, hash-identical, mode0600.
  Private exports/imports, frozen reports and validation evidence remain under
  each user's XDG codex-top data directory (`handoff-20261205`); no exact counters,
  quota/credit values, raw logs or session data are committed here.
- One diagnostic assertion initially expected a cross-source display warning
  for same-source duplicate imports. Source review showed the warning applies
  only across sources. The corrected numeric duplicate check passed on both;
  no application change or new Go build/test suite was needed.

Git/source portability and private synchronization are independent outcomes.
This documentation checkpoint is pushed on `feature/quota-finops`; brat-girl's
existing source checkout was not pulled/switched or installed by the sync task.
On the next codex-top development session, cleanly fetch/fast-forward that same
branch before reading this status. Existing ignored temporary binaries are not
part of Git portability; source is recoverable from the remote.

CT-001–005 and all Rust proposals remain **not started**; manual sync is not an
automatic sync implementation or AI LAB skill integration. Next: read this status
and await a separately scoped task. Preserve Go and existing accounting/privacy.
