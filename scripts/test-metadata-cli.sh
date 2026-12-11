#!/bin/sh
# CT-008 opt-in integration regression. Only temporary synthetic data is used.
set -eu
umask 077
binary=${1:?Usage: test-metadata-cli.sh /absolute/path/to/test-binary}
scratch=$(mktemp -d "${TMPDIR:-/tmp}/codex-top-metadata-test-XXXXXX")
trap 'rm -rf -- "$scratch"' EXIT HUP INT TERM
export CODEX_HOME="$scratch/logs" XDG_DATA_HOME="$scratch/data" XDG_CONFIG_HOME="$scratch/config"
mkdir -p "$CODEX_HOME/sessions" "$scratch/tools"
at=$(date -u +%Y-%m-%dT%H:%M:%SZ)
cat > "$CODEX_HOME/sessions/synthetic.jsonl" <<FIXTURE
{"timestamp":"$at","type":"session_meta","payload":{"id":"PRIVATE_SESSION","cwd":"PRIVATE_PROJECT","base_instructions":"PRIVATE_PROMPT"}}
{"timestamp":"$at","type":"event_msg","payload":{"type":"task_started","turn_id":"PRIVATE_TURN","turn_attribution":{"turn_trigger":"guardian_review"}}}
{"timestamp":"$at","type":"token_usage_record","payload":{"response_id":"PRIVATE_RESPONSE","turn_id":"PRIVATE_TURN","usage":{"input_tokens":16,"cached_input_tokens":8,"output_tokens":4,"reasoning_output_tokens":2,"total_tokens":20}}}
{"timestamp":"$at","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":16,"cached_input_tokens":8,"output_tokens":4,"reasoning_output_tokens":2,"total_tokens":20},"last_token_usage":{"input_tokens":16,"cached_input_tokens":8,"output_tokens":4,"reasoning_output_tokens":2,"total_tokens":20}}}}
FIXTURE
"$binary" --source synthetic --export > "$scratch/v1-report"
active="$XDG_DATA_HOME/codex-top/exports/synthetic.json"
before=$(sha256sum "$active" | cut -d ' ' -f 1)
# Any accidental network/manager dispatch during CT-008 is a test failure.
printf '#!/bin/sh\ntouch "$CT008_FORBIDDEN_CALL"\nexit 1\n' > "$scratch/tools/rsync"
cp "$scratch/tools/rsync" "$scratch/tools/systemctl"
chmod 700 "$scratch/tools/rsync" "$scratch/tools/systemctl"
export PATH="$scratch/tools:$PATH" CT008_FORBIDDEN_CALL="$scratch/unexpected-call"
"$binary" --source synthetic --session-metadata --metadata-json --metadata-export > "$scratch/report" 2> "$scratch/export-message"
shadow="$XDG_DATA_HOME/codex-top/metadata-v2/exports/synthetic.json"
[ -f "$shadow" ]
if grep -q 'PRIVATE_' "$shadow" "$scratch/report"; then echo 'Private content escaped allowlist' >&2; exit 1; fi
"$binary" --source synthetic --session-metadata --metadata-json --metadata-import "$active" --metadata-import "$shadow" --metadata-import "$shadow" > "$scratch/merged-report"
grep -q '"total":{"input_tokens":16,"cached_input_tokens":8,"output_tokens":4,"reasoning_output_tokens":2,"total_tokens":20}' "$scratch/merged-report"
after=$(sha256sum "$active" | cut -d ' ' -f 1)
[ "$before" = "$after" ] && [ ! -e "$scratch/unexpected-call" ]
if "$binary" --session-metadata --sync > /dev/null 2>&1; then echo 'Mixed sync mode accepted' >&2; exit 1; fi
if "$binary" --metadata-json > /dev/null 2>&1; then echo 'Implicit metadata mode accepted' >&2; exit 1; fi
"$binary" --source synthetic --context > "$scratch/context-report"
grep -q 'Occupancy unknown' "$scratch/context-report"
grep -q 'Request input 16' "$scratch/context-report"
if grep -q '%' "$scratch/context-report"; then echo 'Request input became utilization' >&2; exit 1; fi
"$binary" --source synthetic --context --watch > "$scratch/context-watch" 2>&1 &
watch_pid=$!
i=0
while [ "$i" -lt 100 ] && ! grep -q 'Context / Compaction' "$scratch/context-watch"; do
    i=$((i + 1))
    sleep 0.1
done
kill -TERM "$watch_pid" 2>/dev/null || :
wait "$watch_pid"
grep -q 'Context / Compaction' "$scratch/context-watch"
if "$binary" --context --watch --metadata-export > /dev/null 2>&1; then echo 'Watch accepted writes' >&2; exit 1; fi
[ ! -e "$scratch/unexpected-call" ]
after_context=$(sha256sum "$active" | cut -d ' ' -f 1)
[ "$before" = "$after_context" ]
printf 'CT-004/005 CLI context/unknowns/watch-SIGTERM/read-only isolation: PASS\n'
printf 'CT-008 CLI opt-in/v1+v2/dedup/privacy/shadow isolation: PASS\n'
