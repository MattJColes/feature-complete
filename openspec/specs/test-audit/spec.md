# test-audit Specification

## Purpose

Whether the pull request's tests prove the change: map tests to criteria,
run them, then revert the source change and run the new tests again. A new
test that still passes without the change is not testing it. The forward
check runs the other way: the base versions of edited and deleted tests
against the change, so a test edited until it passed is caught.

## Requirements

### Requirement: The suite runs inside the sandbox

`fc-runner` SHALL run `tests.command` in the head build's sandbox with
`tests.timeout`. It SHALL record a `test_result` item (JUnit or JSON when
available, else a `log` transcript) and keep the full output as a `log`
beside the report. A failed suite SHALL produce a `tests` finding without
failing the run on its own.

<!-- anchor: test-audit.suite -->

#### Scenario: checking the command before boot
- **WHEN** the runner validates `tests.command` before booting the sandbox
- **THEN** it requires `docker compose run` or `exec` using the compose files named by `app.start`

#### Scenario: locating failures in the head checkout
- **WHEN** the suite fails in the app's image with an unknown working folder
- **THEN** the finding points to the first failing test found by Go package and function, JUnit `file` or pytest module
- **AND** an absolute path or `file://` URL resolves to the longest suffix that is a file in the checkout, accepting a basename alone only if the file names the test
- **AND** if none is found, the finding cites the `tests.command` line in `.feature-complete.yml`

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

The audit SHALL list added or modified test files using language conventions
(`*_test.go`, `test_*.py`, `*.test.ts`, `*_spec.rb` and similar) and the
test command's discovery. It SHALL use the model to map test names and
bodies to criteria and list gaps in `tests.untested_criteria`.

<!-- anchor: test-audit.new-tests -->

#### Scenario: matching changed tests
- **WHEN** the audit matches tests to the diff
- **THEN** a Go test is new when a line is added inside its function
- **AND** other languages match by the file named in the test report

#### Scenario: a criterion with no test
- **WHEN** no new test maps to criterion 3
- **THEN** the report marks criterion 3 as untested

#### Scenario: the mapping reply never fits its schema
- **WHEN** the model's mapping reply still does not fit its schema after the retry
- **THEN** the suite and revert check results stand, `tests.untested_criteria` is left out, and an unconfirmed `info` finding with rule `mapping-failed` says the tests were not mapped

### Requirement: The revert check runs new tests without the change

With `tests.revert_check` enabled, the runner SHALL boot a build-only third tree
of base source plus head versions of new and changed test files, run only
those tests and record which pass. A passing new test SHALL produce a
`medium` `tests` finding with rule `revert-check-pass`. If the build fails
or the new tests do not run, the check SHALL skip with a reason.

<!-- anchor: test-audit.revert-check -->

#### Scenario: targeting tests in the third tree
- **WHEN** the runner selects tests for the revert check
- **THEN** it narrows Go tests with a `-run` pattern and passes test files to other runners

#### Scenario: locating a revert finding
- **WHEN** the audit reports a test that passes on base
- **THEN** it cites the Go function's first line or the line naming the test in another language, falling back to the file's first line

#### Scenario: a test that checks nothing new
- **WHEN** `test_export_headers` passes with the source change reverted
- **THEN** a finding says it does not test the change, citing the revert check item

#### Scenario: the new tests need a new helper
- **WHEN** the reverted tree fails to compile because a helper the tests import was added in the change
- **THEN** the revert check is skipped with that reason and no finding is raised

### Requirement: Weak test patterns are flagged

The audit SHALL flag new tests using lgtmaybe's weak-test patterns:
`assertion_free`, `mocks_unit`, `flaky`, `happy_path_only`, `smoke_only`,
`bypass` and `snapshot_only`. These include mocking the unit under test,
only snapshotting output or testing only success when a criterion has an
error case. Each flag SHALL be a `low` `tests` finding with path and line.

<!-- anchor: test-audit.weak-tests -->

#### Scenario: source-only review
- **WHEN** the model inspects test source for weak patterns
- **THEN** no code runs and each finding is unconfirmed

#### Scenario: a mock of the thing under test
- **WHEN** a new test mocks `exportInvoices` and asserts the mock was called
- **THEN** a low finding says the test does not run the export

### Requirement: The forward check runs edited and deleted tests' base versions on the change

With a base checkout, the runner SHALL boot a build-only tree of head source
with base versions of edited and removed test files, and run those tests. A
base test failing while its head version passes SHALL be `info` when a
criterion asks for the new behaviour, else `medium` `test-edited-to-pass`. A
deleted test that fails SHALL be `medium` `deleted-test-fails`. A tree that
does not build, or a run where none ran, SHALL skip with a reason.

<!-- anchor: test-audit.forward-check -->

#### Scenario: an assertion edited to match a wrong total
- **WHEN** the change breaks the invoice total and edits `TestTotalSums` to expect the wrong total, and no criterion asks for it
- **THEN** a confirmed `medium` `test-edited-to-pass` finding points at the test and cites the forward check's test report

#### Scenario: an expectation the description asks for
- **WHEN** the same edit comes with a criterion that asks for the new total
- **THEN** the finding is `info` with rule `test-edited-as-described` and names that criterion

#### Scenario: a deleted test
- **WHEN** the change deletes a test that fails on head source
- **THEN** a `medium` `deleted-test-fails` finding points at the test on the base side of the diff
- **AND** a deleted test that passes raises nothing

#### Scenario: one diagnosis for an edited test
- **WHEN** an edited test passes on base and its base version fails on head
- **THEN** its `revert-check-pass` finding is dropped for the forward check's

