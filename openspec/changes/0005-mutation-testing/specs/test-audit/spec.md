## MODIFIED Requirements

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
