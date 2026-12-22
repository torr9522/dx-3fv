# DX3FV-0115: Require Explicit "true" for github_proxy_enabled Config

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: Low (P1)
- **Found By**: Source audit upgrade config parsing
- **Supersedes / Split From**: Round 1 bundled DX3FV-0096 (part 7/7)

## Root Cause

`getGithubProxyConfig` checked `enabledCfg.Value != "false"`, causing empty or malformed config values to silently enable third-party GitHub proxying.

## Fix

Require `strings.EqualFold(strings.TrimSpace(enabledCfg.Value), "true")`.

## Regression Verification

`go test -race ./internal/http/handler -run TestSecurityHardeningAuthzRateLimitAndProxyConfig`
