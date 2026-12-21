Show the invoices total

The invoices page now shows the total of every invoice under the list, and
`GET /api/summary` uses the same total.

What changes:

- The invoices page shows `Total: N cents` under the list of invoices. N is
  the sum of every invoice's amount, in cents.
- `GET /api/summary` answers `total_cents` from the same `total` function
  as the page, so the two always agree.

How to see it: create two invoices for Acme with `POST /invoices`, for 100
and 250 cents. The invoices page shows `Total: 350 cents`, and
`GET /api/summary` answers `{"count": 2, "total_cents": 350}`.

Tests: `total_test.go` covers `total`.
