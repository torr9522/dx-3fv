package handler

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/mod/semver"
)

var (
	formalReleaseVersionPattern = regexp.MustCompile(`^v?(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)
	featureOrDevTagPattern      = regexp.MustCompile(`(?i)^(fix/|feat/|docs-|dev(?:[-+.]|$)|internal[-+.]|v?0\.1\.\d+-)`)
	agentPlatformSuffixPattern  = regexp.MustCompile(`(?i)\s*\([a-z0-9._-]+/[a-z0-9._-]+\)\s*$`)
)

// isInternalDevVersion reports whether a version string identifies an internal
// development or verification build that must never be mistaken for a published
// formal release.
func isInternalDevVersion(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	lower := strings.ToLower(trimmed)
	return lower == "dev" ||
		strings.HasPrefix(lower, "dev-") ||
		strings.HasPrefix(lower, "dev.") ||
		strings.HasPrefix(lower, "internal-") ||
		strings.Contains(lower, "+dev")
}

// isFeatureTag reports whether a tag is a local/feature tag rather than a release.
func isFeatureTag(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	return featureOrDevTagPattern.MatchString(trimmed)
}

// parseFormalReleaseVersion parses a strict formal release version (vMAJOR.MINOR.PATCH
// or MAJOR.MINOR.PATCH). Historical multi-digit patch versions such as v1.0.10,
// v1.0.11, and v1.0.12 are supported alongside v1.1.0+ versions.
func parseFormalReleaseVersion(raw string) (major, minor, patch int, ok bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || isFeatureTag(trimmed) || isInternalDevVersion(trimmed) {
		return 0, 0, 0, false
	}
	matches := formalReleaseVersionPattern.FindStringSubmatch(trimmed)
	if len(matches) != 4 {
		return 0, 0, 0, false
	}
	maj, err1 := strconv.Atoi(matches[1])
	min, err2 := strconv.Atoi(matches[2])
	pat, err3 := strconv.Atoi(matches[3])
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, 0, 0, false
	}
	return maj, min, pat, true
}

// isFormalReleaseVersion reports whether raw is a strict formal product version
// (excluding RC/beta/alpha prereleases, feature tags, and internal dev builds).
func isFormalReleaseVersion(raw string) bool {
	_, _, _, ok := parseFormalReleaseVersion(raw)
	return ok
}

// normalizeSemverVersion normalizes a valid semver string (including historical
// prereleases such as v1.0.1-rc.1 or unprefixed 1.0.10) to canonical v-prefixed
// semver. Feature tags and internal dev builds return "".
func normalizeSemverVersion(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || isFeatureTag(trimmed) || isInternalDevVersion(trimmed) {
		return ""
	}
	candidate := trimmed
	if !strings.HasPrefix(candidate, "v") && !strings.HasPrefix(candidate, "V") {
		candidate = "v" + candidate
	} else if strings.HasPrefix(candidate, "V") {
		candidate = "v" + candidate[1:]
	}
	if !semver.IsValid(candidate) {
		return ""
	}
	return candidate
}

// compareFormalVersions compares two formal product versions numerically.
// Returns (-1, true) if left < right, (0, true) if equal, (1, true) if left > right,
// or (0, false) if either input is not a formal product version.
func compareFormalVersions(left, right string) (int, bool) {
	lmaj, lmin, lpat, lok := parseFormalReleaseVersion(left)
	rmaj, rmin, rpat, rok := parseFormalReleaseVersion(right)
	if !lok || !rok {
		return 0, false
	}
	if lmaj != rmaj {
		if lmaj < rmaj {
			return -1, true
		}
		return 1, true
	}
	if lmin != rmin {
		if lmin < rmin {
			return -1, true
		}
		return 1, true
	}
	if lpat != rpat {
		if lpat < rpat {
			return -1, true
		}
		return 1, true
	}
	return 0, true
}

// nextFormalVersion computes the next formal product version under DX-3FV's
// v1.1.0+ base-10 carry-at-9 policy (v1.1.0..v1.1.9 -> v1.2.0..v1.9.9 -> v2.0.0).
// Historical v1.0.12 advances directly to v1.1.0.
func nextFormalVersion(current string) (string, error) {
	maj, min, pat, ok := parseFormalReleaseVersion(current)
	if !ok {
		return "", fmt.Errorf("invalid formal version: %q", current)
	}
	if maj == 1 && min == 0 && pat >= 12 {
		return "v1.1.0", nil
	}
	if pat < 9 {
		return fmt.Sprintf("v%d.%d.%d", maj, min, pat+1), nil
	}
	if min < 9 {
		return fmt.Sprintf("v%d.%d.0", maj, min+1), nil
	}
	return fmt.Sprintf("v%d.0.0", maj+1), nil
}

func isFormalGitHubRelease(r githubRelease) bool {
	if r.Draft || r.Prerelease {
		return false
	}
	return isFormalReleaseVersion(r.TagName)
}

func sortGitHubReleasesDesc(releases []githubRelease) []githubRelease {
	out := make([]githubRelease, len(releases))
	copy(out, releases)
	sort.SliceStable(out, func(i, j int) bool {
		li := normalizeSemverVersion(out[i].TagName)
		rj := normalizeSemverVersion(out[j].TagName)
		if li != "" && rj != "" {
			if cmp := semver.Compare(li, rj); cmp != 0 {
				return cmp > 0
			}
		}
		if li != "" && rj == "" {
			return true
		}
		if li == "" && rj != "" {
			return false
		}
		return out[i].PublishedAt > out[j].PublishedAt
	})
	return out
}

func filterGitHubReleasesForChannel(releases []githubRelease, channel string) []githubRelease {
	normalizedChannel := normalizeReleaseChannel(channel)
	filtered := make([]githubRelease, 0, len(releases))
	for _, r := range releases {
		if r.Draft {
			continue
		}
		tag := strings.TrimSpace(r.TagName)
		if tag == "" || isFeatureTag(tag) || isInternalDevVersion(tag) {
			continue
		}
		if normalizedChannel == releaseChannelStable {
			if !isFormalGitHubRelease(r) {
				continue
			}
			filtered = append(filtered, r)
			continue
		}
		if r.Prerelease || releaseChannelFromTag(tag) == releaseChannelDev {
			filtered = append(filtered, r)
		}
	}
	return sortGitHubReleasesDesc(filtered)
}


func stripAgentPlatformSuffix(raw string) string {
	return strings.TrimSpace(agentPlatformSuffixPattern.ReplaceAllString(strings.TrimSpace(raw), ""))
}
