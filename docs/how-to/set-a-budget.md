---
description: Cap the minutes, model spend and agent turns of each run, know what happens when a limit is reached, and see how spend is counted for each model provider.
---

# Set a Budget

**Goal.** You want every `fcx verify` run to stop before it costs too much
time or money. At the end your [manifest](../reference/glossary.md#manifest)
caps each run's minutes, estimated model spend and agent turns. You will
know what a run does when it reaches a limit, and how it counts spend for
your model provider.

## Before You Start

- A working manifest, `.feature-complete.yml`. See
  [Write a manifest](write-a-manifest.md).
- A model provider set up. See [Connect a model](connect-a-model.md).

## Steps

1. **Add a `budget` block to the manifest.**

    ```yaml
    budget:
      max_minutes: 25
      max_usd: 5
      max_turns: 40
    ```

    These are the defaults, which apply when you leave a field out. They
    are defaults to tune, not measured figures.

    | Field | Limits | Default |
    |---|---|---|
    | `max_minutes` | Wall-clock minutes for the whole run, a whole number of 1 or more | `25` |
    | `max_usd` | Estimated model spend for the whole run, in US dollars, more than 0 | `5` |
    | `max_turns` | Model turns in one attempt at one [criterion](../reference/glossary.md#criterion), a whole number of 1 or more | `40` |

    `fcx verify` reads the manifest from your base branch, not your
    branch. Commit the change to the base branch, or try it first with
    `fcx verify --use-head-manifest`.

2. **Or set your own default.** To change a limit for every repository you
   verify, put it in your user config file:

    ```bash
    fcx config set budget.max_usd 10
    fcx config get budget.max_usd
    ```

    ```text
    10	(user file)
    ```

    The manifest wins over your config file. If the manifest sets
    `budget.max_usd`, your value is ignored, and `fcx config get` names the
    source as `(manifest)`. Run it in your repository's top folder to see
    the manifest's value.

    A new budget makes a new run. `fcx verify` does not reuse a finished
    run on the same commit that had other limits. It says so and runs
    again from scratch.

3. **Know what happens when time or money runs out.** The run checks
   `max_minutes` and `max_usd` before it starts each criterion, before
   each model turn of each active criterion, and once after the last
   criterion. Once either limit is reached, the run stops starting new
   work:

    - Each active criterion stops before its next model turn. It ends
      `unverified` with reason `model unverified`, or `failed` if a check
      it already recorded failed. It never ends `verified`. Its card in
      `report.html` names the limit, such as
      `The attempt stopped before turn 7: the run reached its time limit of 25 minutes (budget.max_minutes).`
      The evidence it recorded is kept.
    - Criteria it has not started end `unverified`, with reason
      `not attempted`.
    - The test audit is skipped, so the Tests line reads `not run.`
    - The [verdict](../reference/glossary.md#verdict) comes from the
      criteria it did try. If it tried none, the run ends `not_runnable`
      with reason `no_criteria_attempted`.

    While the run goes, `fcx` prints the warning as it happens:

    ```text
    fcx: warning budget_exhausted: the run reached its estimated model spend limit of $5.00 (budget.max_usd)
    ```

    The report repeats it and names the criteria it skipped:

    ```text
    Warning (budget_exhausted): The run reached its estimated model spend limit of $5.00 (budget.max_usd). Criteria ac-4 and ac-5 were not attempted.
    ```

    A time limit reads
    `the run reached its time limit of 25 minutes (budget.max_minutes)`.

    A run can still go a little past either limit. Reading the change,
    booting the app and the [baseline sweep](../reference/glossary.md#baseline-sweep)
    run before the first check. A model turn or a tool call already
    running is never cut short, because stopping a tool call half way
    could leave the app in an unknown state. Leave room for one model turn
    and the tool calls it makes.

    Each check records the time and the spend it saw. A run that resumes
    after a crash reads those records again, so it stops at the same turn
    it would have stopped at.

4. **Know what happens when turns run out.** `max_turns` applies to each
   attempt on its own. An attempt that reaches it stops without an answer.
   The criterion ends `unverified` with reason `model unverified`, and its
   card in `report.html` says
   `The attempt reached max_turns (40) without a proposal.` The run then
   carries on with the next criterion. Raise `max_turns` if long flows
   keep stopping here, or give the agent a shorter path with a
   [Feature Map](../reference/glossary.md#feature-map).

5. **Know how spend is counted.** The runner adds up the cost of every
   model call. How it prices a call depends on the provider:

    | Provider | How a call is priced |
    |---|---|
    | `openrouter` | The cost OpenRouter reports for the call. A call with no reported cost is priced as one of the rows below |
    | `anthropic`, `bedrock`, `vertex` | Tokens times Anthropic's published list price for that Claude model, which is built into `fc-runner` |
    | `ollama` | Nothing. A local model costs no money per call |
    | `openai`, `azure`, `zai`, `openai-compatible` | Not priced, unless the model is a Claude model the table knows. `fc-runner` does not guess a price |

    The built-in prices are defaults to tune. Bedrock and Vertex bill
    Claude separately, and your contract may differ. Cache reads count at a
    tenth of the input price, and cache writes at 1.25 times it. That is an
    estimate too.

    A call `fc-runner` cannot price still counts its tokens, but adds
    nothing to the spend. So `max_usd` cannot stop a run on such a model.
    `max_minutes` and `max_turns` still apply, so set them to cap the run.
    The runner prints this warning once:

    ```text
    fc-runner: warning: a model call had no known price or no usage report after an error, so budget.max_usd does not count it and cannot stop the run; budget.max_minutes and budget.max_turns still apply, and run-result.json leaves out usage.estimated_usd
    ```

    If a run mixes priced and unpriced calls, the priced spend still
    counts against `max_usd`.

    A Claude model gets its list price under any of its names. That
    includes a Bedrock model ID such as
    `us.anthropic.claude-sonnet-5-5-v1:0`, a date suffix such as
    `-20261101`, and the OpenRouter form `anthropic/claude-sonnet-5.5`.
    The triage model is priced as itself.

6. **See what a run spent.** No report shows a cost. They name the model
   only. The spend is in the `usage` block of `run-result.json`:

    ```bash
    jq .usage .fc/runs/<run id>/run-result.json
    ```

    ```json
    {
      "minutes": 12.7,
      "model_calls": 38,
      "input_tokens": 412000,
      "output_tokens": 18300,
      "estimated_usd": 2.31
    }
    ```

    `model_calls` counts attempts, including timeouts, HTTP 429 responses
    and failed requests. A schema correction counts as a second attempt.
    The runner allows one correction per structured reply. If a request
    fails without a cost report, the runner keeps earlier usage and leaves
    out `estimated_usd`. An error that stops the process can leave no result
    file at all.

    Each model request has a two-minute timeout, a default to tune.
    A shorter caller deadline wins. The SDK stops on a timeout or HTTP 429
    without sending the request again. Check provider usage before starting
    a new run. The provider may have processed a timed-out request.

    `estimated_usd` is the figure the budget counts. It is not a bill.
    It is left out when any call had no price, because the true figure is
    unknown. `input_tokens` includes cached tokens. A run that resumed after a crash
    still counts what it spent before the crash.

7. **Know what the mutation check spends.** The
   [mutation check](../reference/glossary.md#mutation-check) calls no
   model, so it adds nothing to `max_usd`. It spends minutes. By default
   it runs only on a change lgtmaybe rates high or critical risk. Two
   fields in the manifest cap it:

    ```yaml
    tests:
      mutation:
        max_mutants: 40
        timeout: 300s
    ```

    | Field | Limits | Default |
    |---|---|---|
    | `max_mutants` | The most mutants one run tries, from 1 to 1000 | `40` |
    | `timeout` | How long the check may run | `300s` |

    Both are defaults to tune, not measured figures. The check runs the
    mutants in order of file, line and kind of change, so a run on the
    same commit tries the same ones. Mutants past `max_mutants` are
    counted as not run.

    The check stops at whichever comes first: `timeout`, or the end of
    `max_minutes` for the whole run. The mutants that finished keep their
    results. The mutant that was running when time ran out, and every one
    after it, count as not run. `run-result.json` marks the score
    partial and says why:

    ```json
    {
      "ran": true,
      "mutants": 12,
      "killed": 11,
      "survived": 1,
      "not_run": 28,
      "partial": true,
      "stop_reason": "timeout"
    }
    ```

    The reason is `timeout` when `timeout` ran out first, and
    `budget_exhausted` when the run's `max_minutes` did. A partial score
    still reports every surviving mutant it found.

    Each mutant is recorded as soon as it finishes. A run that resumes
    after a crash keeps those results, runs only the mutants it had not
    finished, and stops at the same time it would have stopped at.

## Check It Worked

- `fcx config get budget.max_usd`, run in your repository, prints the
  value you set and where it came from.
- After a run, `run-result.json` has a `usage` block, and
  `estimated_usd` is below `max_usd` or close to it. On an unpriced
  model, `estimated_usd` is missing and the run log has the warning
  above.
- A run that reaches a limit still writes a full report, with a
  `budget_exhausted` warning.
- On a risky change, `jq .tests.mutation run-result.json` shows how many
  mutants ran. `partial: true` means the check stopped early, and
  `stop_reason` says why.

## Related

- [Manifest reference](../reference/manifest.md)
- [Connect a model](connect-a-model.md)
- [Read a report](read-a-report.md)
- [Trust and cost](../explanation/trust-and-cost.md)
- [Verdict rules](../reference/verdict-rules.md)
