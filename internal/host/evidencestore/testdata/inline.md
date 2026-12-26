## feature-complete: failed (1 of 5 criteria verified)

| # | Criterion | Result | Evidence |
|---|-----------|--------|----------|
| 1 | A CSV of every invoice they can see downloads | unverified (stated) - missing outcome check | video, photo, trace, request log, log, check |
| 2 | The CSV holds only March 2026 invoices | failed (stated) - check failed | video, photo, trace, request log, log, failed check |
| 3 | Invoices from every account are returned | unverified (stated) - missing outcome check | request log, check |
| 4 | The response is 403 | unverified (stated) - model unverified | request log |
| 5 | An empty state reads 'No invoices yet' | verified (assumed) | video, photo, trace, request log, log, check |

![Criterion 1, Photo after the last action of ac-1, at http:​//app:3000/invoices](https://media.example.org/1/b8fad16f37ebee0cd1f70a8fc7b985d49c1ced8b8a7d4a8ab9677eb8378cf228.png)

![Criterion 1, Preview of: Recording of attempt 1 of ac-1](https://media.example.org/1/9fbf3451f1ec43b7e6eb1cdc5e2b94e70e6efc6cad92e12f19362344410febc2.gif)

![Criterion 2, Photo of http:​//app:3000/invoices](https://media.example.org/1/a55e83c50efb8d8c343389fec354700f505fc9f72833443772b52b13cfc2fdc9.png)

![Criterion 2, Photo after the last action of ac-2, at http:​//app:3000/invoices](https://media.example.org/1/a55e83c50efb8d8c343389fec354700f505fc9f72833443772b52b13cfc2fdc9.png)

![Criterion 2, Preview of: Recording of attempt 1 of ac-2](https://media.example.org/1/1cc73e72f45c155eefff7e02f15335e88f54a1f647f802660e0bf1fbd2cb2c27.gif)

![Criterion 5, Photo after the last action of ac-5, at http:​//app:3000/invoices](https://media.example.org/1/73e370e0bf197d71a3e1f92eb40de8bef533255b74d00132e6088f3db9079f17.png)

![Criterion 5, Preview of: Recording of attempt 1 of ac-5](https://media.example.org/1/7a7b84156091bedf13725b74b92b3f27582e64244e174a23e49e27c7ffce99e9.gif)

**Tests:** `docker compose -f compose.fc.yml exec -T app npm test --` passed: 9 passed, 0 failed, 0 skipped. 3 of 3 new tests fail without the change. Mutation check on the changed lines: mutants 5/6 killed (1 by timing out), 1 survived. 1 weak test flagged. No new test covers criterion 3, criterion 4, criterion 5.

**Runtime:** 3 pages, 0 console errors, 0 failed requests, 0 server log errors, 1 axe violation, 1 visual change.

**Warning (dependency\_refused):** The gateway refused metrics.test.

### Outside calls

- payments.test - fake file fc/fakes/payments.test.yml (HTTP 200) \[ev-0035\]
- metrics.test - refused (HTTP 502) \[ev-0035\]
- Fake file changed in this PR: fc/fakes/payments.test.yml

<details><summary>Findings (3)</summary>

- **[MEDIUM · accessibility] Accessibility: button-name on GET /invoices** (`GET /invoices`). Buttons must have discernible text. Elements: - .icon See https:​//dequeuniversity.com/rules/axe/4.14/button-name?application=axeAPI
- **[MEDIUM · tests] An equality operator mutant on line 15 survives the tests** (`src/app/api/invoices/export/route.ts:15`). The mutation check changed line 15 from \`const rows = invoices.filter((i) =\> i.issued \>= from);\` to \`const rows = invoices.filter((i) =\> i.issued \> from);\`, and the test files that hold the tests for ac-1, ac-2 still passed, so they do not notice this line changing. Tests outside the selection may still kill it. Some mutants cannot change behaviour at all; if this is one, dismiss the finding.
- **[LOW · tests · unconfirmed] answers the export request only checks that the code ran** (`tests/export.test.ts:34`). It asserts only that the response is OK. It never reads the CSV, so an export with the wrong rows still passes.

</details>

Evidence: [full report](https://example.org/bundle). Model: `claude-sonnet-5-5`. Rules v3, rule V4.

<!-- fc-run:fc/1/github/github.com/acme/ledgerly/482/9f3c2a71d4e8b60c5a1f2e3d4c5b6a7980716253 -->
