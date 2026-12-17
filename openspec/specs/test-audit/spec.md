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

<!-- anchor: test-audit.suite -->

`tests.command` is a `docker compose run` or `exec` on the compose files
`app.start` names, checked before the sandbox boots. The whole output is
kept as a `log` transcript beside the report.

The finding points at the first failing test the head checkout holds: a Go
test by its package and function, a JUnit case by its `file` attribute, a
pytest case by its module. The tests run in the app's own image, whose
working folder is not known. A `file` given as an absolute path or `file://`
URL there points at its longest tail that is a file in the checkout. A base
name alone counts only when that file names the test. When none is found it
points at the line of `tests.command` in `.feature-complete.yml`, so it
always has a location.

#### Scenario: a failing test
- **WHEN** one test fails on head
- **THEN** a `tests` finding cites the test result item, points at the failing test and the criteria still decide the verdict

#### Scenario: a failing test reported by its path in the container
- **WHEN** a JUnit report names the failing test's file as `/workspace/tests/export.test.ts` and the checkout holds `tests/export.test.ts`
- **THEN** the `tests` finding points at `tests/export.test.ts`, at the line that names the test

#### Scenario: a failing suite with no test to point at
- **WHEN** the test command exits non-zero with no report the audit can read
- **THEN** the `tests` finding points at the `tests.command` line of `.feature-complete.yml`

### Requirement: New and changed tests are found from the diff

The test audit SHALL list test files the change adds or modifies, using path
conventions per language (`*_test.go`, `test_*.py`, `*.test.ts`, `*_spec.rb`
and similar) and the test command's own discovery. It SHALL map each test to
the criteria it exercises, using the model over test names and bodies.

<!-- anchor: test-audit.new-tests -->

A Go test is new when the change adds a line inside its function. In other
languages a test is matched by the file the test report places it in.
Untested criteria are listed in the result's `tests.untested_criteria`.

#### Scenario: a criterion with no test
- **WHEN** no new test maps to criterion 3
- **THEN** the report marks criterion 3 as untested

#### Scenario: the mapping reply never fits its schema
- **WHEN** the model's mapping reply still does not fit its schema after the retry
- **THEN** the suite and revert check results stand, `tests.untested_criteria` is left out, and an unconfirmed `info` finding with rule `mapping-failed` says the tests were not mapped

### Requirement: The revert check runs new tests without the change

When `tests.revert_check` is true, the runner SHALL build a third tree: base
source plus the head versions of the new and changed test files, run only
those tests there, and record which pass. A new test that passes without the
change SHALL be a `tests` finding at `medium` with rule `revert-check-pass`.
A tree that does not build SHALL skip the check with a reason, not fail it.

<!-- anchor: test-audit.revert-check -->

The third tree boots build-only. Go tests are narrowed with a `-run`
pattern and other runners get the test files. New tests that do not run
there skip the check too. A finding points at the test's line: where a Go
test function starts, or where another file names the test, else the
file's first line, so it always has the location the finding schema needs.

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

<!-- anchor: test-audit.weak-tests -->

The patterns are `assertion_free`, `mocks_unit`, `flaky`,
`happy_path_only`, `smoke_only`, `bypass` and `snapshot_only`. The model
reads the source and nothing runs, so the finding is unconfirmed.

#### Scenario: a mock of the thing under test
- **WHEN** a new test mocks `exportInvoices` and asserts the mock was called
- **THEN** a low finding says the test does not run the export
