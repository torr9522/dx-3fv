# DX3FV-0130: Localize Dashboard greeting to Chinese

## Root Cause (Phase 7 visual audit)
`/dashboard` rendered hardcoded English `"Good morning, ..."` and
`"Here's what's happening with your network today."` inside an otherwise Chinese admin UI.

## Fix
- Localize Dashboard header greeting and subtitle to concise Chinese.

## Verification
- `cd vite-frontend && pnpm run build`
