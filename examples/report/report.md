## feature-complete: failed (3 of 5 criteria verified)

| # | Criterion | Result | Evidence |
|---|-----------|--------|----------|
| 1 | A CSV of every invoice they can see downloads | verified | video, photo, trace, request log |
| 2 | The CSV holds only March 2026 invoices | failed - check failed | video, photo, trace, failed check |
| 3 | Invoices from every account are returned | verified | request log |
| 4 | The response is 403 | verified | request log |
| 5 | An empty state reads 'No invoices yet' | unverified (assumed) - no evidence | photo |

**Tests:** 2 of 3 new tests fail without the change (good). `test_export_headers` passes without it and does not test the change.

**Security (baseline):** 1 high - `GET /api/invoices/export`: export returns another account's invoices

**Runtime:** 0 console errors, no 5xx, 1 axe violation (button missing a name), 1 visual change on `/invoices`.

<details><summary>Findings (4)</summary>

- **[HIGH · security] Export returns another account's invoices** (`src/app/api/invoices/export/route.ts:14`). The export endpoint trusts the account_id query parameter. A member of Acme exported Globex's invoices by changing it, and a replay gave the same result.
- **[MEDIUM · runtime] Export ignores the active date filter** (`src/app/invoices/ExportButton.tsx:22`). The button calls the export endpoint without the from and to parameters, so the CSV always holds every invoice.
- **[MEDIUM · tests] test_export_headers does not test this change** (`tests/export.test.ts:31`). It still passes with the source change reverted, so it would not catch a regression in the export.
- **[LOW · accessibility] 'More' button has no accessible name** (`GET /invoices`). The ⋯ button above the invoices table has only a title attribute. Screen readers announce it as 'button'.

</details>

Evidence: open `report.html` from the run's artifact. Model: `claude-sonnet-5-5`. Rules v1, rule V4.

<!-- fc-run:fc/1/github/github.com/acme/ledgerly/482/9f3c2a71d4e8b60c5a1f2e3d4c5b6a7980716253 -->
