import assert from "node:assert/strict";
import test from "node:test";
import {
  compareByCreatedTimeAsc,
  pruneCollapsedGroupMap,
} from "./group-collapse-storage.ts";

test("DX3FV-0155: compareByCreatedTimeAsc sorts by createdTime then id deterministically", () => {
  const items = [
    { id: 3, createdTime: 2000 },
    { id: 5, createdTime: 1000 },
    { id: 2, createdTime: 1000 },
  ];
  const sorted = [...items].sort(compareByCreatedTimeAsc);
  assert.deepEqual(
    sorted.map((x) => x.id),
    [2, 5, 3],
  );
});

test("DX3FV-0155: pruneCollapsedGroupMap removes deleted group IDs and keeps surviving ones", () => {
  const initial = { "1": true, "2": true, "99": true, "3": false };
  const pruned = pruneCollapsedGroupMap(initial, [1, 2]);
  assert.deepEqual(pruned, { "1": true, "2": true });
  // No-op returns exact same reference to avoid needless React re-renders
  assert.equal(pruneCollapsedGroupMap(pruned, [1, 2]), pruned);
});
