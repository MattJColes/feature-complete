---
description: Run feature-complete through OpenRouter, so one key reaches models from many providers, with the key held by fc-runner only.
---

# Verify with OpenRouter

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal:** you want one key that reaches models from several providers, so you
can try more than one. At the end, `fcx verify` runs through OpenRouter on your
machine, and your CI verify job gets the OpenRouter key as its only secret.

## Before You Start

- `fcx` and `fc-runner` installed. See [Install the CLI](install-the-cli.md).
- A [manifest](../reference/glossary.md#manifest) that boots your app. See
  [Write a manifest](write-a-manifest.md).
- An API key from [OpenRouter](https://openrouter.ai/).

## Steps

1. **Pick a model that supports tool calling.** The agent loop works through
   tools, so a model without tool support cannot drive a run. OpenRouter
   lists the parameters each model supports on its model page. See
   [Choose a model](choose-a-model.md) for what else matters.
2. **Set the provider and model in the manifest.** Use the model slug
   OpenRouter lists. This sketch comes from
   `examples/manifests/rails.feature-complete.yml`:

    ```yaml
    model:
      provider: openrouter
      model: anthropic/claude-sonnet-5.5
    ```

    `fc-runner` reaches OpenRouter through the `openai-go` SDK with
    OpenRouter's base URL set, so you do not set `model.api_base`
    ([ADR 0011](../decisions/0011-model-access.md)).

3. **Put the key in your environment, never in a file.** The manifest has no
   key field, and `fcx config set` refuses any key or token with exit code 3.
   `fc-runner` reads `OPENROUTER_API_KEY`, as lgtmaybe's credential chain
   does. A missing key stops the run before any model call with
   `openrouter needs an API key: set OPENROUTER_API_KEY`.

    ```bash
    export OPENROUTER_API_KEY=...
    ```

4. **Check what leaves your machine.** OpenRouter forwards each request to the
   model's own provider. Everything is
   [redacted](../reference/glossary.md#redaction) before it is sent. See
   [Data and privacy](../explanation/data-and-privacy.md) for what a request
   holds.
5. **Try the intent stage, then a full run.** `fcx criteria` prints the
   [criteria](../reference/glossary.md#criterion) without booting anything.
   `fcx verify --model <slug>` lets you try another slug without editing the
   manifest. The adapter is tested against a recorded OpenRouter exchange
   (`internal/runner/model/testdata/replay/openrouter`): one agent turn with
   a tool call, sent to `https://openrouter.ai/api/v1/chat/completions`
   with the key as a bearer token. A key OpenRouter rejects stops the run
   with `openrouter rejected the credential (HTTP 401): check
   OPENROUTER_API_KEY`.
6. **Add the key to CI.** Pass it to the verify step only, as in
   [`examples/github/verify.yml`](https://github.com/MattJColes/feature-complete/blob/main/examples/github/verify.yml),
   with `OPENROUTER_API_KEY` in place of `ANTHROPIC_API_KEY`. The post job
   never gets it. TODO(phase-2): confirm the composite Action's inputs.
7. **Plan for fork pull requests.** A fork's run gets no secrets, so it ends
   `not_runnable` with reason `no_model_credentials`.

## Check It Worked

- `report.md` ends with a `Model:` line naming your slug.
- `run-result.json` has `"provider": "openrouter"` in its `model` object.
- If many criteria end `unverified` with reason `model_unverified`, the model
  may be struggling with tools. Try another slug.

## Related

- [Choose a model](choose-a-model.md)
- [Verify with Anthropic](verify-with-anthropic.md)
- [Verify with OpenAI](verify-with-openai.md)
- [Set budgets and triggers](set-budgets-and-triggers.md)
- [Use as a GitHub Action](use-as-github-action.md)
