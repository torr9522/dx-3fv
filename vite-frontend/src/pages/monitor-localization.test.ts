import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";

test("DX3FV-0153: monitor summary cards use Chinese labels instead of untranslated English", () => {
  const src = fs.readFileSync(
    path.join(import.meta.dirname, "monitor.tsx"),
    "utf8",
  );
  assert.match(src, /系统负载/);
  assert.match(src, /活跃连接/);
  assert.match(src, /实时带宽/);
  assert.doesNotMatch(src, />\s*System Load\s*</);
  assert.doesNotMatch(src, />\s*Active Connections\s*</);
  assert.doesNotMatch(src, />\s*Bandwidth\s*</);
});
