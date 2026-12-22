# DX3FV-0113: Gate WHMCS Captcha Bypass Header Behind Explicit Config Flag

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: High (P1)
- **Found By**: Source audit unauthenticated header trust
- **Supersedes / Split From**: Round 1 bundled DX3FV-0096 (part 5/7)

## Root Cause

Any unauthenticated client setting `X-FLVX-API-Client: whmcs` unconditionally bypassed Cloudflare Turnstile captcha verification.

## Fix

Require `whmcs_captcha_bypass_enabled == "true"` in `vite_config` (default disabled) before honoring the WHMCS bypass header.

## Regression Verification

`go test -race ./tests/contract -run TestCaptchaVerifyLoginContract`
