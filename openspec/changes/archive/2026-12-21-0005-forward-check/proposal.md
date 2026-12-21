## Why

The revert check runs the head versions of new and changed tests against
base source. A new test that still passes there is not testing the change.
That works for new tests, but it misreads changed and deleted ones:

- A weakened existing test, such as a loosened assertion or an edited
  expectation, also passes on base. The audit reports `revert-check-pass`
  ("does not test the change"), when the real problem is that the pull
  request edited a test until it passed.
- A deleted test is never run, even when it would catch a regression.

Issue #186 asked for the mirror image of the revert check. It was queued
behind the Phase 3 gate. The owner chose to build it while the gate is
still open.

## What Changes

- **A forward check** in `test-audit`. It builds a fourth tree, the head
  source with the base versions of changed and deleted test files laid over
  it, boots it build-only and runs only those tests. Go is narrowed with
  `-run`; other runners get the test files, as in the revert check.
- **Three new finding rules**, all from executed results, so confirmed:
  `test-edited-to-pass` (`medium`), `test-edited-as-described` (`info`)
  and `deleted-test-fails` (`medium`, on the base side of the diff).
- **One model call** decides only whether a criterion asks for the
  behaviour an edited test's head version expects. Its reply is checked
  against `schemas/model/test-edit-reply.schema.json`. A reply that never
  fits leaves the edit at `medium` and says the criteria were not checked.
- The revert check's `revert-check-pass` finding for a test the forward
  check explains is dropped, so the reviewer gets one diagnosis.
- **Contract 4.2** adds the optional `tests.forward_check`. It is left out
  when the change edits or deletes no tests.

Neither new rule fails the run on its own. The criteria still decide the
verdict.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `test-audit` adds the forward check.
- `run-contract` records contract 4.2.

## Impact

One more build-only sandbox and one more model call, both only for a change
that edits or deletes tests. Renamed test files are not checked: they have
no base version at their path. lgtmaybe's extended weak-test pattern names
(lgtmaybe issue 1035) are not part of this change and still wait on
lgtmaybe.
