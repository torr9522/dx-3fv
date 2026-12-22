# DX3FV-0117: Recheck Ports After Installing iproute2 and Validate Unattended Custom Credentials

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: Medium (P2)
- **Found By**: Source audit M1
- **Supersedes / Split From**: Round 1 bundled DX3FV-0097 (part 2/3)

## Root Cause

`preflight` silently skipped port conflict checks when `ss` was absent before `install_dependencies`; `--non-interactive` with `custom` mode hung on `read` when env vars were omitted.

## Fix

Extract `check_required_ports`, invoke after `install_dependencies`, and fail fast when unattended `custom` credentials are missing.

## Regression Verification

`shellcheck scripts/install.sh`
