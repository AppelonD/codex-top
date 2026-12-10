#!/bin/sh
# Opt-in timer installation. No root, SSH-key or Linger changes.
set -eu
umask 077
repo_dir=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
unit_dir="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
[ -x "$HOME/.local/bin/codex-top" ] || { echo 'Install the user binary first' >&2; exit 1; }
mkdir -p "$unit_dir"
service_tmp=$(mktemp "$unit_dir/.codex-top-service-XXXXXX")
timer_tmp=$(mktemp "$unit_dir/.codex-top-timer-XXXXXX")
trap 'rm -f -- "$service_tmp" "$timer_tmp"' EXIT HUP INT TERM
cat "$repo_dir/systemd/codex-top-sync.service" > "$service_tmp"
printf '\n[Service]\n' >> "$service_tmp"
# Carry non-default runtime directories into the user manager; no shell eval.
for name in XDG_DATA_HOME XDG_CONFIG_HOME CODEX_HOME; do
    if value=$(printenv "$name"); then
        case "$value" in *'
'*) echo 'Multiline runtime path rejected' >&2; exit 1;; esac
        escaped=$(printf '%s' "$value" | sed 's/\\/\\\\/g;s/"/\\"/g;s/%/%%/g')
        printf 'Environment="%s=%s"\n' "$name" "$escaped" >> "$service_tmp"
    fi
done
cat "$repo_dir/systemd/codex-top-sync.timer" > "$timer_tmp"
for name in codex-top-sync.service codex-top-sync.timer; do
    if [ -f "$unit_dir/$name" ]; then cp -p -- "$unit_dir/$name" "$unit_dir/$name.previous"; fi
done
mv -f -- "$service_tmp" "$unit_dir/codex-top-sync.service"
mv -f -- "$timer_tmp" "$unit_dir/codex-top-sync.timer"
systemctl --user daemon-reload
systemctl --user enable --now codex-top-sync.timer
