#!/usr/bin/env bash
set -euo pipefail

repo_root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
bash -n "$repo_root/scripts/build-native-dev.sh"
bash -n "$repo_root/scripts/build-native-release.sh"

# Verify formal release script still enforces annotated tag on HEAD.
grep -q 'version must name an annotated tag' "$repo_root/scripts/build-native-release.sh"
# shellcheck disable=SC2016
grep -q 'tag \$version does not point to HEAD' "$repo_root/scripts/build-native-release.sh"

# Verify internal dev build script rejects formal release tags like v1.1.0.
if "$repo_root/scripts/build-native-dev.sh" "v1.1.0" "/tmp/dx3fv-dev-test-reject" 2>/dev/null; then
  echo "expected build-native-dev.sh to reject formal tag v1.1.0" >&2
  exit 1
fi
echo "build-dev-contract.sh PASSED"
