# Shop Feature Map

The shop is a small storefront: a product list, a page per product, a cart,
a checkout page and an order confirmation page, with a JSON API over the
same catalogue, carts and orders. There is no sign-in. The feature-complete
agent reads this map before it drives the app. It describes the app on
`main`; a change's own features come from its description and diff.

## Baseline Preconditions

- The app is healthy at `http://app:3000`, with its Postgres database, and
  was started by this run. The seed step makes the tables and six products,
  with no carts and no orders.
- There are no test users and no roles. Leave a criterion's role empty.
- The seeded products, in the catalogue's own order, with their numbers and
  prices:
  1. `Canvas Tote Bag`, $18.00
  2. `Ceramic Mug`, $12.50
  3. `Linen Apron`, $34.00
  4. `Bamboo Cutting Board`, $26.00
  5. `Beeswax Wraps`, $9.50
  6. `Enamel Water Bottle`, $29.00
- No two products share a price. Products cannot be added, changed or
  removed through the app.
- Every criterion in a run shares the one database. Carts and orders made
  by earlier criteria are still there, and order numbers keep counting up.

## Driving Conventions

- Find elements by ARIA role and accessible name. The header has a
  navigation named `Main` with the links `Shop` and `Cart (<items>)`.
- Prices show as dollars, such as `$12.50`. The API gives every amount in
  whole cents, such as `1250`.
- **The browser's cart is held in a cookie, which the `http` tool does not
  keep.** Over HTTP, make a cart with the first `POST /api/cart`, which
  answers its `cart_id`, then send that `cart_id` with every later call:
  in the JSON body of a `POST`, or as `?cart_id=` on `GET /api/cart`. A
  `POST /api/cart` without `cart_id` makes a new, empty cart every time.
- A cart made over HTTP is not the browser's cart, and the browser's cart
  cannot be read over HTTP. Check a flow in one tool from start to end.
- The API takes and answers JSON. Send `Content-Type: application/json`.
  The pages' forms post to the same routes and get a 303 redirect to a page
  instead.
- Browser actions go through the `browser` tool, API calls through the
  `http` tool. There is no command line surface.

## Proof and Skip Reporting

- UI proof: a snapshot of the page after the action, showing the line,
  total or amount the criterion is about.
- API proof: the recorded exchange, with its status and body.
- An order needs a second, read-only view: the confirmation page in the
  browser, or the `charged_cents` the checkout answered over HTTP.
- When a Given cannot be set up through the routes in this map, propose
  `unverified` and say which step failed. Never invent a route.

## Routes at a Glance

| Route | What it does |
|---|---|
| `GET /` | The product list. |
| `GET /products/{id}` | One product, with an `Add to cart` form. |
| `GET /cart` | The browser's cart. |
| `GET /checkout` | The browser's cart, ready to order. |
| `GET /orders/{id}` | An order's confirmation page. |
| `GET /api/products` | The catalogue as JSON. |
| `GET /api/cart` | A cart as JSON. |
| `POST /api/cart` | Adds to, changes or removes from a cart. |
| `POST /api/checkout` | Places an order for a cart. |
| `GET /api/health` | `{"status": "ok"}` once the database answers. |

## Product List and Product Pages

The `Products` page lists every product, in the catalogue's order, as a
link to its page and its price. A product page shows the name, the
description, the price and an `Add to cart` form with a `Quantity` field.

### Sub-features

- `products-list` lists the six products in the catalogue's order, each
  with its price.
- `products-api` answers the same products, in the same order, as JSON.
- `product-page` shows one product and adds it to the cart.
- `product-not-found` answers 404 for a product that does not exist.

### How to Get to It (User POV)

- Choose `Shop` in the header, or go to `/` directly.
- Choose a product's name to open `/products/{id}`, such as `/products/2`.
- API: `GET /api/products` answers `{"products": [{"id", "name",
  "description", "price_cents"}, ...]}`.

### Driving It with feature-complete

Preconditions:

- None beyond the baseline.

- **Open the list.** Open `/`. The heading reads `Products` and the list
  starts `Canvas Tote Bag` `$18.00`, then `Ceramic Mug` `$12.50`.
- **Open a product.** Choose `Ceramic Mug`. The heading reads `Ceramic Mug`
  and the price is `$12.50`.
- **Add it.** Fill `Quantity` with `2` and choose `Add to cart`. The browser
  goes to `/cart`, which lists `Ceramic Mug` with quantity 2 and a subtotal
  of `$25.00`.
- **Read the catalogue.** Call `GET /api/products`. The body lists six
  products, the first `Canvas Tote Bag` with `price_cents` 1800.

### Gotchas

- The list has no filter, search or paging today.
- `/products/7` and `/products/abc` both answer 404.

## Cart

The `Your cart` page has a table of the browser's cart lines, with each
product's price, a quantity field with an `Update` button, the line's
subtotal and a `Remove` button, then `Total:` and a `Go to checkout` link.
An empty cart says `Your cart is empty.`

### Sub-features

