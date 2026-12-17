---
description: Pick the model that drives your runs, decide whether a cheaper triage model is worth it, and compare candidates on your own changes with --model.
---

# Choose a Model

**Goal:** pick the model that drives your runs. At the end you will have a
`model:` block in your [manifest](../reference/glossary.md#manifest), and a
way to compare candidates on changes you know well.

There is no measured ranking of models for feature-complete yet. This page
tells you what a model must do, what we have seen in a few real runs, and how
to test candidates yourself.

## Before You Start

- A model you can reach. See [Connect a model](connect-a-model.md) for each
  provider's setup.
- A change you know well. A change with a bug you already know about is
  best, because you can see whether each model catches it.
- A [Feature Map](../reference/glossary.md#feature-map), if you can. It helps
  every model find its way around your app. See
  [Write a Feature Map](write-a-feature-map.md).

## What the Model Does

The manifest names two models. Both use the same provider and credential.

```yaml
model:
  provider: anthropic
  model: claude-sonnet-5-5
  triage_model: claude-haiku-5-5
```

- **`model`** does the main work. It reads your change and restates it as
  [criteria](../reference/glossary.md#criterion). Then, for each criterion,
  it drives the browser, HTTP and shell tools and proposes a result.
- **`triage_model`** does the small jobs. It decides whether a change needs
  running when the file names alone cannot tell. It also judges visual
  changes the [baseline sweep](../reference/glossary.md#baseline-sweep)
  finds, by looking at photos of the page before and after. It defaults to
  `model`.

The model proposes; it does not decide. Fixed rules decide each
[verdict](../reference/glossary.md#verdict) from the evidence, and they can
only move a result away from `verified`. A weak model shows up as criteria
left `unverified`, or as failures that are not real. It cannot produce a
false pass on its own.

## What Any Model Needs

- **Tool calling.** The model works through tools on every turn. A model
  without tool support cannot drive a run.
- **JSON output.** Every reply must match a JSON schema. A reply that does
  not match is retried once with the error, then the step fails. Anthropic
  models get this through a forced tool call, and the rest through a JSON
  schema `response_format`.
- **Image input, for the triage model.** Judging a visual change sends three
  photos. If your app has pages, pick a `triage_model` that accepts images.
  When `triage_model` is not set, `model` needs to accept them.

Bedrock and Vertex serve Claude models only in this release.

## What We Have Seen So Far

The project ran two models through OpenRouter on one seeded change. The
change added a CSV export with `from` and `to` date filters, but the handler
ignored them. A good run fails the filter criteria and verifies the rest.

| Model | Feature Map | Caught the bug | Verdict | Verified | Reported cost | Time |
|---|---|---|---|---|---|---|
| `deepseek/deepseek-v4.1-flash` | no | yes | `failed` | 7 of 9 | $0.028 | 3.7 min |
| `anthropic/claude-sonnet-5.5` | no | no | `partially_verified` | 1 of 7 | $0.36 | 3.0 min |
| `deepseek/deepseek-v4.1-flash` | yes | yes | `failed` | 5 of 11 | $0.055 | 5.8 min |

Each row is one run on one change, in December 2026. Cost is what OpenRouter
reported. Two other runs hit bugs in feature-complete itself, since fixed, so
they are left out.

What the runs showed:

- DeepSeek V4.1 Flash caught the bug at about a tenth of Sonnet 5.5's cost.
- Sonnet 5.5 was more careful. Without a Feature Map it could not find how to
  create an invoice. It reported each setup step it could not meet, rather
  than guess. DeepSeek found the route from the diff.
- A Feature Map names the routes, so the model spends fewer turns searching.

Three runs on one change are anecdotes, not a benchmark. Do not pick a team
default from them. Try candidates on your own changes instead.

## Cost and Quality Trade-Offs

What a run costs depends on how many criteria your change has and how many
turns each one takes. A larger model may need fewer turns, so a cheaper model
is not always a cheaper run. Compare whole runs, not prices per token.

A smaller `triage_model` cuts the cost of the small jobs. They take a few
calls per run, while each criterion can take many turns, so the main `model`
matters most.

If nothing may leave your machine, use a local model through ollama.
Everything sent to a hosted model is [redacted](../reference/glossary.md#redaction)
first. See [Data and privacy](../explanation/data-and-privacy.md) for what a
request holds. How well local models drive a run has not been measured.

### The Spend Limit

`budget.max_usd` stops a run when its model spend reaches the limit. The
default is `5`, a default to tune. How a run counts spend depends on the
model:

| Model | How spend is counted |
|---|---|
| Any model through OpenRouter | The cost OpenRouter reports for each call. |
| A Claude model on Anthropic, Bedrock or Vertex | Tokens priced from a list-price table. |
| A local model through ollama | Nothing. A local call costs no money. |
| Any other model | Not counted. The runner has no price for it and does not guess one. |

A Bedrock model ID such as `us.anthropic.claude-sonnet-5-5-v1:0` gets the
list price of the Claude model it names.

With a model in the last row, `budget.max_usd` cannot stop the run. The
runner prints a warning once, and `budget.max_minutes` and `budget.max_turns`
still apply. Set those to cap the run, or use the model through OpenRouter,
which reports each call's cost. See [Set a budget](set-a-budget.md).

## Compare Candidates

1. **Look at the criteria first.** `fcx criteria` runs only the intent stage.
   It boots nothing, so it is quick and cheap. Run it once per candidate:

    ```bash
    fcx criteria --model deepseek/deepseek-v4.1-flash
    fcx criteria --model anthropic/claude-sonnet-5.5
    ```

    Check that each list covers what your change does, and nothing it does
    not.

2. **Run the whole pipeline for each candidate.** Give each run its own
   folder, so the reports sit side by side:

    ```bash
    fcx verify --model deepseek/deepseek-v4.1-flash --output .fc/compare/deepseek
    fcx verify --model anthropic/claude-sonnet-5.5 --output .fc/compare/sonnet
    ```

3. **Compare the reports.** Open each `report.html`. Look at whether the
   model caught the bug you know about, how many criteria ended `unverified`,
   and whether any failure is not real. See [Read a report](read-a-report.md).

4. **Write your choice into the manifest.** Commit the `model:` block to your
   base branch, because `fcx` reads the manifest from there.

`--model` replaces `model.model` only. The provider and `triage_model` stay
as they are. To try another provider, change `model.provider` too:

- If the manifest has no `model:` block, set yours with `fcx config set
  model.provider <provider>`.
- If it has one, edit it on your branch and run `fcx verify
  --use-head-manifest`. That flag reads the manifest from your branch instead
  of the base.

## Check It Worked

- `fcx config get model.model` prints the model in use and where it came
  from, such as `claude-sonnet-5-5	(manifest)`.
- The last lines of `report.md` name the model, such as
  ``Model: `claude-sonnet-5-5`. Rules v2, rule V4.`` Reports name the model,
  never a cost.
- `run-result.json` names the provider and both models in its `model` object.

## Related

- [Connect a model](connect-a-model.md)
- [Set a budget](set-a-budget.md)
- [Write a Feature Map](write-a-feature-map.md)
- [Evidence and verdicts](../explanation/evidence-and-verdicts.md)
- [Verdict rules](../reference/verdict-rules.md)

## Allow for Outside Calls

The main model also drafts replies to unmatched HTTP calls. These requests
add to usage. To avoid that cost, turn off synthesis and
[write fake files](fake-outside-calls.md) for the services your app calls.
