---
description: Pick the provider and model that drive fc-runner's browser agent, decide on a triage model, and try candidates before you set a team default.
---

# Choose a Model

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal:** you look after a repo that uses feature-complete, and you need to
pick the model that drives each run. At the end you will have a `model` block
in your [manifest](../reference/glossary.md#manifest), a provider whose
credential you can supply, and a way to compare candidates on your own pull
requests.

## Before You Start

- A manifest on your base branch. See [Write a manifest](write-a-manifest.md).
- Access to at least one model provider: an API key, a cloud account for
  keyless Bedrock, Vertex or Azure, or a local model server.
- A few recent pull requests you know well, to try candidates on.

## Steps

1. **Know what the model does.** `model.model` restates the pull request as
   [criteria](../reference/glossary.md#criterion), drives the tools for each
   one and proposes a status. The optional `model.triage_model` does cheap
   work: intake and [baseline sweep](../reference/glossary.md#baseline-sweep)
   summaries. Both use one provider and one credential set.
2. **Check the hard requirements.** The model must support tool calling,
   because the agent loop works through tools. It must also return JSON that
   matches a schema in `schemas/`. A reply that fails its schema is retried
   once with the error, then the call errors. Anthropic models are asked for
   JSON through a forced tool call; OpenAI-compatible models through a JSON
   schema response format. Each adapter is tested against a recorded
   exchange in its provider's wire format. These are the model names those
   fixtures use. They prove the wire format, not how well a model drives a
   run:

    | Provider | Fixture model |
    |---|---|
    | `anthropic` | `claude-sonnet-5-5` |
    | `bedrock` | `us.anthropic.claude-sonnet-5-5-v1:0` |
    | `openai` | `gpt-5` |
    | `openrouter` | `anthropic/claude-sonnet-5.5` |
    | `ollama` | `qwen3:8b` |

    `zai`, `azure` and `openai-compatible` use the same adapter as `openai`,
    and `vertex` the same as `anthropic`. On Vertex, only Claude models are
    supported in this release.
3. **Pick a provider by where your credentials live.** They stay with
   `fc-runner`, never in the manifest or the [sandbox](../reference/glossary.md#sandbox).

    | Provider | Credential | Page |
    |---|---|---|
    | `anthropic` | API key | [Anthropic](verify-with-anthropic.md) |
    | `openai` | API key | [OpenAI](verify-with-openai.md) |
    | `openrouter` | API key | [OpenRouter](verify-with-openrouter.md) |
    | `zai` | API key | [Z.ai](verify-with-zai.md) |
    | `bedrock` | keyless (OIDC) | [Bedrock](verify-with-bedrock-oidc.md) |
    | `vertex` | keyless (WIF) | [Vertex](verify-with-vertex-wif.md) |
    | `azure` | keyless or key | [Azure](verify-with-azure.md) |
    | `ollama` | none | [Run models locally](run-models-locally.md) |
    | `openai-compatible` | optional key | [Custom endpoint](use-a-custom-openai-compatible-endpoint.md) |

4. **Weigh what a browser agent needs.** The model reads page structure and
   follows a plan over many tool calls inside `budget.max_turns`. The rules,
   not the model, decide each [verdict](../reference/glossary.md#verdict),
   and they never move a result towards `verified`. So a weak model shows up
   as unverified criteria or false failures, not as a false pass.
5. **Decide where your data may go.** Everything sent to a model is
   [redacted](../reference/glossary.md#redaction) first. If nothing may leave
   your machine, use a local model. See
   [Data and privacy](../explanation/data-and-privacy.md).
6. **Write the block.** Spell the model name as the provider spells it. This
   sketch comes from `examples/manifests/nextjs-postgres.feature-complete.yml`:

    ```yaml
    model:
      provider: anthropic
      model: claude-sonnet-5-5
      triage_model: claude-haiku-5-5
    ```

7. **Try candidates on your own changes.** `fcx criteria` runs only the intent
   stage, so it is a cheap first look. Then run `fcx verify --model <name>` on
   the same change for each candidate and compare the reports.
   TODO(later): show a worked comparison from the first benchmark run.
8. **Do not wait for a league table.** There are no measured results for
   feature-complete yet. TODO(later): publish benchmarks on a fixed set of
   seeded changes, with the method, before ranking any model.

## Check It Worked

- The last line of `report.md` names the model, for example
  `Model: claude-sonnet-5-5`. Posted output names the model, never a cost.
- `run-result.json` names the provider and both models in its `model` object.
- In CI, a fork pull request gets no model credentials. It ends
  `not_runnable` with reason `no_model_credentials`.

## Related

- [ADR 0011: model access](../decisions/0011-model-access.md)
- [Set budgets and triggers](set-budgets-and-triggers.md)
- [Trust and cost](../explanation/trust-and-cost.md)
- [Verdict rules](../reference/verdict-rules.md)
