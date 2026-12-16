Add discount codes to the cart

Shoppers can now enter a discount code on the cart page. The first code is
`SAVE10`, which takes 10% off the order total.

What changes:

- The cart page has a "Discount code" field and an "Apply" button. Applying
  `SAVE10` shows the subtotal, the discount and the discounted total. Codes
  are not case sensitive. An unknown code shows "That discount code is not
  valid." and leaves the total as it was. Applying an empty code takes the
  discount off again.
- The checkout page shows the same subtotal, discount and discounted order
  total.
- Placing the order charges the discounted total, and the order confirmation
  page shows that amount as "Charged".
- API: `POST /api/cart/discount` with `{"cart_id": "...", "code": "SAVE10"}`
  puts a code on a cart and answers with the cart, which now carries
  `subtotal_cents`, `discount_code`, `discount_cents` and `total_cents` (the
  discounted total). An unknown code answers 400. `POST /api/checkout` for
  that cart then answers with `charged_cents` equal to the discounted total.

How to see it: add one Ceramic Mug ($12.50) and two Canvas Tote Bags
($36.00) to the cart and apply `SAVE10`. The cart shows a subtotal of
$48.50, a discount of -$4.85 and a total of $43.65. Go to checkout, which
shows an order total of $43.65, and place the order. The confirmation page
shows "Charged: $43.65".

Tests: `lib/discount.test.ts` covers the code lookup, the rounding and the
discounted total.
