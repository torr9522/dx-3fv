# DX-3FV v1.0.13-rc.2 (Local Normalized Candidate)

- Base formal release: `v1.0.12` (Product commit `3b2ff6a69ccc872a5f456f882b90e297988184a3`, docs closeout `ef31d0c9ea62bdca277f2ecff3b487554958b044`)
- Schema version: `15` (unchanged)
- Branch: `fix/v1.0.13-normalized` (local only; not pushed to GitHub)

## Highlights
- Normalized all Round 1 fixes into 29 single-concern atomic commits (`DX3FV-0089..0091`, `0093`, `0099..0123`) with zero production code diff vs Round 1 candidate, then added 10 Round 2 engineering & UX fixes (`DX3FV-0124..0133`):
  - **Non-TLS transport enforcement (`DX3FV-0124`, `DX3FV-0133`)**: Eliminated implicit `"tls"` fallback across backend runtime builders, federation helpers, and tunnel UI; preserved explicit `"tls"` read compatibility and GOST relay non-TLS no-nodelay contract.
  - **Durable flow outbox hardening (`DX3FV-0125`, `DX3FV-0126`)**: Eliminated Agent↔Panel wall-clock skew via `X-DX3FV-Flow-Sent-At` queue-age projection and quarantined corrupt `gost-traffic-outbox.json` files while skipping invalid entries.
  - **Auto-health deadline & lifecycle (`DX3FV-0127`, `DX3FV-0128`)**: Propagated outer 10s context deadline into IX route auto-health legs and cleaned up `business_health` rows on delete/pause.
  - **Dashboard & responsive UX polish (`DX3FV-0129..0132`)**: Labeled direct forwards `单端口直连` instead of `未知隧道`, localized dashboard greeting to Chinese, prevented business row action overflow at 150% zoom, and displayed inline failure stage in compact health summaries.
