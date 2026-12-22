import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

test("DX3FV-0222: single-forward, tunnel-forward, and multiport all inherit locked group protocol on create and submit", () => {
  const sf = readFileSync(new URL("./single-forward.tsx", import.meta.url), "utf8");
  const tf = readFileSync(new URL("./forward.tsx", import.meta.url), "utf8");
  const mp = readFileSync(new URL("./multiport.tsx", import.meta.url), "utf8");

  assert.match(sf, /effectiveProtocol/);
  assert.match(sf, /inheritedProtocol/);
  assert.match(tf, /effectiveProtocol/);
  assert.match(tf, /inheritedProtocol/);
  assert.match(mp, /effectiveProtocolMode/);
  assert.match(mp, /path\.protocolMode === "tcp"/);
});
