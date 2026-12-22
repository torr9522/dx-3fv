# DX3FV-0125: Make durable flow report timestamp immune to Agent/Panel clock skew

## Root Cause (H4)
`flowUpload` compared raw agent wall-clock `X-DX3FV-Flow-Report-Created-At` directly against
panel wall-clock `traffic_reset_at`. If an agent clock lagged behind the panel, fresh post-reset
traffic reports had `createdAt <= traffic_reset_at` and were silently dropped while their receipt
was committed. If an agent clock ran ahead of the panel, pre-reset buffered outbox batches could
appear newer than `traffic_reset_at` and resurrect reset traffic.

## Fix
- Agent sends `X-DX3FV-Flow-Sent-At` alongside `X-DX3FV-Flow-Report-Created-At`.
- Panel derives queue age `ageMs = max(0, sentAt - createdAt)` in the agent's own clock domain and
  projects `effectiveReportAt = serverNow - ageMs` into the panel's clock domain.
- Legacy agents omitting `X-DX3FV-Flow-Sent-At` have future timestamps clamped to `serverNow`.

## Verification
- `go test -race ./internal/http/handler -run TestResolveEffectiveFlowReportCreatedAtClockSkew`
- `cd go-gost/x && go test -race ./service`
