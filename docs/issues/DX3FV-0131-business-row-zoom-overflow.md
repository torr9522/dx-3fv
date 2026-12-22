# DX3FV-0131: Fix business row action buttons overflowing card border at 150% zoom

## Root Cause (Phase 7 visual audit)
`ForwardBusinessRow` switched to a 4-column grid at `md:` (`768px`) with fixed minimum column
widths totaling 536px plus gaps. At 150% browser zoom on a 1440px desktop (960px effective width
minus the sidebar), the 4th `_auto` action column overflowed the card's right border and stacked
into a vertical column.

## Fix
- Use a balanced 2-column grid on `md:` (`768px-1279px`) and switch to the 4-column single-row
  layout at `xl:` (`>=1280px`), keeping desktop, 125%/150% zoom, and mobile layouts clean.

## Verification
- `cd vite-frontend && pnpm run build` + re-verified via Phase 9 Chromium 150% zoom screenshot.
