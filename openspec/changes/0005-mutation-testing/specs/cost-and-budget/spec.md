## MODIFIED Requirements

### Requirement: Mutation runs only on a risky change or on request

`fc-runner` SHALL run the mutation check only when `tests.mutation.mode` is
`always`, or is `risk` (the default) and the request's risk level is `high`
or `critical`. Otherwise it MUST NOT build a mutation tree, pull the
mutation tools or start a mutant, and SHALL record the skip reason. A
missing risk level SHALL count as `unknown`.

<!-- anchor: cost-and-budget.mutation-trigger -->

#### Scenario: no lgtmaybe marker
- **WHEN** the request's risk level is `unknown` and the manifest has no `tests.mutation`
- **THEN** no mutant runs, no tools image is pulled and the result says the risk is unknown

#### Scenario: a medium-risk change
- **WHEN** the risk level is `medium` and the mode is `risk`
- **THEN** no mutant runs and the run costs no more than it did without the check

#### Scenario: a high-risk change
- **WHEN** the risk level is `high` and the mode is `risk`
- **THEN** the mutation check runs

#### Scenario: the repo asks for it
- **WHEN** the mode is `always` and the risk level is `unknown`
- **THEN** the mutation check runs

#### Scenario: the repo turns it off
- **WHEN** the mode is `off` and the risk level is `critical`
- **THEN** no mutant runs

### Requirement: The mutation budget stops the check and keeps the partial score

`fc-runner` SHALL run at most `tests.mutation.max_mutants` mutants (default
40), ordered by path, line and operator, within the smaller of
`tests.mutation.timeout` (default `300s`) and the run's remaining minutes.
Both defaults are to tune, not measured. Each mutant SHALL be its own `safe`
durable step. A stopped check SHALL keep its finished mutants and report
`partial` with the counts and the stop reason.

<!-- anchor: cost-and-budget.mutation-budget -->

#### Scenario: more mutants than the cap
- **WHEN** the changed lines give 120 mutants
- **THEN** the first 40 in path, line and operator order run, and the result counts 80 as not run

#### Scenario: the time limit runs out
- **WHEN** the timeout passes while the fourth mutant runs
- **THEN** the fourth mutant and those after it count as not run, the first three results stand and the result says `partial` with the reason `timeout`

#### Scenario: the run has little time left
- **WHEN** `budget.max_minutes` leaves 2 minutes when the check starts and the timeout is `300s`
- **THEN** the check stops after 2 minutes with the reason `budget_exhausted`

#### Scenario: a resumed check
- **WHEN** the runner crashes after the second mutant and resumes
- **THEN** the first two mutants replay their recorded results and only later mutants run
