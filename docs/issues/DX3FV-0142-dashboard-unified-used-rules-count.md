# DX3FV-0142: Include Active Multiport IX Routes in Dashboard Used-Rules Count

## Root Cause
- `POST /api/v1/user/package` only returned `forward` rows and `dashboard.tsx` computed `已用规则` from `forwardList.length`, omitting multiport `ix_route` businesses (showing 12 instead of 24 on a 6+6+12 cluster).

## Fix
- Added `Repository.GetRuleUsageSummary` returning `singlePortCount`, `tunnelForwardCount`, `multiportCount` (`ix_route WHERE desired_state <> 'deleted'`), and `totalCount`, strictly excluding soft-deleted rows, Tunnel containers, PathProfiles, groups, dual runtimes, and leases.
- Exposed `ruleSummary` in `userPackage` and updated `use-dashboard-data.ts` + `dashboard.tsx` `已用规则` card and quota percentage calculation to use `ruleSummary.totalCount` with per-type breakdown.

## Verification
- `cd go-backend && go test -race -v ./internal/store/repo -run TestGetRuleUsageSummary`
- `cd vite-frontend && pnpm run build`
