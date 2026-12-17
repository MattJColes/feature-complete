# Shop App Changes

Pull request changes to the shop demo app, `../shop`, for `fcx verify`
runs against a real model. Each folder holds `change.diff`, the change as
a unified diff applied with `git apply` on top of the base app, and
`description.md`, the pull request description: its first line is the
title, the rest is the body. A run commits the base on `main`, branches,
applies the diff and commits it with the description as the message, as
`verifyExport` in `tests/verify_docker_test.go` does for the invoices app.

The shop is a Next.js storefront (App Router, TypeScript, standalone
output) with a Postgres database as a second compose service. It has a
product list, a product page, a cart, a checkout page and an order
confirmation page, and a JSON API: `GET /api/products`, `GET` and `POST
/api/cart`, `POST /api/checkout` (it answers with `charged_cents`) and
`GET /api/health`. There is no login. The API names a cart with `cart_id`
in the body, as well as the browser's cookie, because the HTTP tool keeps
no cookies. The setup step `node db/seed.mjs` creates the tables and seeds
six products; running it again resets every cart and order. The tests are
`node:test` files run by Node's own TypeScript support, so the tests image
needs no packages, and the JUnit reporter names each test's file for the
test audit. Its Feature Map, `../shop/.feature-complete/feature-map.md`,
maps only the base app: the seeded products, the cart's `cart_id` and the
routes. A change's new features come from its description and diff.

Postgres over an in-memory store: the official `postgres` Alpine image
boots under the sandbox's hardening (read-only root, every capability
dropped, `no-new-privileges`) when it runs as its own `postgres` user with
its data and socket folders on tmpfs, and the `pg` package has no native
code. A store held in the Next.js process would need an internal reset
route, and Next.js can load a module more than once, so state there is
easier to get wrong.

## Changes

- `discount-codes` adds a discount code field to the cart page, `POST
  /api/cart/discount`, and the subtotal, discount and total on the cart
  and checkout pages. Its description says `SAVE10` takes 10% off, both
  pages show the discounted total, and the order is charged the discounted
  total. **Seeded bug:** the cart and checkout pages show the discounted
  total, but placing the order charges the full price: `placeOrder` still
  adds up the cart's lines itself, so `POST /api/checkout` answers with the
  full `charged_cents` and the confirmation page shows the full price. Its
  tests, `lib/discount.test.ts`, cover only the code lookup and the cart's
  total calculation, and pass. A good run gives `failed`, on the criteria
  for the amount charged and the confirmation page.
- `sort-products` adds a "Sort by" dropdown to the product list that sets
  `?sort=price_asc`, `price_desc` or `name`, and the same `sort` parameter
  on `GET /api/products`, where any other value answers 400. It works as
  described and `lib/sort.test.ts` covers it. A good run gives `verified`.

The revert check runs each change's new test file against base source.
There the file's import of the new module fails, so Node reports one
failing case named after the file, not the new tests, and the audit
records the check as skipped: the new tests did not run without the
change.

## Measured

On a Linux CI-like host with Docker 29, through `fcx doctor` with a fresh
builder: the build took 30 to 50 s (npm ci about 13 s, `next build` about
12 s, the rest pulling base images), start about 5 s including the
database's health check, the app's health check answered within 1 s of
start, and the seed step under 1 s. The run image is about 265 MB, of
which the `node:24` Alpine base is 244 MB. `boot_timeout: 120s` and the
database health check's 60 retries are defaults to tune, well above these.
