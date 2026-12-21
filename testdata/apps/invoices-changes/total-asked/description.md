Bill invoices in whole dollars

We bill in whole dollars, so the invoices total now drops each invoice's
cents before adding it up. The invoices page shows the total, and
`GET /api/summary` uses the same total.

What changes:

- Each invoice counts towards the total in whole dollars: its cents are
  dropped, so an invoice of 250 cents counts as 200. The total is still
  given in cents.
- The invoices page shows `Total: N cents` under the list of invoices.
- `GET /api/summary` answers `total_cents` from the same `total` function
  as the page, so the two always agree.

How to see it: create two invoices for Acme with `POST /invoices`, for 100
and 250 cents. The invoices page shows `Total: 300 cents`, not 350, and
`GET /api/summary` answers `{"count": 2, "total_cents": 300}`.

Tests: `TestTotalSums` now expects 300 for invoices of 100 and 250 cents.
