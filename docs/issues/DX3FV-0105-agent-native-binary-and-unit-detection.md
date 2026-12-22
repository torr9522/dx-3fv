# DX3FV-0105: Detect Native dx-3fv-agent Binary and Systemd Unit While Preserving flux_agent Compatibility

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: High (P1)
- **Found By**: Source audit M2
- **Supersedes / Split From**: Round 1 bundled DX3FV-0095 (part 1/4)

## Root Cause

Online upgrade/rollback hardcoded `/etc/flux_agent/flux_agent` and systemd service `flux_agent`, breaking native `/opt/dx-3fv-agent/current/dx-3fv-agent` deployments.

## Fix

Added `defaultAgentBinaryPath()` preferring the running executable or native DX-3FV path and selected `dx-3fv-agent` service unit in `buildManagedAgentRestartScript` while preserving `flux_agent` fallback.

## Regression Verification

`go test -race ./socket/... -run TestManagedAgentRestartScriptDetectsNativeAndLegacyUnits`
