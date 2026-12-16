---
description: When to trust a feature-complete verdict and when to look harder, what a run spends, and how budgets keep it in bounds.
---

# Trust and Cost

A run costs real minutes and model tokens. It is worth that cost where its
[verdict](../reference/glossary.md#verdict) can be trusted, and where being
wrong is expensive. This page covers both halves.

## Why You Can Trust a Verdict

Two things stand behind every verdict:

- **Evidence you can open.** Each [criterion](../reference/glossary.md#criterion)
  links to the video, photo, trace or HTTP exchange that backs it. You do not
  have to take the summary's word. Watch the clip.
- **Rules, not the model.** Fixed rules check each proposal against the
  recorded evidence. They can only move a result away from `verified`, so the
  model cannot talk its way to a pass.

Every report also names the model that answered, such as `claude-sonnet-5-5`,
and the rule that decided each result. A different model may read the same
change differently, so the name is part of the evidence.
[Evidence and verdicts](evidence-and-verdicts.md) explains the rules.

## Where to Look Harder

The rules check that evidence of the right kind exists. They do not check
that the video shows the right thing. That is still your job, and some
verdicts deserve a closer look.

- **The criteria may miss the intent.** If the model misreads a vague commit
  message, it can verify the wrong thing thoroughly. Run `fcx criteria` first,
  and sharpen the commit message if the criteria are off.
- **Assumed criteria are guesses.** An
  [assumed criterion](../reference/glossary.md#assumed-criterion) came from
  the diff, not from you. It counts like a stated one, and the report marks
  it.
- **High-risk criteria deserve the video.** A `verified` on a payment or
  permission change is worth watching, not just reading.
- **Flaky apps give noisy results.** A slow page or a race in the app can
  fail an attempt, or turn a pass `unverified` through a stray 5xx.
- **The sandbox is not production.** Seeded data, local fakes for third-party
  services and one machine hide whole classes of bugs.
- **`partially_verified` means unproven, not fine.** Find out which criterion
  lacks evidence and why.

## What a Run Costs

A run spends two things: time on your machine and model tokens. The time goes
on building images, booting the app, driving a browser per criterion and
running the tests, plus the new tests again for the
[revert check](../reference/glossary.md#revert-check). The tokens go on
reading the change, the agent's turns and the verdict proposals.

We have not measured a typical run yet, so this page quotes no figures.

## Budgets

Every run has hard limits, set in the manifest's `budget` block. The values
below are defaults to tune, not measurements:

| Key | Default | Limits |
|---|---|---|
| `budget.max_minutes` | 25 | wall-clock time for the whole run |
| `budget.max_usd` | 5 | model spend, reported or estimated |
| `budget.max_turns` | 40 | agent turns per criterion attempt |

When the provider reports what a call cost, as OpenRouter does, the runner
counts that. Otherwise it estimates spend from each call's tokens and the
model's list price. The prices are Anthropic's first-party list prices, a
default to tune; Bedrock, Vertex and your own contract may differ. A local
ollama model costs nothing. For any other model the runner has no price
for, it does not make one up. It counts the tokens, warns once that
`max_usd` cannot hold the run, and leaves the cost out of the result.
`max_minutes` and `max_turns` still cap that run.

When time or money runs out, the runner stops starting new criteria and skips
the test audit. The criterion it is on stops before its next model turn and
ends `unverified`, or `failed` by a check it already recorded. It finishes the
verdict with the evidence it has. Criteria it never started end `unverified`,
and the result warns `budget_exhausted`. An
attempt that hits `max_turns` without a proposal is `unverified`, and its
evidence is kept. Its reasoning counts what it spent its turns on: calls per
tool, tool errors, rejected proposals and turns with no tool call. Many
turns with no tool call point at the model, not your app. A run that hits a budget never claims more than it proved.
[Set a budget](../how-to/set-a-budget.md) covers the settings.

## Keeping Cost Down

- **Skip what has nothing to run.** A docs-only, tooling-only,
  infrastructure-only or library-internal change ends `not_applicable`
  without booting anything.
- **A cheaper model for small calls.** `model.triage_model`, when set,
  handles intake and sweep summaries. `model.model` does the criteria, the
  agent and the verdict proposals. Both use the same provider and
  credentials.
- **Cached base photos.** Photos of the base for visual comparison are cached
  per base commit, page, viewport and manifest. A second change on the same
  base does not build the base again.
- **Resume instead of restart.** An interrupted run picks up where it
  stopped, and never pays twice for a model call it already recorded
  ([How a run works](how-a-run-works.md#if-a-run-is-interrupted)).

## Cost Stays Out of the Report

`run-result.json` records token usage and the estimated spend, for budgets
and for you. The reports never show a cost. The figure is an estimate, not an
invoice, and prices differ by provider, contract and region. A dollar figure
next to a change also invites judging it by its spend rather than its
evidence.
