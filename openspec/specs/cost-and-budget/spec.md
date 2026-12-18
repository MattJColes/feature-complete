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
`budget` events, and stop starting new work when either `budget.max_minutes`
or `budget.max_usd` is reached, including the next model turn of a running
attempt. A stopped run SHALL finish the verdict with the evidence it has,
mark unstarted criteria `not_attempted`, and warn `budget_exhausted`.

<!-- anchor: cost-and-budget.budgets -->

Checks run before each criterion, once after the last, and before each
model turn of an attempt. Each records its reading as a step, so a resume
replays it. A running tool call is never cut short. A stopped attempt
proposes `unverified`. A stopped run skips the test audit.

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

The runner SHALL count each model call's spend as the cost the provider
reported for it, or, when the provider reported none, estimate it from the
call's input, output and cache tokens and the model's list price per million
tokens. A call it cannot price MUST NOT be given an invented price: its
tokens are counted, the operator is warned once that `budget.max_usd`
cannot hold the run, and the result leaves out `usage.estimated_usd`.

<!-- anchor: cost-and-budget.estimate -->

OpenRouter reports each call's cost as `usage.cost`, so the runner asks for
usage accounting there and counts that figure. A local ollama call costs
nothing, so ollama reports a cost of zero. No other provider reports one.
A reported cost that is not a number of zero or more is no report. The prices
are Anthropic's first-party list prices and are defaults to tune. Bedrock
model IDs such as `us.anthropic.claude-sonnet-5-5-v1:0`, Vertex names, and
OpenRouter names such as `anthropic/claude-sonnet-5.5`, map to the model they
serve. Cache reads count at a tenth of the input price and
cache writes at a quarter more.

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
