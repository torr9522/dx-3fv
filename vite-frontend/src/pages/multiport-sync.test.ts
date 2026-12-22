import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

import { needsIXRouteConfigSync } from "./multiport-sync.ts";

test("DX3FV-0221: normal active and paused multiport routes hide manual sync button", () => {
  assert.equal(
    needsIXRouteConfigSync({ desiredState: "active", observedState: "active" }),
    false,
  );
  assert.equal(
    needsIXRouteConfigSync({ desiredState: "paused", observedState: "paused" }),
    false,
  );
});

test("DX3FV-0221: abnormal or mismatched multiport routes surface manual sync button", () => {
  for (const state of [
    { desiredState: "active", observedState: "degraded" },
    { desiredState: "active", observedState: "pending" },
    { desiredState: "active", observedState: "error" },
    { desiredState: "active", observedState: "failed" },
    { desiredState: "active", observedState: "missing" },
    { desiredState: "active", observedState: "paused" },
    { desiredState: "paused", observedState: "active" },
    { desiredState: "deleted", observedState: "cleanup_pending" },
  ]) {
    assert.equal(
      needsIXRouteConfigSync(state),
      true,
      `expected sync action visible for ${JSON.stringify(state)}`,
    );
  }
});

test("DX3FV-0221: multiport.tsx no longer uses technical term 重新收敛", () => {
  const src = readFileSync(new URL("./multiport.tsx", import.meta.url), "utf8");
  assert.doesNotMatch(src, /重新收敛/);
  assert.match(src, /重新同步配置/);
  assert.match(src, /needsIXRouteConfigSync/);
});
