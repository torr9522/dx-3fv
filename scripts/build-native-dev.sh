#!/usr/bin/env bash
set -euo pipefail

# Build an internal DX-3FV verification package from a clean Git commit without
# creating a formal release tag or weakening scripts/build-native-release.sh.
# Usage: scripts/build-native-dev.sh [build-id] [output-root]
# Default build-id: dev-<YYYYMMDD>-<shortsha>

repo_root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
if [[ -n "$(git -C "$repo_root" status --porcelain=v1)" ]]; then
  echo "refusing to build internal verification package from a dirty worktree" >&2
  exit 2
fi

commit=$(git -C "$repo_root" rev-parse HEAD)
short_sha=$(git -C "$repo_root" rev-parse --short=7 HEAD)
tree=$(git -C "$repo_root" rev-parse 'HEAD^{tree}')
default_id="dev-$(date -u +%Y%m%d)-${short_sha}"
build_id=${1:-$default_id}
output_root=${2:-"$repo_root/build/dev-releases"}
output_root=$(realpath -m -- "$output_root")
release_name="dx-3fv-${build_id}"
stage="$output_root/$release_name"
go_toolchain=go1.26.11
schema_source="$repo_root/go-backend/internal/store/repo/repository.go"
schema_version=$(sed -nE 's/^const currentSchemaVersion = ([0-9]+)$/\1/p' "$schema_source")

if [[ ! "$schema_version" =~ ^[0-9]+$ ]]; then
  echo "unable to resolve currentSchemaVersion from $schema_source" >&2
  exit 2
fi

# Enforce internal-dev naming so internal packages can never impersonate formal vX.Y.Z releases.
case "$build_id" in
  dev-*|internal-*) ;;
  *)
    echo "internal build id must start with 'dev-' or 'internal-': $build_id" >&2
    exit 2
    ;;
esac
case "$build_id" in
  *[!A-Za-z0-9._+-]*) echo "invalid build id: $build_id" >&2; exit 2 ;;
esac

case "$output_root" in
  /|/root|/opt|/var|/usr|/etc) echo "unsafe output root: $output_root" >&2; exit 2 ;;
esac
[[ "$stage" == "$output_root"/dx-3fv-* ]] || { echo "unsafe stage: $stage" >&2; exit 2; }
if [[ -e "$stage" ]]; then
  rm -rf --one-file-system -- "$stage"
fi
install -d "$stage/bin" "$stage/frontend" "$stage/deploy" "$stage/scripts" \
  "$stage/sbom" "$stage/docs" "$stage/LICENSES" "$stage/migrations"

(
  cd "$repo_root/vite-frontend"
  VITE_APP_VERSION="$build_id" pnpm run build
)
(
  cd "$repo_root/go-backend"
  CGO_ENABLED=0 GOTOOLCHAIN="$go_toolchain" go build -trimpath -ldflags="-s -w" -o "$stage/bin/dx-3fv-paneld" ./cmd/paneld
)
(
  cd "$repo_root/go-gost"
  CGO_ENABLED=0 GOTOOLCHAIN="$go_toolchain" go build -trimpath -ldflags="-s -w -X main.version=$build_id" -o "$stage/bin/dx-3fv-agent" .
)

