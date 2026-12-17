Export invoices as CSV

Members can export their invoices as CSV from GET /api/invoices/export. Pass from and to, as YYYY-MM-DD, to export only the invoices dated in that range.

What changes:

- Every invoice now has a date, as YYYY-MM-DD. `POST /invoices` takes it in
  an optional `date` field. Without one, the invoice is dated today (UTC),
  so invoices made with the form on the invoices page are dated today. A
  date in any other shape is refused with 400 and "date must be
  YYYY-MM-DD", and no invoice is made.
- `GET /api/invoices` and the invoice `POST /invoices` answers as JSON both
  include each invoice's `date`.
- `GET /api/invoices/export` answers a CSV file, `text/csv`, downloaded as
  `invoices.csv`. Its first row is the header `id,customer,amount_cents,date`,
  then there is one row per invoice.
- Without `from` or `to`, the export has every invoice. `from` and `to` each
  work on their own too, and both ends of the range are included: `from`
  drops the invoices dated before it, `to` drops those dated after it.

How to see it: create three invoices for Acme with `POST /invoices`, dated
2026-02-10, 2026-03-02 and 2026-04-20. `GET /api/invoices/export` lists all
three under the header row. `GET /api/invoices/export?from=2026-03-01&to=2026-03-31`
lists only the 2026-03-02 invoice, and `?from=2026-03-02` lists the March
and April ones.

Tests: `export_test.go` covers the header row and a row per invoice.
