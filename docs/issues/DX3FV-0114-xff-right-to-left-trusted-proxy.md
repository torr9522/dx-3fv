# DX3FV-0114: Walk X-Forwarded-For Right-to-Left Skipping Trusted Proxies

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: Medium (P1)
- **Found By**: Source audit trusted proxy header parsing
- **Supersedes / Split From**: Round 1 bundled DX3FV-0096 (part 6/7)

## Root Cause

`parseForwardedFor` selected the leftmost XFF entry, allowing clients behind Caddy to spoof arbitrary source IPs.

## Fix

Traverse `X-Forwarded-For` from right to left, returning the first untrusted client IP.

## Regression Verification

`go test -race ./internal/http/handler -run TestParseForwardedForSkipsTrustedProxiesFromRight`
