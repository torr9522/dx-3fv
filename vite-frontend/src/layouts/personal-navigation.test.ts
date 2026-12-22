import assert from "node:assert/strict";
import test from "node:test";

import {
  isVisibleInPersonalMode,
  PERSONAL_MODE_LEGACY_FORWARD_UI_HIDDEN,
} from "./personal-mode.ts";

test("DX3FV-0158: personal self-use hides multi-user, group, and panel-sharing entries", () => {
  assert.equal(isVisibleInPersonalMode("/user"), false);
  assert.equal(isVisibleInPersonalMode("/group"), false);
  assert.equal(isVisibleInPersonalMode("/panel-sharing"), false);
});

test("DX3FV-0158: personal self-use preserves all core forwarding and admin entries", () => {
  for (const path of [
    "/dashboard",
    "/single-forward",
    "/forward",
    "/multiport",
    "/links",
    "/hosts",
    "/ix-ports",
    "/limit",
    "/config",
    "/profile",
  ]) {
    assert.equal(isVisibleInPersonalMode(path), true, `expected ${path} visible`);
  }
});

test("DX3FV-0217: personal mode hides legacy tunnel-forward bulk/filter/import/export/user controls", () => {
  assert.equal(PERSONAL_MODE_LEGACY_FORWARD_UI_HIDDEN, true);
});
