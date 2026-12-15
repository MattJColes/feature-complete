---
description: Limit how long and how much a run may spend, and choose which pull requests CI verifies at all.
---

# Set Budgets and Triggers

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This page is for a maintainer who wants runs where being wrong is
expensive, and nowhere else. At the end your manifest caps the minutes,
model spend and agent turns of each run. CI verifies only pull requests that
carry a label, touch a listed path, or get a `/fc verify` comment.

## Before You Start

- A working [manifest](../reference/glossary.md#manifest). See
  [Write a manifest](write-a-manifest.md).
- For triggers: a CI integration, such as
  [Use as a GitHub Action](use-as-github-action.md).

## Steps

1. **Set the budget.** Every value below is a default to tune, not a
   measured figure.

    ```yaml
    budget:
      max_minutes: 25
      max_usd: 5
      max_turns: 40
    ```

    `max_minutes` is wall-clock time for the whole run. `max_usd` is model
    spend: the cost the provider reported, or an estimate from token counts. `max_turns` is the most agent turns
    in one [criterion](../reference/glossary.md#criterion) attempt.

2. **Know what happens when it runs out.** When either the minutes or the
   spend limit is reached, the run stops starting new work. It finishes the
   [verdict](../reference/glossary.md#verdict) with the evidence it has.
   Criteria it never started end `unverified` by rule C1, and the report
   warns `budget_exhausted`. The warning names the limit and what was left:

    ```text
    budget_exhausted: The run reached its estimated model spend limit of $1.00 (budget.max_usd). Criteria ac-4 and ac-5 were not attempted.
    ```

    The runner checks the budget before it starts each criterion and once
    after the last. Each check emits a `budget` event in the runner's
    [NDJSON](../reference/glossary.md#ndjson) event stream. The check that
    stops the run also sets `exhausted`:

    ```json
    {"type": "budget", "data": {"minutes_used": 4.4, "usd_used": 1.02, "exhausted": true}}
    ```

    A criterion already running when the money runs out finishes, so a run
    can spend a little past `max_usd`. Leave headroom for one criterion.

3. **Send cheap work to a cheap model.** Set `model.triage_model` for intake
   and sweep summaries. Intent, exercise and verdict proposals use
   `model.model`. Both use one provider and one credential. See
   [Choose a model](choose-a-model.md).

4. **Know where spend shows.** The run result records usage for you and the
   budget. No posted comment, check run or report shows a cost; they name
   the model only. Read the usage in the `usage` block of `run-result.json`:

    ```json
    "usage": {"minutes": 12.7, "model_calls": 38, "input_tokens": 412000, "output_tokens": 18300, "estimated_usd": 2.31}
    ```

    `estimated_usd` is not a bill. Through OpenRouter it is what OpenRouter
    reported each call cost; elsewhere it is an estimate from list prices. See
    [Trust and cost](../explanation/trust-and-cost.md#budgets).

5. **Choose the triggers.** CI never verifies every push by default. A run
   starts only when one of these holds:

    - the pull request has a label in `triggers.labels` (default `verify`);
    - the change touches a path matching `triggers.paths`;
    - a user with write access comments `/fc verify`.

    ```yaml
    triggers:
      labels: [verify]
      paths: [src/**, app/**]
    ```

    With no trigger, the job exits 0 and posts nothing.
    TODO(phase-2): how the label filter in the workflow and the path triggers
    in the manifest work together.

6. **Let caches cut repeat work.** Base branch photos for visual
   comparison are cached per base commit, page, viewport and manifest hash.
   A second pull request on the same base reuses them and does not build
   base again. Built images are not reused. TODO(phase-2): the CI cache step
   that keeps the photos between jobs.

## Check It Worked

- A pull request with no label and no matching path finishes in seconds and
  posts nothing.
- A run that hits `max_usd` still writes a result, with `budget_exhausted`.
- No posted output shows a money figure.

## Related

- [Manifest reference](../reference/manifest.md)
- [Trust and cost](../explanation/trust-and-cost.md)
- [Verdict rules](../reference/verdict-rules.md)
- [Use as a GitHub Action](use-as-github-action.md)
