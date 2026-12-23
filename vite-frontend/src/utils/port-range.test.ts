import assert from "node:assert/strict";
import test from "node:test";

import {
  formatEntryPortHint,
  isPortAllowedInSpec,
  parsePortRangeSegments,
  summarizePortRangeSpec,
} from "./port-range.ts";

test("parses and merges continuous and discontinuous specs", () => {
  assert.deepEqual(parsePortRangeSegments("10001-65535"), [
    { start: 10001, end: 65535 },
  ]);
  assert.deepEqual(parsePortRangeSegments("10001,12000-12005,20000-20002"), [
    { start: 10001, end: 10001 },
    { start: 12000, end: 12005 },
    { start: 20000, end: 20002 },
  ]);
});

test("enforces exact membership and rejects holes", () => {
  assert.equal(isPortAllowedInSpec("10001-65535", 9999), false);
  assert.equal(isPortAllowedInSpec("10001-65535", 10000), false);
  assert.equal(isPortAllowedInSpec("10001-65535", 10001), true);
  assert.equal(isPortAllowedInSpec("10001-65535", 65535), true);
  assert.equal(isPortAllowedInSpec("10001,12000-12005,20000-20002", 16000), false);
  assert.equal(isPortAllowedInSpec("10001,12000-12005,20000-20002", 12003), true);
});

test("formats dynamic host hint without hardcoded 10000-65535", () => {
  const hint = formatEntryPortHint("10001-65535", "入口A", false);
  assert.ok(hint.includes("入口A"));
  assert.ok(hint.includes("10001-65535"));
  assert.ok(!hint.includes("10000-65535"));
  assert.ok(
    summarizePortRangeSpec("10001,12000-12005,20000-20002,30000").includes("等 4 段"),
  );
});
