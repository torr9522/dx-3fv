# DX3FV-0106: Enforce 0600 Permissions on Agent config.json Writes

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: Medium (P1)
- **Found By**: Source audit M5
- **Supersedes / Split From**: Round 1 bundled DX3FV-0095 (part 2/4)

## Root Cause

`updateLocalConfigJSON` wrote `config.json` containing the node secret with mode `0644` and did not tighten existing file permissions.

## Fix

Write `config.json` with mode `0600` and call `os.Chmod(path, 0600)`.

## Regression Verification

`go test -race ./socket/... -run TestUpdateLocalConfigJSONEnforces0600`
