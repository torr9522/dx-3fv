# DX3FV-0139: Admin Manual Official Agent Artifact Upload & Cache Management

## Root Cause
- When GitHub is slow or unreachable from the Panel host or when deploying an internal verification build, admins had no secure UI/API way to upload a verified DX-3FV `.tar.gz` artifact into the Panel Agent upgrade pipeline.

## Fix
- Added admin-only endpoints `POST /api/v1/node/agent-package/upload`, `/list`, and `/delete`.
- Enforced strict upload guardrails: 150 MiB cap, `.tar.gz` suffix check, optional outer tarball SHA256 verification, tar path-traversal/symlink rejection, `MANIFEST` (`PRODUCT=DX-3FV`, `VERSION`) and `SHA256SUMS` verification, Linux ELF64 `amd64`/`arm64` validation, atomic cache placement, and multipart temp-file cleanup.
- Uploaded packages feed directly into the unified Panel cache and signed Agent pull/rollback flow.

## Verification
- `go test -race -v ./internal/http/handler -run 'TestNodeAgentPackageUpload|TestAgentPackage'`
