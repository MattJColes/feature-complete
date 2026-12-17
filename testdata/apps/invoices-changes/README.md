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

`export/description.md` is the change's pull request description. The demo
workflow (`.github/workflows/demo.yml`, through `scripts/demo.sh`) commits
the change with it as the message and runs `fcx verify` with a real model.

The base app has a Feature Map, `../invoices/.feature-complete/feature-map.md`,
so it is on the base branch of every run. It maps only what `main` has; a
change's new routes, such as the export, come from its description and diff.
