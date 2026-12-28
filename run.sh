#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

if [[ -f "$SCRIPT_DIR/set-turso-env.sh" ]]; then
    # shellcheck disable=SC1091
    source "$SCRIPT_DIR/set-turso-env.sh"
fi

if [[ -z "${SWIKI_TURSO_TOKEN:-}" ]]; then
    echo "ERROR: SWIKI_TURSO_TOKEN is not set." >&2
    echo "Copy set-turso-env.example.sh to set-turso-env.sh and add your token, or export SWIKI_TURSO_TOKEN." >&2
    exit 1
fi

if [[ "$SWIKI_TURSO_TOKEN" == "PASTE_YOUR_NEW_TURSO_TOKEN_HERE" ]]; then
    echo "ERROR: Replace the placeholder in set-turso-env.sh with your real Turso token." >&2
    exit 1
fi

exec go run .
