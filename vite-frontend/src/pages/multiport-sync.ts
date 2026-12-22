export interface IXRouteSyncState {
  desiredState?: string | null;
  observedState?: string | null;
}

const ABNORMAL_OBSERVED_STATES = new Set([
  "degraded",
  "pending",
  "error",
  "failed",
  "missing",
  "cleanup_pending",
]);

/**
 * Only surface the manual "重新同步配置" maintenance action when a multiport
 * route is in an abnormal/unsynced runtime state. Healthy active/paused routes
 * rely on normal edits and automatic background/reconnect recovery without
 * cluttering daily rows.
 */
export function needsIXRouteConfigSync(route: IXRouteSyncState): boolean {
  const desired = String(route.desiredState ?? "").trim().toLowerCase();
  const observed = String(route.observedState ?? "").trim().toLowerCase();

  if (ABNORMAL_OBSERVED_STATES.has(observed)) {
    return true;
  }
  if (desired === "active" && observed !== "active") {
    return true;
  }
  if (desired === "paused" && observed !== "paused") {
    return true;
  }
  return false;
}
