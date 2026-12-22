import assert from "node:assert/strict";
import test from "node:test";

import { extractPrimaryEntryHost } from "./entry-address.ts";

test("DX3FV-0218: extractPrimaryEntryHost returns pure IP/host without port, label, or whitespace", () => {
  assert.equal(extractPrimaryEntryHost("198.51.100.10"), "198.51.100.10");
  assert.equal(
    extractPrimaryEntryHost(" 198.51.100.10:22001 "),
    "198.51.100.10",
  );
  assert.equal(
    extractPrimaryEntryHost("198.51.100.10, 10.0.0.1"),
    "198.51.100.10",
  );
  assert.equal(extractPrimaryEntryHost("entry.example.com:443"), "entry.example.com");
  assert.equal(extractPrimaryEntryHost(""), null);
  assert.equal(extractPrimaryEntryHost(null), null);
});
