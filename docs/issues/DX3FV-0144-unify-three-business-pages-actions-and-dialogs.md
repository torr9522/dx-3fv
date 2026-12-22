# DX3FV-0144: Unify Action Button Order, Icons, Tooltips, and Delete Confirmation Across Three Business Pages

## Root Cause
- `multiport.tsx` rendered row actions in a different order (`Pencil` before `Activity`), with different icons (`CirclePlay`/`CirclePause` vs `Play`/`Square`), larger default button size (`variant="flat"` vs `size="sm" variant="light"`), and flat protocol chips instead of bordered chips.
- `single-forward.tsx` omitted `title` tooltips on row action buttons and used native `window.confirm` instead of a structured modal detailing deletion impact scope.

## Fix
- Unified row action order (`诊断 -> 编辑 -> 停用/启用 -> [重新收敛] -> 删除`), icons (`Activity`, `Pencil`, `Square`/`Play`, `Trash2`), `size="sm" variant="light"`, `aria-label` + `title` attributes, and bordered protocol chips across `/single-forward`, `/forward`, and `/multiport`.
- Replaced `window.confirm` in `single-forward.tsx` with a HeroUI confirmation modal describing the exact impact scope (stopping the entry listener and releasing its port without affecting other lines), keeping each page's data models, CRUD, Runtime, and Lease lifecycles strictly isolated.

## Verification
- `cd vite-frontend && pnpm run build`
