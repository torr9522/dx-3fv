# DX3FV-0137: Tunnel Transport Ordering, TLS Risk Warning, and Node-Level Business TLS Restriction

## Root Cause
- Tunnel transport selectors placed `TLS`/`WSS`/`MTLS`/`MWSS` directly after `TCP` without any risk warning or node-level policy enforcement.
- Existing `node.tls` (`SetProtocolBlock`) controls the Agent payload DPI sniffer (`detectTLS`) rather than tunnel transport protocol policy, so it cannot be overloaded without impacting forwarded payload streams.

## Fix
- Reordered tunnel transport selectors to `TCP (推荐) -> MTCP -> KCP -> TLS / WSS / MTLS / MWSS (风险)` with explicit inline TLS risk warning.
- Added schema-compatible (`vite_config`-backed, Schema 15 preserved) per-node `forbidBusinessTls` policy exposed via `node/list`, `node/create`, `node/update`, and cleaned up on `node/delete`.
- Enforced `forbidBusinessTls` in both frontend (`node.tsx` toggle + `tunnel.tsx` disabled TLS keys & form validation) and backend (`tunnelCreate` & `tunnelUpdate`), leaving Panel HTTPS and Agent WSS/HTTPS management channels unaffected.

## Verification
- `go test -race -v ./internal/http/handler -run 'TestIsTLSBusinessTransportProtocol|TestNodeBusinessTLSPolicy|TestTunnelNonTLS|TestBuildFederationServiceConfig'`
- `pnpm run build`
