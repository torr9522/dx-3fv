# DX3FV-0124: Eliminate implicit TLS fallback for tunnel transport

## Root Cause
When a tunnel or chain hop omitted an explicit `protocol` field, multiple code paths in
`go-backend/internal/http/handler/mutations.go`, `federation.go`, and `vite-frontend/src/pages/tunnel.tsx`
silently fell back to `"tls"`. In addition, `isTCPTunnelProtocol` omitted `"tcp"`, so plain TCP relay
tunnels did not receive `nodelay: true`.

## Fix
- Default omitted tunnel transport protocol to `"tcp"` in backend runtime builders, federation helpers,
  and the tunnel edit UI while keeping explicit existing `"tls"` rows readable/compatible.
- Include `"tcp"` in `isTCPTunnelProtocol` so non-TLS TCP relay tunnels enable TCP `nodelay`.
- Place `TCP` first in the tunnel protocol selector.

## Verification
- Added `TestTunnelProtocolDefaultsToNonTLSTCP` in `go-backend/internal/http/handler/tunnel_non_tls_default_test.go`.
