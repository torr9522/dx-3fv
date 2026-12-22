# DX3FV-0134: Formal Release Version Policy & Strict Tag Filtering

## Root Cause
- Release discovery in `upgrade.go` and `system_upgrade.go` picked the first GitHub API entry instead of sorting semantically, and did not reject GitHub releases marked `prerelease: true`, feature tags (`fix/DX3FV-*`, `feat/DX3FV-*`, `v0.1.*-fix-*`), or internal verification build identifiers (`dev-*`).
- Frontend `version-update.ts` extracted arbitrary digits via `\d+`, causing `dev-20261219-<sha>` or `fix/DX3FV-0134` to compare numerically against real versions.

## Fix
- Added strict formal version parsing (`vMAJOR.MINOR.PATCH` / `MAJOR.MINOR.PATCH`), numeric comparison compatible with multi-digit historical tags (`v1.0.10`, `v1.0.11`, `v1.0.12`), and carry-at-9 next-version calculation starting at `v1.1.0`.
- Excluded drafts, prereleases, feature tags, and internal dev builds from formal release lists and sorted formal candidates descending by semantic version.
- Aligned `vite-frontend/src/utils/version-update.ts` to the same formal-version policy.

## Verification
- `go test ./internal/http/handler -run 'TestFormalRelease|TestCompareFormal|TestNextFormal|TestFilterGitHub|TestHasNewer|TestReleaseChannel|TestSystemCheckUpdates'`
- `pnpm run build`
