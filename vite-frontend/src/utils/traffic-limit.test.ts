import assert from "node:assert/strict";
import test from "node:test";

import {
  BYTES_PER_GB,
  formatTrafficLimitGb,
  parseTrafficLimitGbInput,
  trafficLimitBytesToGbInput,
} from "./traffic-limit.ts";

test("DX3FV-0160: converts bytes to clean GB input and display label", () => {
  assert.equal(trafficLimitBytesToGbInput(0), "");
  assert.equal(formatTrafficLimitGb(0), "不限");
  assert.equal(trafficLimitBytesToGbInput(10 * BYTES_PER_GB), "10");
  assert.equal(formatTrafficLimitGb(10 * BYTES_PER_GB), "10 GB");
  assert.equal(trafficLimitBytesToGbInput(0.5 * BYTES_PER_GB), "0.5");
  assert.equal(formatTrafficLimitGb(0.5 * BYTES_PER_GB), "0.5 GB");
});

test("DX3FV-0160: validates decimal GB input and rejects negative or invalid values", () => {
  assert.deepEqual(parseTrafficLimitGbInput(""), { value: 0 });
  assert.deepEqual(parseTrafficLimitGbInput("0"), { value: 0 });
  assert.deepEqual(parseTrafficLimitGbInput("12.5"), { value: 12.5 });
  assert.deepEqual(parseTrafficLimitGbInput("0.0005"), { value: 0.0005 });
  assert.ok(parseTrafficLimitGbInput("-1").error);
  assert.ok(parseTrafficLimitGbInput("abc").error);
});
