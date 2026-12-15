# Invoices App Changes

Pull request changes to the invoices app, for the test audit's acceptance
test. Each folder holds the files a change adds or modifies, laid over
`../invoices`, and `change.diff`, the change as a unified diff.

- `refunds` leaves refunds out of `total` and adds three tests. One of
  them, `TestTotalOfNoInvoicesIsZero`, passes without the change.
- `helper` adds `refunds` and a test for it. Without the change the test
  does not compile.