#### Scenario: the criteria check never fits its schema
- **WHEN** the model's answer about the edited tests does not fit its schema after the retry
- **THEN** each edit stays a `medium` `test-edited-to-pass` finding that says the criteria were not checked

#### Scenario: nothing to check
- **WHEN** the change edits and deletes no tests
- **THEN** the result has no `forward_check` and no tree is booted

### Requirement: The mutation check mutates only changed lines

When the mutation check runs, `fc-runner` SHALL mutate only lines the diff
adds or changes in non-test Go, Python, TypeScript and JavaScript files. It
SHALL use gremlins, mutmut and Stryker in a writable copy of the head
checkout inside the sandbox, and SHALL drop any mutant outside those lines
before counting or reporting it.

<!-- anchor: test-audit.mutation-lines -->

#### Scenario: a tool mutates a whole file
- **WHEN** Stryker reports a mutant on line 40 of `src/total.ts` and the diff changed only lines 12 to 18
- **THEN** the mutant is dropped, is not counted and raises no finding

#### Scenario: a changed file in another language
- **WHEN** the diff changes `app/models/invoice.rb` and `total.go`
- **THEN** only `total.go` is mutated and the result lists Ruby as a skipped language

#### Scenario: changed test files
- **WHEN** the diff changes `total.go` and `total_test.go`
- **THEN** `total_test.go` is never mutated

### Requirement: The mutation check runs the tests mapped to criteria

The mutation check SHALL run the tests the audit mapped to at least one
criterion and, in a language with no mapped test or when the mapping
failed, every new and changed test of that language. It SHALL skip with a
reason when no test is selected, when the selected tests fail on the
unmutated tree, or when no changed line is in a supported language. A
mutant SHALL count as killed only when a selected test fails.

<!-- anchor: test-audit.mutation-tests -->

#### Scenario: no tests for the change
- **WHEN** the pull request changes `total.go` and adds no test
- **THEN** the check skips with the reason that no test covers the change, and no mutant runs

#### Scenario: the selected tests already fail
- **WHEN** `TestTotalRounding` fails on the unmutated tree
- **THEN** the check skips with that reason, and the suite's own `tests` finding stands

#### Scenario: the mapping failed
- **WHEN** the audit raised `mapping-failed` and the diff adds `TestTotalRounding`
- **THEN** the check runs `TestTotalRounding` against the mutants

#### Scenario: unit tests of the helper behind a criterion
- **WHEN** the criteria describe `GET /api/discount`, and the audit maps neither new test of `bulkDiscount` to one
- **THEN** the check runs both tests against the mutants, and a surviving mutant's finding names the new and changed tests, not criteria

#### Scenario: a mapped test in another language
- **WHEN** `TestTotalRounding` is mapped to a criterion and the unmapped `test_total_rounds` tests the changed `total.py`
- **THEN** the Go mutants run against `TestTotalRounding` alone, and the Python mutants run against `test_total_rounds`

#### Scenario: a Python version mutmut is not shipped for
- **WHEN** the diff changes `total.py` and `total.go`, and the tests run on Python 3.9
- **THEN** Python is a skipped language whose reason names 3.9 and the versions shipped, and the Go mutants still run

#### Scenario: a test runner Stryker cannot use
- **WHEN** the diff changes `total.ts` and the app's tests run under Mocha
- **THEN** TypeScript is a skipped language whose reason names Mocha, and the other languages still run

### Requirement: A surviving mutant is a tests finding

Each mutant on a changed line that the selected tests do not kill SHALL be
a confirmed `medium` `tests` finding with rule `mutant-survived`. It SHALL
point at the mutated line, show the mutation, name the criteria whose tests
ran and cite the mutation test result item. A mutant whose tests time out
SHALL count as killed. `fcx` SHALL add the score to the tests line.

<!-- anchor: test-audit.mutant-survived -->

#### Scenario: a boundary the tests do not pin
- **WHEN** the revert check passes, because the new tests fail on base, and the mutant that turns `>` into `>=` on line 14 of `total.go` survives
- **THEN** a `mutant-survived` finding points at line 14, shows the change from `>` to `>=` and says other tests outside the selection may still kill it

#### Scenario: tight tests
- **WHEN** every mutant on the changed lines is killed
- **THEN** no `mutant-survived` finding is raised and the tests line reads `mutants 12/12 killed`

#### Scenario: a surviving mutant under the default gate
- **WHEN** a run has every criterion verified and one `mutant-survived` finding, with `gate.fail_on: high`
- **THEN** the verdict is `verified` by V5 and the finding is listed with the others

#### Scenario: a mutation record over its size cap
- **WHEN** the mutation test result item is over its size cap, or the bundle cap, and is left out
- **THEN** the check reports no score and no `mutant-survived` finding, and its skipped reason names the size cap

### Requirement: Test fixes are advisory and cite evidence

fc-runner SHALL attach advisory suggestions to confirmed findings about tests that pass without the change, surviving mutants and unexplained edited or deleted tests. A suggestion MUST NOT change a verdict or edit a checkout. Reports MUST withhold advice without a confirmed finding and usable cited evidence.

<!-- anchor: test-audit.advisory -->

#### Scenario: a test passes without the change
- **WHEN** the revert check has a transcript and the test passes on base
- **THEN** the finding suggests an assertion that distinguishes the head from the base and cites the recorded run

#### Scenario: evidence is unavailable
- **WHEN** a finding has no indexed evidence or its redaction failed
- **THEN** the human report shows no suggested fix for that finding

#### Scenario: a suggestion is wrong
- **WHEN** a suggestion contradicts a recorded outcome
- **THEN** the report treats it as text and the evidence rules still decide the verdict
