import { test } from "node:test";
import assert from "node:assert/strict";
import { bulkDiscount } from "../src/discount.ts";

test("bulk discount on a large order", () => {
  assert.equal(bulkDiscount(20005), 2000);
});

test("no bulk discount on a small order", () => {
  assert.equal(bulkDiscount(500), 0);
});

test("no bulk discount at the threshold", () => {
  assert.equal(bulkDiscount(10000), 0);
});
