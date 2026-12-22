# DX3FV-0136: Standardize Business Protocol Order and TCP+UDP Default

## Root Cause
- `single-forward.tsx` defaulted new direct forwards to `tcp` and ordered options as `TCP / UDP / TCP+UDP`.
- `multiport.tsx` ordered options as `TCP / UDP / TCP+UDP`.
- `forward.tsx` did not expose a protocol selector in the create/edit modal and fell back to `tcp` when displaying omitted values.

## Fix
- Standardized business protocol option order across all three pages to `TCP`, `TCP+UDP`, `UDP`.
- Set new rule default to `TCP+UDP` (`tcp+udp` / `tcp_udp`) while preserving explicit `tcp`, `udp`, and `tcp+udp` values on edit.
- Exposed the protocol selector in `forward.tsx` create/edit modal and passed `protocol` explicitly to `createForward` / `updateForward`.

## Verification
- `pnpm run build`
