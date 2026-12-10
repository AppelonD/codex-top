#!/bin/sh
# User-only, versioned installation. Does not alter config, sessions or timers.
set -eu
umask 077
repo_dir=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
data_dir="${XDG_DATA_HOME:-$HOME/.local/share}/codex-top"
bin_dir="${CODEX_TOP_BIN_DIR:-$HOME/.local/bin}"
mkdir -p "$data_dir/releases" "$bin_dir"
exec 9>"$data_dir/install.lock"
flock -n 9 || { echo 'Another installation is running' >&2; exit 1; }
link_atomic() {
    ln -s -- "$1" "$2.new.$$"
    mv -Tf -- "$2.new.$$" "$2"
}
verify() { (cd -- "$1" && sha256sum --status -c SHA256SUMS); }
if [ "${1:-}" = --rollback ]; then
    [ -L "$data_dir/previous" ] && [ -L "$data_dir/current" ] || { echo 'No rollback release' >&2; exit 1; }
    previous=$(readlink -f -- "$data_dir/previous")
    current=$(readlink -f -- "$data_dir/current")
    verify "$previous"
    link_atomic "$previous" "$data_dir/current"
    link_atomic "$current" "$data_dir/previous"
    "$bin_dir/codex-top" --version 2>/dev/null || "$bin_dir/codex-top" --help
    exit 0
fi
[ "$#" -eq 0 ] || { echo 'Usage: install.sh [--rollback]' >&2; exit 1; }
build_dir=$(mktemp -d "$data_dir/releases/.build-XXXXXX")
trap 'rm -rf -- "$build_dir"' EXIT HUP INT TERM
version=$(git -C "$repo_dir" rev-parse HEAD)
if [ -n "$(git -C "$repo_dir" status --porcelain --untracked-files=normal)" ]; then version="$version-dirty"; fi
(cd -- "$repo_dir" && GOTOOLCHAIN=local go build -trimpath -buildvcs=false -ldflags "-X main.version=$version" -o "$build_dir/codex-top" ./cmd/codex-top)
(cd -- "$build_dir" && sha256sum codex-top > SHA256SUMS)
printf '%s\n' "$version" > "$build_dir/VERSION"
checksum=$(sha256sum "$build_dir/codex-top" | cut -d ' ' -f 1)
release="$data_dir/releases/$version-$checksum"
if [ -d "$release" ]; then verify "$release"; else mv -- "$build_dir" "$release"; fi
# Preserve an existing regular user-level binary without touching repo binaries.
if [ -e "$bin_dir/codex-top" ] && [ ! -L "$bin_dir/codex-top" ]; then
    legacy_hash=$(sha256sum "$bin_dir/codex-top" | cut -d ' ' -f 1)
    legacy="$data_dir/releases/legacy-$legacy_hash"
    mkdir -p "$legacy"
    cp -p -- "$bin_dir/codex-top" "$legacy/codex-top"
    (cd -- "$legacy" && sha256sum codex-top > SHA256SUMS)
    printf '%s\n' legacy > "$legacy/VERSION"
    link_atomic "$legacy" "$data_dir/previous"
elif [ -L "$data_dir/current" ]; then
    current=$(readlink -f -- "$data_dir/current")
    if [ "$current" != "$release" ]; then link_atomic "$current" "$data_dir/previous"; fi
elif [ -L "$bin_dir/codex-top" ] && [ -x "$bin_dir/codex-top" ]; then
    # Preserve the resolved existing executable, even when it is a custom symlink.
    legacy_hash=$(sha256sum "$bin_dir/codex-top" | cut -d ' ' -f 1)
    legacy="$data_dir/releases/legacy-$legacy_hash"
    mkdir -p "$legacy"
    cp -pL -- "$bin_dir/codex-top" "$legacy/codex-top"
    (cd -- "$legacy" && sha256sum codex-top > SHA256SUMS)
    printf '%s\n' legacy > "$legacy/VERSION"
    link_atomic "$legacy" "$data_dir/previous"
fi
link_atomic "$release" "$data_dir/current"
link_atomic "$data_dir/current/codex-top" "$bin_dir/codex-top"
verify "$release"
"$bin_dir/codex-top" --version
printf 'Installed with SHA256 %s\n' "$checksum"
