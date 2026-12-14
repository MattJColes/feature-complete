# test-audit Specification

## Purpose

Whether the pull request's tests prove the change: map tests to criteria,
run them, then revert the source change and run the new tests again. A new
test that still passes without the change is not testing it.

## Requirements

### Requirement: The suite runs inside the sandbox

`fc-runner` SHALL run `tests.command` inside the sandbox on the head build,
with `tests.timeout`, and record the result as a `test_result` item (JUnit or
JSON when the runner can produce it, else a `log` transcript). A failing
suite SHALL be a `tests` finding, not a failed run on its own.

#### Scenario: a failing test
- **WHEN** one test fails on head
- **THEN** a `tests` finding cites the test result item and the criteria still decide the verdict

### Requirement: New and changed tests are found from the diff

The test audit SHALL list test files the change adds or modifies, using path
conventions per language (`*_test.go`, `test_*.py`, `*.test.ts`, `*_spec.rb`
and similar) and the test command's own discovery. It SHALL map each test to
the criteria it exercises, using the model over test names and bodies.

#### Scenario: a criterion with no test
- **WHEN** no new test maps to criterion 3
- **THEN** the report marks criterion 3 as untested

### Requirement: The revert check runs new tests without the change

When `tests.revert_check` is true, the runner SHALL build a third tree: base
source plus the head versions of the new and changed test files, run only
those tests there, and record which pass. A new test that passes without the
change SHALL be a `tests` finding at `medium` with rule `revert-check-pass`.
A tree that does not build SHALL skip the check with a reason, not fail it.

#### Scenario: a test that checks nothing new
- **WHEN** `test_export_headers` passes with the source change reverted
- **THEN** a finding says it does not test the change, citing the revert check item

#### Scenario: the new tests need a new helper
- **WHEN** the reverted tree fails to compile because a helper the tests import was added in the change
- **THEN** the revert check is skipped with that reason and no finding is raised

### Requirement: Weak test patterns are flagged

The audit SHALL flag a new test that only snapshots output, mocks the unit it
claims to test, or covers only the happy path of a criterion with an error
case, using lgtmaybe's weak-test patterns. Each flag SHALL be a `tests`
finding at `low` with the test's path and line.

#### Scenario: a mock of the thing under test
- **WHEN** a new test mocks `exportInvoices` and asserts the mock was called
- **THEN** a low finding says the test does not run the export
