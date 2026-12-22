# DX3FV-0140: Agent-Side Upgrade Timeout, ELF Arch Validation, and Startup Auto-Rollback

## Root Cause
- `handleUpgradeAgent` used `http.Get` (no timeout), did not verify that the downloaded binary was a valid Linux ELF64 executable matching `runtime.GOARCH`, and `buildManagedAgentRestartScript` did not verify service startup or automatically restore `dx-3fv-agent.old` if the new binary crashed on start.

## Fix
- Replaced timeout-less `http.Get` with bounded HTTP clients (3m binary / 30s checksum).
- Added `validateAgentBinaryELFForCurrentArch` (`debug/elf`) prior to backing up or swapping `dx-3fv-agent` and prior to rollback.
- Added post-start `systemctl is-active --quiet` verification in systemd upgrade restart script with automatic fallback restoration from `dx-3fv-agent.old` if startup fails, while preserving `config.json`, `gost.json`, and `gost-traffic-outbox.json`.

## Verification
- `cd go-gost/x && go test -race -v ./socket/...`
