import { expect, test } from "vitest";
import { discount, fee } from "./total";

test("discount", () => {
  expect(discount(200)).toBe(190);
  expect(discount(50)).toBe(50);
});

test("fee", () => {
  expect(fee(1)).toBe(1);
  expect(fee(10)).toBe(0);
});
