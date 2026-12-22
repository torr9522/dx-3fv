# DX3FV-0145: Read Node Business TLS Policy Inside Active Transaction to Prevent SQLite Deadlock

## Root Cause
- `tunnelCreate` and `tunnelUpdate` called `validateTunnelNodeBusinessTLSPolicy` while holding an open SQLite transaction (`tx` / `validationTx`), and the policy helper queried `h.repo.DB()` outside that transaction. Because SQLite opens with `MaxOpenConns(1)`, the query deadlocked waiting for the connection held by the active transaction.

## Fix
- Added `getNodeForbidBusinessTLSSetTx(tx)` and `validateTunnelNodeBusinessTLSPolicyTx(tx, state)` so tunnel creation and update read the policy config inside the active DB transaction.
- Added `TestValidateTunnelNodeBusinessTLSPolicyTxDoesNotDeadlockSQLite` regression test.

## Verification
- `cd go-backend && go test -v ./internal/http/handler -run 'TestTunnelUpdateDatabaseValidationPreservesSharedRuntime|TestValidateTunnelNodeBusinessTLSPolicyTx|TestNodeBusinessTLSPolicy'`
