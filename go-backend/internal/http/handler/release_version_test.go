package handler

import "testing"

func TestFormalReleaseVersionClassification(t *testing.T) {
	validFormal := []string{
		"v1.0.0",
		"v1.0.9",
		"v1.0.10",
		"v1.0.11",
		"v1.0.12",
		"v1.1.0",
		"v1.1.9",
		"v1.2.0",
		"v1.9.9",
		"v2.0.0",
		"1.0.10",
	}
	for _, v := range validFormal {
		if !isFormalReleaseVersion(v) {
			t.Fatalf("expected %q to be a formal release version", v)
		}
	}

	nonFormal := []string{
		"",
		"dev",
		"dev-20261219-def75e4",
		"internal-20261219",
		"v1.0.13-rc.2",
		"v1.1.0-beta.1",
		"v1.1.0-alpha.1",
		"fix/DX3FV-0124",
		"feat/DX3FV-0134",
		"v0.1.76-fix-flow-upload-fail-closed",
		"docs-v1.0.12-context-closeout",
		"v1.0.01",
		"latest",
	}
	for _, v := range nonFormal {
		if isFormalReleaseVersion(v) {
			t.Fatalf("expected %q NOT to be a formal release version", v)
		}
	}
}

func TestCompareFormalVersionsMultiDigitAndCarry(t *testing.T) {
	cases := []struct {
		left, right string
		want        int
	}{
		{"v1.0.9", "v1.0.10", -1},
		{"v1.0.10", "v1.0.12", -1},
		{"v1.0.12", "v1.1.0", -1},
		{"v1.1.0", "v1.1.9", -1},
		{"v1.1.9", "v1.2.0", -1},
		{"v1.9.9", "v2.0.0", -1},
		{"1.0.10", "v1.0.10", 0},
		{"v1.1.0", "v1.0.12", 1},
	}
	for _, tc := range cases {
		got, ok := compareFormalVersions(tc.left, tc.right)
		if !ok || got != tc.want {
			t.Fatalf("compareFormalVersions(%q, %q) = (%d, %v), want (%d, true)", tc.left, tc.right, got, ok, tc.want)
		}
	}
	if _, ok := compareFormalVersions("dev-20261219-def75e4", "v1.1.0"); ok {
		t.Fatalf("dev build must not compare as formal version")
	}
}

func TestNextFormalVersionCarryAtNine(t *testing.T) {
	cases := []struct {
		current string
		want    string
	}{
		{"v1.0.12", "v1.1.0"},
		{"v1.1.0", "v1.1.1"},
		{"v1.1.8", "v1.1.9"},
		{"v1.1.9", "v1.2.0"},
		{"v1.8.9", "v1.9.0"},
		{"v1.9.9", "v2.0.0"},
	}
	for _, tc := range cases {
		got, err := nextFormalVersion(tc.current)
		if err != nil || got != tc.want {
			t.Fatalf("nextFormalVersion(%q) = (%q, %v), want (%q, nil)", tc.current, got, err, tc.want)
		}
	}
}

func TestFilterGitHubReleasesExcludesNonFormalAndSortsSemantically(t *testing.T) {
	input := []githubRelease{
		{TagName: "v1.0.9", Draft: false, Prerelease: false},
		{TagName: "v1.0.13-rc.2", Draft: false, Prerelease: true},
		{TagName: "fix/DX3FV-0124", Draft: false, Prerelease: false},
		{TagName: "dev-20261219-def75e4", Draft: false, Prerelease: false},
		{TagName: "v1.0.10", Draft: false, Prerelease: false},
		{TagName: "v1.1.0", Draft: false, Prerelease: true}, // marked prerelease -> excluded from stable
		{TagName: "v1.0.12", Draft: false, Prerelease: false},
		{TagName: "v1.2.0", Draft: true, Prerelease: false}, // draft -> excluded
	}

	stable := filterGitHubReleasesForChannel(input, releaseChannelStable)
	if len(stable) != 3 {
		t.Fatalf("expected 3 formal stable releases, got %d: %+v", len(stable), stable)
	}
	wantOrder := []string{"v1.0.12", "v1.0.10", "v1.0.9"}
	for i, w := range wantOrder {
		if stable[i].TagName != w {
			t.Fatalf("stable[%d] = %q, want %q", i, stable[i].TagName, w)
		}
	}
}

func TestHasNewerReleasePolicy(t *testing.T) {
	if !hasNewerRelease("1.0.10", "v1.1.0") {
		t.Fatalf("expected 1.0.10 -> v1.1.0 to report update")
	}
	if hasNewerRelease("dev-20261219-def75e4", "v1.1.0") {
		t.Fatalf("internal dev build must not report formal update")
	}
	if hasNewerRelease("v1.0.12", "v1.0.13-rc.2") {
		t.Fatalf("prerelease tag must not be offered as formal update")
	}
	if hasNewerRelease("v1.0.12", "fix/DX3FV-0124") {
		t.Fatalf("feature tag must not be offered as formal update")
	}
}


func TestStripAgentPlatformSuffix(t *testing.T) {
	cases := map[string]string{
		"v1.0.12 (debian/amd64)":             "v1.0.12",
		"v1.0.13-rc.2 (debian/amd64)":        "v1.0.13-rc.2",
		"dev-20261219-0bd63ca (linux/arm64)": "dev-20261219-0bd63ca",
		"v1.1.0":                             "v1.1.0",
	}
	for in, want := range cases {
		if got := stripAgentPlatformSuffix(in); got != want {
			t.Fatalf("stripAgentPlatformSuffix(%q) = %q, want %q", in, got, want)
		}
	}
	if !isInternalDevVersion("dev-20261219-0bd63ca (debian/amd64)") {
		t.Fatalf("expected dev version with platform suffix to be detected as internal dev version")
	}
}
