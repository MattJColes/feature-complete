# cost-and-budget Specification

## Purpose

Runtime verification costs real minutes and tokens, so it runs where being
wrong is expensive and stops cleanly when the budget runs out. Covers
triggers, triage, budgets, model tiers and caching.

## Requirements

### Requirement: CI runs only on a trigger

A CI entrypoint SHALL start a verify run only when the pull request has a
label in `triggers.labels` (default `verify`), a writer comments `/fc
verify`, or the change touches a path in `triggers.paths`. It MUST NOT run on
every push by default. Without a trigger it SHALL exit 0 and post nothing.

<!-- anchor: cost-and-budget.triggers -->

#### Scenario: a push with no label
- **WHEN** a commit is pushed to a pull request without the `verify` label and no path matches
- **THEN** the job exits 0 in seconds and no run starts

### Requirement: Budgets stop the run cleanly

`fc-runner` SHALL track elapsed minutes and estimated model spend, emit
`budget` events and stop starting work at `budget.max_minutes` or
`budget.max_usd`, including the next model turn of a running attempt.
A stopped run SHALL skip the test audit, finish the verdict with existing evidence,
mark unstarted criteria `not_attempted` and warn `budget_exhausted`.

<!-- anchor: cost-and-budget.budgets -->

#### Scenario: recording budget checks
- **WHEN** the runner checks the budget before each criterion, once after the last and before each model turn
- **THEN** it records each reading as a step for replay on resume

#### Scenario: an attempt cannot resume in a new sandbox
- **WHEN** a crash leaves recorded model calls in an attempt that returns stale without replaying them
- **THEN** the next budget check and the final report count those calls exactly once, even after another restart

#### Scenario: a tool call reaches the limit
- **WHEN** a budget runs out during a tool call
- **THEN** the call finishes and every stopped attempt proposes `unverified`

#### Scenario: the money runs out mid-run
- **WHEN** spend reaches `max_usd` after criterion 3 of 5
- **THEN** criteria 4 and 5 are `unverified` by rule C1 and the report says the budget ran out

#### Scenario: a criterion is running when the money runs out
- **WHEN** spend passes `max_usd` during criterion 3
- **THEN** criterion 3's attempt stops before its next model turn, criterion 3 ends `unverified` with its reasoning naming the budget, and criterion 4 is not started

#### Scenario: a run resumes after the time ran out
- **WHEN** the runner crashes after an attempt's turn 2 and resumes once `max_minutes` has passed
- **THEN** turns 1 and 2 replay their recorded readings and the attempt stops before turn 3, as it would have without the crash

### Requirement: Spend is the reported cost or an estimate from list prices

The runner SHALL use the reported cost of each model call or estimate it
from input, output and cache tokens at the model's list price per million.
It MUST NOT invent a price. For an unpriced call it SHALL count tokens,
warn the operator once that `budget.max_usd` cannot limit the run and omit
`usage.estimated_usd` from the result.

<!-- anchor: cost-and-budget.estimate -->

#### Scenario: provider cost accounting
- **WHEN** the runner calls OpenRouter
- **THEN** it requests usage accounting and takes the cost from `usage.cost`
- **AND** it treats any cost other than a non-negative number as missing

#### Scenario: local inference
- **WHEN** the runner calls local ollama
- **THEN** it counts the reported cost of zero

#### Scenario: estimating a call without a valid reported cost
- **WHEN** the report is invalid or absent, as with providers other than OpenRouter and ollama
- **THEN** the runner maps Bedrock IDs such as `us.anthropic.claude-sonnet-5-5-v1:0`, Vertex names and OpenRouter names such as `anthropic/claude-sonnet-5.5` to the model served
- **AND** it uses Anthropic's first-party list prices as tunable defaults, with cache reads at 10% and writes at 125% of input price

#### Scenario: a model from another provider
- **WHEN** the run uses a model the price table does not list, through a provider that reports no cost
- **THEN** its calls add no spend, `fc-runner` warns once that `max_usd` cannot stop the run, `max_minutes` and `max_turns` still apply, and `run-result.json` has no `usage.estimated_usd`

#### Scenario: a local ollama model
- **WHEN** the run uses a model through ollama
- **THEN** its calls cost nothing and `max_usd` is never reached

#### Scenario: OpenRouter reports the cost
- **WHEN** the run uses `deepseek/deepseek-v4.1-flash` through OpenRouter and each reply carries `usage.cost`
- **THEN** spend is the sum of those costs, not the highest known price

### Requirement: Model tiers send cheap work to a cheap model

Intake classification and sweep summaries SHALL use `model.triage_model` when
set; intent, exercise and verdict proposals SHALL use `model.model`. Both
SHALL use one provider and one credential set.

<!-- anchor: cost-and-budget.tiers -->

#### Scenario: provider timeout or throttle
- **WHEN** either tier times out or receives HTTP 429
- **THEN** the adapter surfaces the error without an SDK retry
- **AND** usage counts the attempted call and omits the total spend estimate if the failed request supplied no cost report
- **AND** each completion respects the earlier of the caller deadline or two minutes, a default to tune

#### Scenario: a structured reply needs correction
- **WHEN** a reply fails its schema
- **THEN** the runner asks once for a corrected reply, counts both requests and retains known usage even if the correction fails
- **AND** if intent still fails its schema, the result records `no_criteria_attempted` with a fixed `intent_schema_failed` warning and no model reply text

#### Scenario: no triage model
- **WHEN** `triage_model` is unset
- **THEN** every call uses `model.model`

### Requirement: Builds and base photos are cached

The runner SHALL cache base-branch photos for visual comparison per base
commit, page, viewport and manifest hash, never shared across repos, and
SHALL build base only when a photo it needs is missing. A built image SHALL
NOT be reused under a key that leaves out any file of its build context
(open question 24).

<!-- anchor: cost-and-budget.base-photos -->

#### Scenario: a second run on the same base
- **WHEN** two pull requests share a base commit
- **THEN** the second reuses the base photos and does not build base again

### Requirement: Spend is never posted

The run result SHALL record usage for budgets and the operator, and no posted
comment, check run or report SHALL show a cost.

#### Scenario: a finished run
- **WHEN** the summary is posted
- **THEN** it names the model and shows no money figure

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
