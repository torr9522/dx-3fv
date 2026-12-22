export type UpdateReleaseChannel = "stable" | "dev";

export const UPDATE_CHANNEL_STORAGE_KEY = "update-release-channel";
export const UPDATE_CHANNEL_CHANGED_EVENT = "updateReleaseChannelChanged";
export const AUTOMATIC_UPDATE_CHECK_STORAGE_KEY =
  "dx3fv-automatic-update-check";
export const AUTOMATIC_UPDATE_CHECK_CHANGED_EVENT =
  "dx3fvAutomaticUpdateCheckChanged";
export const DX3FV_GITHUB_REPOSITORY = "torr9522/dx-3fv";

const CHANNEL_STABLE: UpdateReleaseChannel = "stable";
const CHANNEL_DEV: UpdateReleaseChannel = "dev";

const formalVersionPattern = /^v?(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/;
const prereleaseVersionPattern =
  /^v?(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)-(alpha|beta|rc)(?:[.-]?(\d+))?$/i;
const agentPlatformSuffixPattern = /\s*\([a-z0-9._-]+\/[a-z0-9._-]+\)\s*$/i;

export const stripAgentPlatformSuffix = (version: string): string => {
  return (version || "").trim().replace(agentPlatformSuffixPattern, "").trim();
};

export const formatDisplayVersion = (version: string): string => {
  const cleaned = stripAgentPlatformSuffix(version);
  if (!cleaned) return "";
  if (isInternalDevVersion(cleaned)) {
    return cleaned;
  }
  return `v${cleaned.replace(/^v/i, "")}`;
};

const featureOrDevTagPattern =
  /^(?:fix\/|feat\/|docs-|dev(?:[-+.]|$)|internal[-+.]|v?0\.1\.\d+-)/i;

const VERSION_CACHE_TTL_MS = 10 * 60 * 1000;

type ReleaseItem = {
  tag_name?: string;
  draft?: boolean;
  prerelease?: boolean;
};

type LatestVersionCacheEntry = {
  value: string | null;
  expiresAt: number;
};

const latestVersionCache: Record<
  UpdateReleaseChannel,
  LatestVersionCacheEntry
> = {
  stable: { value: null, expiresAt: 0 },
  dev: { value: null, expiresAt: 0 },
};

const normalizeChannel = (
  value: string | null | undefined,
): UpdateReleaseChannel => {
  return value === CHANNEL_DEV ? CHANNEL_DEV : CHANNEL_STABLE;
};

export const getUpdateReleaseChannel = (): UpdateReleaseChannel => {
  if (typeof window === "undefined") {
    return CHANNEL_STABLE;
  }

  return normalizeChannel(localStorage.getItem(UPDATE_CHANNEL_STORAGE_KEY));
};

export const setUpdateReleaseChannel = (
  channel: UpdateReleaseChannel,
): void => {
  if (typeof window === "undefined") {
    return;
  }

  localStorage.setItem(UPDATE_CHANNEL_STORAGE_KEY, normalizeChannel(channel));
  window.dispatchEvent(new Event(UPDATE_CHANNEL_CHANGED_EVENT));
};

export const getAutomaticUpdateCheckEnabled = (): boolean => {
  if (typeof window === "undefined") return false;

  return localStorage.getItem(AUTOMATIC_UPDATE_CHECK_STORAGE_KEY) === "true";
};

export const setAutomaticUpdateCheckEnabled = (enabled: boolean): void => {
  if (typeof window === "undefined") return;

  localStorage.setItem(
    AUTOMATIC_UPDATE_CHECK_STORAGE_KEY,
    enabled ? "true" : "false",
  );
  window.dispatchEvent(new Event(AUTOMATIC_UPDATE_CHECK_CHANGED_EVENT));
};

const normalizeTag = (tag: string): string => {
  return stripAgentPlatformSuffix(tag).replace(/^v/i, "");
};

export const isInternalDevVersion = (version: string): boolean => {
  const lower = stripAgentPlatformSuffix(version).toLowerCase();

  if (!lower) return false;

  return (
    lower === "dev" ||
    lower.startsWith("dev-") ||
    lower.startsWith("dev.") ||
    lower.startsWith("internal-") ||
    lower.includes("+dev")
  );
};

export const isFormalReleaseVersion = (tag: string): boolean => {
  const trimmed = stripAgentPlatformSuffix(tag);

  if (!trimmed || featureOrDevTagPattern.test(trimmed)) {
    return false;
  }

  return formalVersionPattern.test(trimmed);
};

type ReleaseTagChannel = UpdateReleaseChannel | null;

const releaseChannelFromTag = (
  tag: string,
  prerelease?: boolean,
): ReleaseTagChannel => {
  const trimmed = (tag || "").trim();

  if (!trimmed || featureOrDevTagPattern.test(trimmed)) {
    return null;
  }

  if (!prerelease && formalVersionPattern.test(trimmed)) {
    return CHANNEL_STABLE;
  }

  if (prereleaseVersionPattern.test(trimmed)) {
    return CHANNEL_DEV;
  }

  return null;
};

type VersionParts = {
  valid: boolean;
  numbers: [number, number, number];
  stageRank: number;
  stageNumber: number;
};

const parseVersionParts = (version: string): VersionParts => {
  const trimmed = stripAgentPlatformSuffix(version);

  if (!trimmed || featureOrDevTagPattern.test(trimmed)) {
    return { valid: false, numbers: [0, 0, 0], stageRank: 0, stageNumber: 0 };
  }

  const formalMatch = trimmed.match(formalVersionPattern);

  if (formalMatch) {
    return {
      valid: true,
      numbers: [
        Number.parseInt(formalMatch[1], 10),
        Number.parseInt(formalMatch[2], 10),
        Number.parseInt(formalMatch[3], 10),
      ],
      stageRank: 4,
      stageNumber: 0,
    };
  }

  const preMatch = trimmed.match(prereleaseVersionPattern);

  if (preMatch) {
    const stage = preMatch[4].toLowerCase();
    const stageRank = stage === "rc" ? 3 : stage === "beta" ? 2 : 1;
    const stageNumber = preMatch[5] ? Number.parseInt(preMatch[5], 10) : 0;

    return {
      valid: true,
      numbers: [
        Number.parseInt(preMatch[1], 10),
        Number.parseInt(preMatch[2], 10),
        Number.parseInt(preMatch[3], 10),
      ],
      stageRank,
      stageNumber,
    };
  }

  return { valid: false, numbers: [0, 0, 0], stageRank: 0, stageNumber: 0 };
};

export const compareVersions = (left: string, right: string): number => {
  const a = parseVersionParts(left);
  const b = parseVersionParts(right);

  if (!a.valid && !b.valid) return 0;
  if (!a.valid) return -1;
  if (!b.valid) return 1;

  for (let i = 0; i < 3; i += 1) {
    if (a.numbers[i] !== b.numbers[i]) {
      return a.numbers[i] - b.numbers[i];
    }
  }

  if (a.stageRank !== b.stageRank) {
    return a.stageRank - b.stageRank;
  }

  if (a.stageNumber !== b.stageNumber) {
    return a.stageNumber - b.stageNumber;
  }

  return 0;
};

export const getLatestVersionByChannel = async (
  channel: UpdateReleaseChannel,
): Promise<string | null> => {
  const normalizedChannel = normalizeChannel(channel);
  const now = Date.now();
  const cached = latestVersionCache[normalizedChannel];

  if (cached.value && cached.expiresAt > now) {
    return cached.value;
  }

  const response = await fetch(
    `https://api.github.com/repos/${DX3FV_GITHUB_REPOSITORY}/releases?per_page=50`,
    {
      headers: {
        Accept: "application/vnd.github+json",
      },
    },
  );

  if (!response.ok) {
    return null;
  }

  const releases = (await response.json()) as ReleaseItem[];
  const candidateTags = releases
    .filter((release) => !release.draft && typeof release.tag_name === "string")
    .filter(
      (release) =>
        releaseChannelFromTag(release.tag_name || "", release.prerelease) ===
        normalizedChannel,
    )
    .map((release) => (release.tag_name || "").trim());

  if (candidateTags.length === 0) {
    return null;
  }

  const latest = candidateTags.sort((a, b) => compareVersions(b, a))[0];

  latestVersionCache[normalizedChannel] = {
    value: latest,
    expiresAt: now + VERSION_CACHE_TTL_MS,
  };

  return latest;
};

export const hasVersionUpdate = (
  currentVersion: string,
  latestVersion: string,
): boolean => {
  if (
    isInternalDevVersion(currentVersion) ||
    !isFormalReleaseVersion(latestVersion)
  ) {
    return false;
  }

  const cur = parseVersionParts(normalizeTag(currentVersion));

  if (!cur.valid) {
    return false;
  }

  return compareVersions(currentVersion, latestVersion) < 0;
};

export interface LocalVersionMeta {
  label: string;
  color: "secondary" | "default";
  hasUpdate: boolean;
}

export function formatLocalAgentVersionMeta(nodeVersion?: string): LocalVersionMeta {
  const ver = stripAgentPlatformSuffix(nodeVersion || "");
  if (!ver) {
    return { label: "版本未知", color: "default", hasUpdate: false };
  }
  if (isInternalDevVersion(ver)) {
    return { label: `${ver} · 内部构建`, color: "secondary", hasUpdate: false };
  }
  if (/(?:alpha|beta|rc)/i.test(ver)) {
    return { label: `${ver} · 预发布`, color: "secondary", hasUpdate: false };
  }
  return { label: ver, color: "default", hasUpdate: false };
}
