# DX3FV-0126: Quarantine corrupt traffic outbox file and skip malformed batches

## Root Cause (H4)
`loadTrafficOutboxQueue` returned a fatal error whenever `gost-traffic-outbox.json` contained
malformed JSON or a single batch with an empty report ID/items slice, permanently blocking all
subsequent outbox enqueues and drains until manual operator intervention.

## Fix
- Quarantine unparseable outbox files (`gost-traffic-outbox.json.corrupt.<timestamp>`) and recover
  to an empty queue so new traffic reports continue uninterrupted.
- Drop invalid empty entries while preserving and re-persisting valid sibling batches.
- Retain read compatibility with legacy single-batch outbox JSON files.

## Verification
- `cd go-gost/x && go test -race ./service -run TestTrafficOutbox`
