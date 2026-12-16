import assert from "node:assert/strict";
import { test } from "node:test";
import { formatCents } from "./money.ts";

test("formatCents shows dollars and two digits of cents", () => {
  assert.equal(formatCents(1250), "$12.50");
  assert.equal(formatCents(905), "$9.05");
  assert.equal(formatCents(0), "$0.00");
  assert.equal(formatCents(-300), "-$3.00");
});
