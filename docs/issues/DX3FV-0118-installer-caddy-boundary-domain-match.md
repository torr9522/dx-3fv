# DX3FV-0118: Use Boundary-Aware Comment-Stripping Caddy Domain Matching

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: Medium (P2)
- **Found By**: Source audit M1
- **Supersedes / Split From**: Round 1 bundled DX3FV-0097 (part 3/3)

## Root Cause

Raw `grep -R -F "$domain"` matched `#` comments and subdomain substrings in `/etc/caddy`.

## Fix

Added `caddy_domain_configured` stripping `#` comments and matching exact domain token boundaries with contract tests.

## Regression Verification

`shellcheck scripts/install.sh && bash tests/install/installer-contract.sh`
