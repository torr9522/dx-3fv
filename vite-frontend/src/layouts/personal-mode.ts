export const PERSONAL_MODE_HIDDEN_NAV_PATHS = new Set<string>([
  "/user",
  "/group",
  "/panel-sharing",
]);

export const PERSONAL_MODE_LEGACY_FORWARD_UI_HIDDEN = true;

export function isVisibleInPersonalMode(path: string): boolean {
  return !PERSONAL_MODE_HIDDEN_NAV_PATHS.has(path);
}
