#!/bin/sh
# Synthetic installation/rollback test. Never touches the real user installation.
set -eu
umask 077
repo_dir=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
scratch=$(mktemp -d "${TMPDIR:-/tmp}/codex-top-install-test-XXXXXX")
trap 'rm -rf -- "$scratch"' EXIT HUP INT TERM
export XDG_DATA_HOME="$scratch/data"
export CODEX_TOP_BIN_DIR="$scratch/bin"
mkdir -p "$CODEX_TOP_BIN_DIR"
printf '#!/bin/sh\necho synthetic-previous-release\n' > "$CODEX_TOP_BIN_DIR/codex-top"
chmod 700 "$CODEX_TOP_BIN_DIR/codex-top"
before=$(sha256sum "$CODEX_TOP_BIN_DIR/codex-top" | cut -d ' ' -f 1)
"$repo_dir/scripts/install.sh"
"$CODEX_TOP_BIN_DIR/codex-top" --version
(cd "$XDG_DATA_HOME/codex-top/current" && sha256sum --status -c SHA256SUMS)
"$repo_dir/scripts/install.sh" --rollback
after=$(sha256sum "$CODEX_TOP_BIN_DIR/codex-top" | cut -d ' ' -f 1)
[ "$before" = "$after" ]
"$repo_dir/scripts/install.sh"
"$CODEX_TOP_BIN_DIR/codex-top" --version
printf 'Synthetic install/checksum/rollback/reinstall: PASS\n'
