# DX3FV-0135: Internal Verification Native Build Workflow

## Root Cause
- Under the revised release policy, public RC/beta/alpha tags are no longer created during development, while `scripts/build-native-release.sh` intentionally requires an annotated release tag pointing to `HEAD`.
- Verification builds need the exact same compiler flags, frontend assets, `MANIFEST`, SBOM, and `SHA256SUMS` layout without creating spurious RC tags or weakening formal release checks.

## Fix
- Added `scripts/build-native-dev.sh` requiring a clean worktree and an explicit `dev-*` or `internal-*` build identifier (rejecting formal `vX.Y.Z` identifiers), marking `BUILD_CHANNEL=internal-dev` in `MANIFEST`, and producing `dx-3fv-dev-<date>-<sha>.tar.gz` + `.sha256`.
- Left `scripts/build-native-release.sh` completely unchanged and added `tests/install/build-dev-contract.sh`.

## Verification
- `bash tests/install/build-dev-contract.sh`
- `shellcheck scripts/build-native-dev.sh tests/install/build-dev-contract.sh`