cp -a "$repo_root/vite-frontend/dist/." "$stage/frontend/"
cp "$repo_root/release/native/dx-3fv-panel.service" "$stage/deploy/"
cp "$repo_root/release/native/dx-3fv-agent.service" "$stage/deploy/"
cp "$repo_root/release/native/dx-3fv.caddy" "$stage/deploy/"
cp "$repo_root/release/native/panel.env.example" "$stage/deploy/"
cp "$repo_root/release/native/agent-config.json.example" "$stage/deploy/"
cp "$repo_root/release/native/agent-gost.json" "$stage/deploy/"
cp "$repo_root/release/native/dx-3fv-panel.logrotate" "$stage/deploy/"
cp "$repo_root/release/native/dx-3fv-agent.logrotate" "$stage/deploy/"
cp "$repo_root/release/native/install-native.sh" "$stage/scripts/"
cp "$repo_root/release/native/upgrade-native.sh" "$stage/scripts/"
cp "$repo_root/release/native/rollback-native.sh" "$stage/scripts/"
cp "$repo_root/release/native/uninstall-native.sh" "$stage/scripts/"
cp "$repo_root/scripts/agent-install.sh" "$stage/scripts/"
cp "$repo_root/release/native/health-check.sh" "$stage/scripts/"
cp "$repo_root/release/native/install-agent-native.sh" "$stage/scripts/"
cp "$repo_root/release/native/dx-3fv-log-cleanup.sh" "$stage/scripts/"
cp "$repo_root/release/native/migrations/README.md" "$stage/migrations/"
cp "$repo_root/LICENSE" "$repo_root/LICENSE-APACHE" "$repo_root/NOTICE" \
  "$repo_root/README.md" "$repo_root/THIRD_PARTY_NOTICES.md" "$stage/"
cp -a "$repo_root/LICENSES/." "$stage/LICENSES/"
for docs_dir in architecture installation upgrade rollback operations security development release; do
  cp -a "$repo_root/docs/$docs_dir" "$stage/docs/"
done
chmod 0755 "$stage/bin/"* "$stage/scripts/"*.sh

target_arch=$(go env GOARCH)
cat >"$stage/MANIFEST" <<MANIFEST_EOF
PRODUCT=DX-3FV
VERSION=$build_id
BUILD_CHANNEL=internal-dev
ARCH=$target_arch
COMMIT=$commit
TREE=$tree
SCHEMA=$schema_version
GO=$(GOTOOLCHAIN="$go_toolchain" go version)
NODE=$(node --version)
PNPM=$(pnpm --version)
BUILT_AT=$(date -u +%Y-%m-%dT%H:%M:%SZ)
MANIFEST_EOF

backend_modules=$(mktemp)
agent_modules=$(mktemp)
frontend_dependencies=$(mktemp)
frontend_licenses=$(mktemp)
cleanup_build_metadata() {
  rm -f -- "$backend_modules" "$agent_modules" \
    "$frontend_dependencies" "$frontend_licenses"
}
trap cleanup_build_metadata EXIT
(
  cd "$repo_root/go-backend"
  GOTOOLCHAIN="$go_toolchain" go list -m -json all >"$backend_modules"
)
(
  cd "$repo_root/go-gost"
  GOTOOLCHAIN="$go_toolchain" go list -m -json all >"$agent_modules"
)
node "$repo_root/scripts/sanitize-go-module-metadata.mjs" \
  "$backend_modules" "$stage/sbom/go-backend-modules.json"
node "$repo_root/scripts/sanitize-go-module-metadata.mjs" \
  "$agent_modules" "$stage/sbom/go-agent-modules.json"
(
  cd "$repo_root/vite-frontend"
  pnpm list --json --depth Infinity >"$frontend_dependencies"
  pnpm licenses list --json --prod >"$frontend_licenses"
)
node "$repo_root/scripts/sanitize-node-metadata.mjs" \
  "$frontend_dependencies" "$stage/sbom/frontend-dependencies.json"
node "$repo_root/scripts/sanitize-node-metadata.mjs" \
  "$frontend_licenses" "$stage/sbom/frontend-production-licenses.json"

(
  cd "$stage"
  sums_tmp=$(mktemp)
  find . -type f ! -name SHA256SUMS | LC_ALL=C sort | xargs sha256sum >"$sums_tmp"
  mv "$sums_tmp" SHA256SUMS
  sha256sum -c SHA256SUMS >/dev/null
)

tar --sort=name --mtime='UTC 2026-01-01' --owner=0 --group=0 --numeric-owner \
  -C "$output_root" -czf "$output_root/$release_name.tar.gz" "$release_name"
(
  cd "$output_root"
  sha256sum "$release_name.tar.gz" >"$release_name.tar.gz.sha256"
)

printf '%s\n' "$stage" "$output_root/$release_name.tar.gz" "$output_root/$release_name.tar.gz.sha256"
