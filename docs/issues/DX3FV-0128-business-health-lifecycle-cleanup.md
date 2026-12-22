# DX3FV-0128: Clean up business_health rows when businesses are deleted or paused

## Root Cause (Phase 5 Scenario J)
Deleting a forward or multiport IX route left stale orphan rows indefinitely in `business_health`,
and pausing a business retained its previous `healthy`/`timeout` status row.

## Fix
- Add `Repository.DeleteBusinessHealth(businessType, businessID)`.
- Remove `business_health` rows atomically inside `DeleteForwardCascade`, on forward pause, and when
  IX routes transition to `paused` or `deleted`.

## Verification
- `go test -race ./internal/store/repo -run TestDeleteBusinessHealthAndForwardCascade`
