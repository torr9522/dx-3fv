import assert from "node:assert/strict";
import fs from "node:fs";
import test from "node:test";

test("DX3FV-0228: single-forward and forward group create modals filter node/tunnel availability by (id, protocol)", () => {
  const sf = fs.readFileSync(new URL("./single-forward.tsx", import.meta.url), "utf8");
  const fw = fs.readFileSync(new URL("./forward.tsx", import.meta.url), "utf8");

  assert.match(sf, /group\.entryNodeId === node\.id &&[\s\S]*?=== selectedProtocol/);
  assert.match(sf, /entryNodeId: keepCurrent/);
  assert.match(fw, /\(g\.protocol \|\| ""\)\.toLowerCase\(\)\.trim\(\) === selectedProtocol/);
  assert.match(fw, /tunnelId: keepCurrent/);
});
