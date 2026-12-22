import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";

test("DX3FV-0226: /forward refreshes groups after deleting a forward and computes empty tunnel groups from live forwards", () => {
  const src = fs.readFileSync(path.resolve(import.meta.dirname, "forward.tsx"), "utf8");
  const confirmStart = src.indexOf("const confirmDelete = async");
  assert.ok(confirmStart > 0);
  const confirmBody = src.slice(confirmStart, confirmStart + 2400);
  const loadCalls = confirmBody.match(/await loadData\(false\);/g) || [];
  assert.ok(loadCalls.length >= 2, `expected loadData(false) after normal and force delete, got ${loadCalls.length}`);
  assert.match(src, /!forwards\.some\(\(item\) => item\.tunnelId === group\.tunnelId\)/);
});
