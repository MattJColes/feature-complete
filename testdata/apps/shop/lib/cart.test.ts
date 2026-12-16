import assert from "node:assert/strict";
import { test } from "node:test";
import { cartTotal, itemCount, nextQuantity, parseCartAction, type CartLine } from "./cart.ts";

const lines: CartLine[] = [
  { productId: 1, name: "Canvas Tote Bag", unitPriceCents: 1800, quantity: 2 },
  { productId: 2, name: "Ceramic Mug", unitPriceCents: 1250, quantity: 1 },
];

test("cartTotal adds up each line's price times its quantity", () => {
  assert.equal(cartTotal(lines), 4850);
  assert.equal(cartTotal([]), 0);
});

test("itemCount counts every unit in the cart", () => {
  assert.equal(itemCount(lines), 3);
});

test("parseCartAction adds one by default", () => {
  assert.deepEqual(parseCartAction({ product_id: 3 }), { kind: "add", productId: 3, quantity: 1 });
  assert.deepEqual(parseCartAction({ product_id: "3", quantity: "2" }), { kind: "add", productId: 3, quantity: 2 });
});

test("parseCartAction refuses a bad product, action or quantity", () => {
  assert.ok("error" in parseCartAction({}));
  assert.ok("error" in parseCartAction({ product_id: 1, action: "drop" }));
  assert.ok("error" in parseCartAction({ product_id: 1, quantity: 0 }));
  assert.ok("error" in parseCartAction({ product_id: 1, quantity: 1.5 }));
  assert.ok("error" in parseCartAction({ product_id: 1, quantity: 100 }));
});

test("nextQuantity adds, sets and removes", () => {
  assert.equal(nextQuantity(2, { kind: "add", productId: 1, quantity: 3 }), 5);
  assert.equal(nextQuantity(98, { kind: "add", productId: 1, quantity: 3 }), 99);
  assert.equal(nextQuantity(2, { kind: "set", productId: 1, quantity: 7 }), 7);
  assert.equal(nextQuantity(2, { kind: "set", productId: 1, quantity: 0 }), 0);
  assert.equal(nextQuantity(2, { kind: "remove", productId: 1, quantity: 0 }), 0);
});
