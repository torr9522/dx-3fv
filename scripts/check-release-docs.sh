#!/usr/bin/env bash
set -euo pipefail
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEFAULT_VER="$(sed -n 's/^DEFAULT_VERSION="\(v[0-9][^"]*\)"/\1/p' "$ROOT_DIR/scripts/install.sh" | head -n 1)"
AGENT_VER="$(sed -n 's/^VERSION="${VERSION:-\(v[0-9][^}]*\)}"/\1/p' "$ROOT_DIR/scripts/agent-install.sh" | head -n 1)"
[[ -n "$DEFAULT_VER" ]] || { echo "ERROR: missing DEFAULT_VERSION in scripts/install.sh" >&2; exit 1; }
[[ "$DEFAULT_VER" == "$AGENT_VER" ]] || { echo "ERROR: install.sh ($DEFAULT_VER) != agent-install.sh ($AGENT_VER)" >&2; exit 1; }
grep -q "$DEFAULT_VER" "$ROOT_DIR/README.md" || { echo "ERROR: README.md missing $DEFAULT_VER" >&2; exit 1; }
grep -q "$DEFAULT_VER" "$ROOT_DIR/CURRENT_BASELINE.md" || { echo "ERROR: CURRENT_BASELINE.md missing $DEFAULT_VER" >&2; exit 1; }
grep -q "VERSION=${DEFAULT_VER}" "$ROOT_DIR/docs/installation/one-command.md" || { echo "ERROR: docs/installation/one-command.md missing VERSION=${DEFAULT_VER}" >&2; exit 1; }
grep -q "dx-3fv-${DEFAULT_VER}.tar.gz" "$ROOT_DIR/docs/installation/one-command.md" || { echo "ERROR: docs/installation/one-command.md missing dx-3fv-${DEFAULT_VER}.tar.gz" >&2; exit 1; }
echo "CHECK_RELEASE_DOCS_OK: version=${DEFAULT_VER}"
