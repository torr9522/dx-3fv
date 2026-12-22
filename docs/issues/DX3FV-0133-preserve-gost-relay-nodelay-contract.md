# DX3FV-0133: Preserve GOST relay no-nodelay contract for plain TCP tunnels

## Root Cause
`DX3FV-0124` added `"tcp"` to `isTCPTunnelProtocol`, which sets GOST relay `nodelay: true`
metadata. Existing federation contract test `TestBuildFederationServiceConfig_NonTLSProtocol_NoNodelay`
requires plain `"tcp"` relay handlers not to set `nodelay`.

## Fix
- Keep `defaultString(protocol, "tcp")` so omitted protocol never falls back to `"tls"`, while
  preserving `isTCPTunnelProtocol` as `tls|mtls|mtcp`.

## Verification
- Full `go test -p 1 ./...`, `go-gost`, `go-gost/x -race`, `eslint`, `pnpm build`, `shellcheck`, and installer contracts.
