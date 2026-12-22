# DX3FV-0116: Clean Installer Rollback Residuals and Scope umask 077 to Subshell

- **Status**: Fixed (local normalized branch `fix/v1.0.13-normalized`)
- **Severity**: Medium (P2)
- **Found By**: Source audit M1
- **Supersedes / Split From**: Round 1 bundled DX3FV-0097 (part 1/3)

## Root Cause

`rollback_failed_install` left `/opt/dx-3fv`, `admin.env`, and `Caddyfile.dx3fv-preinstall` behind, blocking re-installation; `save_admin_credentials` leaked `umask 077` globally.

## Fix

Remove empty `/opt/dx-3fv` directories, newly created `admin.env`, and restored `Caddyfile.dx3fv-preinstall` on rollback; run `umask 077` in a subshell.

## Regression Verification

`shellcheck scripts/install.sh`
