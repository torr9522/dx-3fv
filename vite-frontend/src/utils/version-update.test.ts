import assert from "node:assert/strict";
import test from "node:test";

import {
  formatDisplayVersion,
  hasVersionUpdate,
  isFormalReleaseVersion,
  isInternalDevVersion,
  stripAgentPlatformSuffix,
} from "./version-update.ts";

test("stripAgentPlatformSuffix removes trailing (os/arch) metadata", () => {
  assert.equal(stripAgentPlatformSuffix("v1.0.12 (debian/amd64)"), "v1.0.12");
  assert.equal(
    stripAgentPlatformSuffix("v1.0.13-rc.2 (debian/amd64)"),
    "v1.0.13-rc.2",
  );
  assert.equal(
    stripAgentPlatformSuffix("dev-20261219-0bd63ca (linux/arm64)"),
    "dev-20261219-0bd63ca",
  );
});

test("version classification and comparison handle agent platform suffix", () => {
  assert.equal(isFormalReleaseVersion("v1.0.12 (debian/amd64)"), true);
  assert.equal(isFormalReleaseVersion("v1.0.13-rc.2 (debian/amd64)"), false);
  assert.equal(isInternalDevVersion("dev-20261219-0bd63ca (debian/amd64)"), true);
  assert.equal(hasVersionUpdate("v1.0.10 (debian/amd64)", "v1.0.12"), true);
  assert.equal(hasVersionUpdate("v1.0.12 (debian/amd64)", "v1.0.12"), false);
  assert.equal(hasVersionUpdate("v1.0.12 (debian/amd64)", "v1.1.0"), true);
  assert.equal(hasVersionUpdate("dev-20261219-0bd63ca (debian/amd64)", "v1.1.0"), false);
});

test("formatDisplayVersion does not prepend v to internal dev builds", () => {
  assert.equal(formatDisplayVersion("dev-20261219-0bd63ca"), "dev-20261219-0bd63ca");
  assert.equal(formatDisplayVersion("v1.0.12"), "v1.0.12");
  assert.equal(formatDisplayVersion("1.1.0"), "v1.1.0");
  assert.equal(formatDisplayVersion("v1.0.12 (debian/amd64)"), "v1.0.12");
});
