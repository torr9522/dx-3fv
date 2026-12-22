import assert from "node:assert/strict";
import fs from "node:fs";
import test from "node:test";

test("DX3FV-0229: multiport edit button remains enabled for paused routes so users can edit landing or raise traffic limit", () => {
  const src = fs.readFileSync(new URL("./multiport.tsx", import.meta.url), "utf8");
  assert.match(
    src,
    /aria-label="编辑"\s+isDisabled=\{\s*route\.observedState !== "active" &&\s*route\.desiredState !== "paused"\s*\}/,
  );
});
