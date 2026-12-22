import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";

test("H5Layout reserves extra bottom clearance when floating forward subnav is expanded", () => {
  const src = fs.readFileSync(path.resolve(import.meta.dirname, "h5.tsx"), "utf8");
  assert.match(src, /data-testid="h5-bottom-spacer"/);
  assert.match(src, /forwardNavigationExpanded[\s\S]*h-\[calc\(9\.5rem\+var\(--safe-area-bottom\)\)\]/);
  assert.match(src, /h-\[calc\(4\.5rem\+var\(--safe-area-bottom\)\)\]/);
});
