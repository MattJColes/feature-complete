---
description: Run feature-complete with a Z.ai GLM model through the zai provider, with the key held by fc-runner only, locally and in CI.
---

# Verify with Z.ai

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal:** you want a GLM model from [Z.ai](https://z.ai/) to drive your runs.
At the end, `fcx verify` works on your machine with the Z.ai key in your shell,
and your CI verify job gets that key as its only secret.

## Before You Start

- `fcx` and `fc-runner` installed. See [Install the CLI](install-the-cli.md).
- A [manifest](../reference/glossary.md#manifest) that boots your app. See
  [Write a manifest](write-a-manifest.md).
- An API key from the Z.ai developer console. See the
  [Z.ai API docs](https://docs.z.ai/).

## Steps

1. **Pick a GLM model that supports tool calling.** The agent loop works
   through tools, and every reply must match a JSON schema. TODO(later): name
   a GLM model that has passed a recorded fixture run.
2. **Set the provider and model in the manifest.** Use the model name as
   Z.ai spells it.

    ```yaml
    model:
      provider: zai
      model: <GLM model name>
    ```

    `fc-runner` reaches Z.ai through the `openai-go` SDK with Z.ai's base URL
    set ([ADR 0011](../decisions/0011-model-access.md)). The manifest
    reference lists `model.api_base` for `azure`, `ollama` and
    `openai-compatible` only. TODO(later): say how to reach Z.ai's other
    regional or plan endpoints, if the provider supports them.

3. **Put the key in your environment, never in a file.** The manifest has no
   key field, and `fcx config set` refuses any key or token with exit code 3.
   lgtmaybe's credential chain, which `fc-runner` ports, reads `ZAI_API_KEY`.
   TODO(later): confirm the variable name the port reads.

    ```bash
    export ZAI_API_KEY=...
    ```

4. **Know where the key goes.** `fcx` passes model credentials to `fc-runner`
   through an allowlisted environment. The
   [sandbox](../reference/glossary.md#sandbox) never sees the key.
5. **Try the intent stage, then a full run.** `fcx criteria` prints the
   [criteria](../reference/glossary.md#criterion) without booting anything.
   Then run `fcx verify`.
6. **Add the key to CI.** Pass it to the verify step only, as in
   [`examples/github/verify.yml`](https://github.com/MattJColes/feature-complete/blob/main/examples/github/verify.yml),
   with `ZAI_API_KEY` in place of `ANTHROPIC_API_KEY`. The post job never
   gets it. TODO(phase-2): confirm the composite Action's inputs.
7. **Plan for fork pull requests.** A fork's run gets no secrets, so it ends
   `not_runnable` with reason `no_model_credentials`.

## Check It Worked

- `report.md` ends with a `Model:` line naming your GLM model.
- `run-result.json` has `"provider": "zai"` in its `model` object.

## Related

- [Choose a model](choose-a-model.md)
- [Verify with OpenRouter](verify-with-openrouter.md), which also lists GLM
  models
- [Use a custom OpenAI-compatible endpoint](use-a-custom-openai-compatible-endpoint.md)
- [Data and privacy](../explanation/data-and-privacy.md)
- [Use as a GitHub Action](use-as-github-action.md)
