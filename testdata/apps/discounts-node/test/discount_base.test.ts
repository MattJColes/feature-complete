import { test } from "node:test";
import assert from "node:assert/strict";
import { bulkDiscount } from "../src/discount.ts";

test("no discount on an empty order", () => {
  assert.equal(bulkDiscount(0), 0);
});
