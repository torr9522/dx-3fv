export type CollapsedGroupMap = Record<string, boolean>;

export function pruneCollapsedGroupMap(
  state: CollapsedGroupMap,
  validIds: Iterable<number | string>,
): CollapsedGroupMap {
  const valid = new Set(Array.from(validIds, (id) => String(id)));
  let changed = false;
  const next: CollapsedGroupMap = {};
  for (const [key, value] of Object.entries(state)) {
    if (value === true && valid.has(key)) {
      next[key] = true;
    } else {
      changed = true;
    }
  }
  return changed ? next : state;
}

export function compareByCreatedTimeAsc<
  T extends { id: number; createdTime?: number | null },
>(a: T, b: T): number {
  const ta = Number(a.createdTime ?? 0);
  const tb = Number(b.createdTime ?? 0);
  if (ta !== tb) {
    return ta - tb;
  }
  return a.id - b.id;
}
