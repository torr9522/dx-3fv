import assert from "node:assert/strict";
import test from "node:test";

import { formatLocalAgentVersionMeta } from "./version-update.ts";

test("DX3FV-0157: internal dev builds show local label and never flag updates", () => {
  const meta = formatLocalAgentVersionMeta("dev-20261220-a99ca08 (linux/amd64)");
  assert.equal(meta.label, "dev-20261220-a99ca08 · 内部构建");
  assert.equal(meta.hasUpdate, false);
  assert.equal(meta.color, "secondary");
});

test("DX3FV-0157: formal release versions show local version only", () => {
  const meta = formatLocalAgentVersionMeta("v1.0.12 (debian/amd64)");
  assert.equal(meta.label, "v1.0.12");
  assert.equal(meta.hasUpdate, false);
  assert.equal(meta.color, "default");
});

test("DX3FV-0157: empty version displays safe unknown label", () => {
  const meta = formatLocalAgentVersionMeta("");
  assert.equal(meta.label, "版本未知");
  assert.equal(meta.hasUpdate, false);
});
