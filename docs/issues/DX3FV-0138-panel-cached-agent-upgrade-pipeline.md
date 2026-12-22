# DX3FV-0138: Panel Unified Download, Verification, Cache, and Authenticated Agent Upgrade Pull

## Root Cause
- `upgrade.go` still instructed Agents to download legacy `gost-{ARCH}` binaries directly from GitHub, which do not exist in DX-3FV native releases (`dx-3fv-vX.Y.Z.tar.gz`) and fail/stall on China ingress nodes (GZ2/QHIX2) that have poor direct GitHub connectivity.
- Concurrent upgrade calls on the same node had no per-node mutex guard.

## Fix
- Added Panel-side release artifact cache (`agent_package_cache.go`) that downloads official `dx-3fv-<ver>.tar.gz` + `.sha256` once, verifies tarball SHA256, rejects tar path traversal and symlinks, checks `MANIFEST` (`PRODUCT=DX-3FV`, `VERSION`) and `SHA256SUMS`, validates Linux ELF64 architecture (`amd64`/`arm64`), and caches `dx-3fv-agent` + `.sha256` atomically.
- Added HMAC-signed short-lived Agent download endpoint `GET /flow/agent-package` (compatible with existing Caddy `@backend` proxy rules and existing deployed Agents substituting `{ARCH}`).
- Added per-node upgrade locking and `POST /api/v1/node/version-status` reporting formal release check status without falsely labeling unknown states as latest.

## Verification
- `go test -race -v ./internal/http/handler -run 'TestAgentPackage|TestNodeUpgradeLock|TestFormalRelease|TestHasNewer'`
