# Tasks: Forward Check

One pull request. Numbering carries on from phase 3's tasks.

## 58. The Forward Check

- **Side:** fc-runner (`internal/runner/stages/testaudit`), shared
  (`internal/contract`, `internal/core/render`, `schemas/`)
- **Spec:** test-audit, "The forward check runs edited and deleted tests'
  base versions on the change"; run-contract, "Contract 4.2 carries the
  forward check"
- **Acceptance test:** the seeded `total-edited` change gets
  `test-edited-to-pass` citing the forward check's test report; the
  `total-asked` control gets no `medium` finding; the `total-deleted`
  change gets `deleted-test-fails`, and a deleted test that passes gets
  none.
- **Docs:** glossary, how a run works, evidence and verdicts, read a
  report, report format, evidence index.

- [x] 58.1 Fake-sandbox table tests for targets, the tree, the judge and
      the findings.
- [x] 58.2 Seeded invoice changes and the Docker acceptance tests.
- [x] 58.3 Contract 4.2, schema, renderers and docs.
- [x] 58.4 Versioned bench cases in feature-complete-bench, in a new suite.
