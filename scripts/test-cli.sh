#!/bin/sh
# End-to-end synthetic CLI failures/recovery; no real SSH or systemd commands.
set -eu
umask 077
binary=${1:?Usage: test-cli.sh /absolute/path/to/codex-top}
scratch=$(mktemp -d "${TMPDIR:-/tmp}/codex-top-cli-test-XXXXXX")
trap 'rm -rf -- "$scratch"' EXIT HUP INT TERM
export CODEX_HOME="$scratch/logs" XDG_DATA_HOME="$scratch/data" XDG_CONFIG_HOME="$scratch/config"
mkdir -p "$CODEX_HOME/sessions" "$XDG_CONFIG_HOME/codex-top" "$scratch/tools"
at=$(date -u +%Y-%m-%dT%H:%M:%SZ)
printf '%s\n' '{"type":"session_meta","payload":{"id":"synthetic-cli-session"}}' > "$CODEX_HOME/sessions/synthetic.jsonl"
printf '%s\n' "{\"type\":\"event_msg\",\"timestamp\":\"$at\",\"payload\":{\"type\":\"token_count\",\"info\":{\"total_token_usage\":{\"input_tokens\":80,\"cached_input_tokens\":40,\"output_tokens\":20,\"reasoning_output_tokens\":10,\"total_tokens\":100},\"last_token_usage\":{\"input_tokens\":80,\"cached_input_tokens\":40,\"output_tokens\":20,\"reasoning_output_tokens\":10,\"total_tokens\":100}}}}" >> "$CODEX_HOME/sessions/synthetic.jsonl"
printf '%s\n' '{"source_id":"local","timeout_seconds":2,"peer":{"ssh_host":"synthetic-peer","source_id":"peer","export_path":"exports/peer.json"}}' > "$XDG_CONFIG_HOME/codex-top/config.json"
"$binary" --export > "$scratch/local-report"
data_dir="$XDG_DATA_HOME/codex-top"
mkdir -p "$data_dir/imports"
sed 's/"source_id":"local"/"source_id":"peer"/' "$data_dir/exports/local.json" > "$scratch/peer.json"
cp "$scratch/peer.json" "$data_dir/imports/peer.json"
cat > "$scratch/tools/rsync" <<'STUB'
#!/bin/sh
for dest; do :; done
if [ "${SIMULATED_OFFLINE:-}" = yes ]; then printf '{' > "$dest"; exit 1; fi
cp "$SIMULATED_EXPORT" "$dest"
STUB
printf '#!/bin/sh\nexit 1\n' > "$scratch/tools/systemctl"
chmod 700 "$scratch/tools/rsync" "$scratch/tools/systemctl"
export PATH="$scratch/tools:$PATH" SIMULATED_EXPORT="$scratch/peer.json" SIMULATED_OFFLINE=yes
before=$(sha256sum "$data_dir/imports/peer.json" | cut -d ' ' -f 1)
if "$binary" --sync > "$scratch/sync-output" 2>&1; then echo 'Offline sync unexpectedly succeeded' >&2; exit 1; fi
"$binary" --status | grep -q '"state":"peer-unavailable"'
after=$(sha256sum "$data_dir/imports/peer.json" | cut -d ' ' -f 1)
[ "$before" = "$after" ]
# Local views and the optional trigger must remain successful despite failure.
"$binary" --combined > "$scratch/offline-report"
"$binary" --trigger > "$scratch/trigger-output"
export SIMULATED_OFFLINE=no
"$binary" --sync > "$scratch/recovery-output"
"$binary" --status | grep -q '"state":"ok"'
# Invalid imports degrade to local coverage, not a blocking failure.
printf '{"invalid":true}' > "$data_dir/imports/broken.json"
"$binary" --combined > "$scratch/degraded-report" 2> "$scratch/degraded-warning"
grep -q 'imports unavailable/invalid' "$scratch/degraded-warning"
# Retained metadata still works with all raw logs removed.
rm "$CODEX_HOME/sessions/synthetic.jsonl"
"$binary" > "$scratch/retained-report"
grep -q 'Total          100' "$scratch/retained-report"
printf 'CLI offline/recovery/trigger/degraded-import/retention: PASS\n'
