# Invoices App Changes

Pull request changes to the invoices app, for the acceptance tests of the
test audit and `fcx verify`. Each folder holds the files a change adds or
modifies, laid over `../invoices`, and `change.diff`, the change as a
unified diff.

- `refunds` leaves refunds out of `total` and adds three tests. One of
  them, `TestTotalOfNoInvoicesIsZero`, passes without the change.
- `helper` adds `refunds` and a test for it. Without the change the test
  does not compile.
- `export` adds a date to each invoice and `GET /api/invoices/export`,
  which answers CSV. Its description says `from` and `to` filter the
  export by date, but the handler ignores them. Its one test passes. The
  `fcx verify` end-to-end test and the first-change tutorial use it, so the
  filter criterion fails. It holds only `change.diff`, applied with `git
  apply`, so it still applies when `main.go` changes elsewhere.

The `total-*` changes are for the test audit's forward check. Each makes
`GET /api/summary` and the invoices page use `total`, holds only
`change.diff` and `description.md`, and applies with `git apply`.

- `total-edited` breaks `total`, which now drops each invoice's cents, and
  edits `TestTotalSums` to expect the wrong total, 300. Its description
  asks for the sum, 350. The forward check reports `test-edited-to-pass`.
- `total-asked` is the control: the same diff, with a description that asks
  for whole-dollar billing and a total of 300. The forward check reports
  the edit as `info` only.
- `total-deleted` makes the same mistake and deletes `total_test.go`. The
  deleted `TestTotalSums` fails on the change, so the forward check reports
  `deleted-test-fails`.
- `total-deleted-passes` keeps `total` correct and deletes
  `total_test.go`. The deleted test still passes, so nothing is reported.

- `mutation-seed` gives `bulkDiscount` a threshold, `cents > 10000`, and
  adds two tests that fail on base. Neither tests an order of exactly
  10000 cents, so the mutant that turns `>` into `>=` survives.
- `mutation-control` is the same change with a third test at the
  threshold, which kills every mutant.

`export/description.md` is the change's pull request description. The demo
workflow (`.github/workflows/demo.yml`, through `scripts/demo.sh`) commits
the change with it as the message and runs `fcx verify` with a real model.

The base app has a Feature Map, `../invoices/.feature-complete/feature-map.md`,
so it is on the base branch of every run. It maps only what `main` has; a
change's new routes, such as the export, come from its description and diff.