- `cart-add` adds a quantity of a product; adding a product already in the
  cart adds to its quantity.
- `cart-update` sets a line's quantity; setting it to 0 over the API
  removes the line.
- `cart-remove` removes a line.
- `cart-total` shows each line's subtotal and the cart's total.
- `cart-count` shows the number of items in the header's `Cart (<items>)`
  link.
- `cart-limits` refuses a quantity outside 1 to 99, and an unknown product.

### How to Get to It (User POV)

- Choose the `Cart` link in the header, or go to `/cart` directly.
- A product page's `Add to cart` button posts to `POST /api/cart`.
- API: `POST /api/cart` with `{"product_id": 2, "quantity": 1}` adds to a
  new cart and answers it with its `cart_id`.
- API: `POST /api/cart` with `{"cart_id": "...", "action": "set",
  "product_id": 2, "quantity": 3}` changes it. `action` is `add` (the
  default), `set` or `remove`.
- API: `GET /api/cart?cart_id=...` answers a cart.

### Driving It with feature-complete

Preconditions:

- In the browser, check the header's `Cart (<items>)` link first. If it
  is not `Cart (0)`, remove the lines on `/cart` before you start.

- **Fill the cart in the browser.** Add one `Ceramic Mug` and two `Canvas
  Tote Bag` from their product pages. `/cart` shows subtotals `$12.50` and
  `$36.00` and `Total: $48.50`, and the header reads `Cart (3)`.
- **Change a quantity.** Fill `Quantity of Ceramic Mug` with `3` and choose
  the `Update` button in the same row. The subtotal reads `$37.50`.
- **Remove a line.** Choose `Remove Ceramic Mug`. The line is gone and the
  total drops.
- **Fill a cart over HTTP.** Call `POST /api/cart` with `{"product_id": 2,
  "quantity": 1}` and keep the `cart_id` it answers. Call it again with that
  `cart_id`, `"product_id": 1` and `"quantity": 2`. The answer has two
  `items`, `item_count` 3 and `total_cents` 4850.

### Gotchas

- The cart answer is `{"cart_id", "items": [{"product_id", "name",
  "unit_price_cents", "quantity", "line_total_cents"}], "item_count",
  "total_cents"}`.
- Every line's quantity button is named `Update`; pick the one in the
  line's row. Each `Remove` button is named after its product, such as
  `Remove Ceramic Mug`.
- An `add` quantity outside 1 to 99 answers 400 with `quantity must be a
  whole number from 1 to 99` (`set` allows 0 to 99); adding to a line caps
  it at 99. An unknown
  `product_id` answers 404 `no such product`, and an unknown `cart_id` 404
  `no such cart`.
- A form post answers an error as plain text, a JSON post as
  `{"error": "..."}`.
- Lines are listed in the order they were first added.
- Changing a cart is not replay-safe for `add`: each call adds again. `set`
  and `remove` are.

## Checkout and Orders

The `Checkout` page lists the cart's lines with quantity and subtotal, then
`Order total:` and a `Place order` button. Placing the order empties the
cart and opens the confirmation page, which says `Thank you for your order`,
gives the order number and shows `Charged:` with the amount charged.

### Sub-features

- `checkout-page` shows the cart's lines and the order total.
- `checkout-place` places an order for the whole cart and empties the cart.
- `checkout-empty` refuses an empty cart.
- `order-confirmation` shows an order's lines and the amount charged.

### How to Get to It (User POV)

- On `/cart`, choose `Go to checkout`, or go to `/checkout` directly.
- The `Place order` button posts to `POST /api/checkout`, then opens
  `/orders/{id}`.
- API: `POST /api/checkout` with `{"cart_id": "..."}` answers 201 with
  `{"order_id", "items", "charged_cents"}`.

### Driving It with feature-complete

Preconditions:

- A cart with at least one line: in the browser for the pages, or a
  `cart_id` from `POST /api/cart` for the API.

- **Check out in the browser.** With one `Ceramic Mug` and two `Canvas Tote
  Bag` in the cart, open `/checkout`. `Order total:` reads `$48.50`. Choose
  `Place order`. The confirmation page reads `Thank you for your order` and
  `Charged: $48.50`, and the header reads `Cart (0)`.
- **Check out over HTTP.** Fill a cart over HTTP, then call `POST
  /api/checkout` with its `cart_id`. The answer is 201 with `charged_cents`
  4850 and the cart's lines as `items`. `GET /api/cart?cart_id=...` then
  has no items.
- **Empty cart.** Call `POST /api/checkout` with the `cart_id` of an empty
  cart. The answer is 400 with `the cart is empty`.

### Gotchas

- Placing an order is not replay-safe: the cart is empty afterwards, so a
  second try answers 400. Fill the cart again first.
- On the confirmation page the amount follows `Charged:`, and the order
  number follows `Order number`.
- There is no list of orders and no API to read an order; open
  `/orders/{id}` with the number the checkout gave.
- An unknown `cart_id` answers 404 `no such cart`.
