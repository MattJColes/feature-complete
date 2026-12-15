---
description: When to trust a feature-complete verdict and when to look harder, and how triggers, triage and budgets keep runtime verification affordable.
---

# Trust and Cost

!!! note "Design settled, code in progress"
    The design is settled in the decision records and the code is being
    built, so this page describes intended behaviour.

Running a pull request costs real minutes and model tokens. It is worth that
cost only where its [verdict](../reference/glossary.md#verdict) can be
trusted, and only where being wrong is expensive. This page covers both
halves.

## Why You Can Trust a Verdict

Three things stand behind every posted verdict:

- **Evidence you can open.** Each [criterion](../reference/glossary.md#criterion)
  links to the video, photo, trace or HTTP exchange that backs it. You do not
  have to take the summary's word. Watch the clip.
- **Rules, not the model.** A fixed rule layer checks each proposal against
  the recorded evidence. It can only move a result away from `verified`, so
  the model cannot talk its way to a pass
  ([0006](../decisions/0006-verdict-from-rules-over-evidence.md)).
- **A second check on the trusted side.** In CI, the post job re-runs the
  same rules over the artifact and refuses a result they do not reproduce
  ([0003](../decisions/0003-fork-safety-inverts-lgtmaybe.md)). A tampered
  `verified` never reaches the pull request.

[Evidence and verdicts](evidence-and-verdicts.md) explains the rules.

## Where You Should Look Harder

The rules check that evidence of the right kind exists for each criterion.
They do not check that the video shows the right thing. That is still a
person's job, and some verdicts deserve a closer look.

- **The criteria may miss the intent.** The model restates the pull request.
  If it misreads a vague description, it can verify the wrong thing
  thoroughly. Read the criteria comment when it posts, and correct it with
  `/fc criteria`.
- **Assumed criteria are guesses.** An
  [assumed criterion](../reference/glossary.md#assumed-criterion) came from
  the diff, not the author. It counts like a stated one by default, and the
  report marks it. Weigh it accordingly.
- **High-risk criteria deserve the video.** A `verified` on a payment or
  permission change is worth watching, not just reading.
- **Flaky apps give noisy results.** A slow page or a race in the app can
  fail an attempt, or turn a pass `unverified` through a stray 5xx. Rerun one
  criterion with `/fc rerun <n>` before you trust either outcome.
- **The sandbox is not production.** Seeded data, stubbed third-party APIs
  and one container on a CI runner hide whole classes of bugs.
- **`partially_verified` means unproven, not fine.** Find out which criterion
  lacks evidence and why.

## What a Run Costs

A run spends two things: runner minutes and model tokens. The minutes go on
building images, booting the app, driving a browser per criterion, running
the tests (and the new ones again for the
[revert check](../reference/glossary.md#revert-check)) and probing changed
routes. The tokens go on reading the
pull request, the agent's turns and the verdict proposals.

We have not measured a typical run yet. The MVP will, and this page will
quote those numbers once they exist.

## Budgets

Every run has hard limits in the manifest's `budget` block. The values below
are defaults to tune, not measurements:

| Key | Default | Limits |
|---|---|---|
| `budget.max_minutes` | 25 | wall-clock time for the whole run |
| `budget.max_usd` | 5 | model spend, reported or estimated from token counts |
| `budget.max_turns` | 40 | agent turns per criterion attempt |

When the provider reports what a call cost, the runner counts that.
OpenRouter does, so a run through OpenRouter counts what OpenRouter charged.
Otherwise the runner estimates spend from each call's tokens and the model's
list price. The prices are Anthropic's first-party list prices, a default to
tune; Bedrock, Vertex and your own contract may differ. A Claude model
named the OpenRouter way, such as `anthropic/claude-sonnet-5.5`, gets its
Claude price. A model the runner has no price for, such as one from another
provider, is priced at the highest price it knows. So `max_usd` stops an
unknown model early, never late. Raise `max_usd` if that stops your runs too
soon.

When the time or money budget runs out, the runner stops starting new work. It
finishes the verdict with the evidence it has. Criteria it never started end
`unverified` with reason `not_attempted`, and the report warns
`budget_exhausted`. An attempt that hits `max_turns` without a proposal is
`unverified`, and its evidence is kept. A run that hits a budget never claims
more than it proved. [Set budgets and triggers](../how-to/set-budgets-and-triggers.md)
covers the settings.

Two more things keep cost down:

- **Model tiers.** `model.triage_model`, when set, handles cheap work such as
  intake classification and sweep summaries. `model.model` does the intent,
  the exercise and the verdict proposals. Both use one provider and one set of
  credentials ([0011](../decisions/0011-model-access.md)).
- **Caching.** Base-branch photos for visual comparison are cached per
  base commit, page, viewport and manifest hash, so a second pull request on
  the same base does not build base again. Built images are not reused: a
  key that left out the app's source would run code the pull request did not
  build ([open question 24](../decisions/open-questions.md)).
  A retried CI job resumes from cached durable state instead of starting over
  ([How a run works](how-a-run-works.md)).

## Triggers

CI does not verify every push. A verify run starts only when one of these
holds:

- the pull request has a label in `triggers.labels` (default `verify`);
- the change touches a path in `triggers.paths` (default none);
- someone with write access comments `/fc verify`.

Without a trigger, the job exits 0 in seconds and posts nothing. Like the
rest of the manifest, the triggers come from the base branch, so a pull
request cannot widen them for itself
([0004](../decisions/0004-manifest-and-feature-map-from-base.md)).

The slash command has a floor no setting lowers. It acts only on a new
comment, never an edit, from a user with write access, and it fails closed.
So a stranger on a public repo cannot start a paid run by commenting.

## Triage Skips What Has Nothing to Run

Once triggered, intake still checks whether there is anything to run. A
docs-only, config-only, infrastructure-only or library-internal change ends
`not_applicable` without booting a container. Path rules decide first, and the triage model
decides only when the rules cannot. A maintainer can force a run with
`/fc verify`. [Why run the code](why-run-the-code.md) covers when running is
not worth it.

## The Model Is Named, the Cost Is Not

Every posted report names the model that answered, for example
`claude-sonnet-5-5`, and the rule that decided the verdict. A reviewer needs
both to judge the result. A different model may read the same pull request
differently, so the name is part of the evidence.

Cost is never posted, in any comment, check run or report. The run result
records usage for budgets and for the operator, and that is where it stays.
The figure is an estimate from token counts, not an invoice. Prices differ by
provider, contract and region. And a dollar figure on a pull request invites
judging the change by its spend rather than by its evidence.
