---
description: Run feature-complete with an OpenAI model through the OpenAI API, with the key held by fc-runner only, locally and in CI.
---

# Verify with OpenAI

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal:** you have an OpenAI API key and want an OpenAI model to drive your
runs. At the end, `fcx verify` works on your machine with the key in your
shell, and your CI verify job gets the key as its only secret.

## Before You Start

- `fcx` and `fc-runner` installed. See [Install the CLI](install-the-cli.md).
- A [manifest](../reference/glossary.md#manifest) that boots your app. See
  [Write a manifest](write-a-manifest.md).
- An API key from the [OpenAI platform](https://platform.openai.com/).
- A model that supports tool calling and JSON output. See
  [Choose a model](choose-a-model.md).

## Steps

1. **Set the provider and model in the manifest.** Use the model name as
   OpenAI spells it. The adapter's recorded fixtures use `gpt-5`; any model
   that supports tool calling and JSON schema output works the same way.

    ```yaml
    model:
      provider: openai
      model: gpt-5
      triage_model: gpt-5-mini
    ```

    `fc-runner` calls OpenAI through the official `openai-go` SDK, using
    chat completions with tools ([ADR 0011](../decisions/0011-model-access.md)).

2. **Put the key in your environment, never in a file.** The manifest has no
   key field, and `fcx config set` refuses any key or token with exit code 3.
   `fc-runner` reads `OPENAI_API_KEY`, as lgtmaybe's credential chain does.
   `OPENAI_BASE_URL`, if set, sends the calls to that address instead, unless
   the manifest sets `model.api_base`. A missing key stops the run before
   any model call with `openai needs an API key: set OPENAI_API_KEY`.

    ```bash
    export OPENAI_API_KEY=...
    ```

3. **Know where the key goes.** `fcx` passes model credentials to `fc-runner`
   through an allowlisted environment and drops everything else. The
   [sandbox](../reference/glossary.md#sandbox) never sees the key.
4. **Try the intent stage first.** `fcx criteria` prints the
   [criteria](../reference/glossary.md#criterion) for your branch without
   booting anything. Then run `fcx verify` for the whole pipeline.
5. **Add the key to CI.** On GitHub, add a repository secret and pass it to
   the verify step only. Follow the shape of
   [`examples/github/verify.yml`](https://github.com/MattJColes/feature-complete/blob/main/examples/github/verify.yml),
   with `OPENAI_API_KEY` in place of `ANTHROPIC_API_KEY`. The post job never
   gets it. TODO(phase-2): confirm the composite Action's inputs. On GitLab,
   scope the masked variable to the `fc-verify` environment.
6. **Plan for fork pull requests.** A fork's run gets no secrets, so it ends
   `not_runnable` with reason `no_model_credentials`.

## Check It Worked

- `report.md` ends with a `Model:` line naming your model.
- `run-result.json` has `"provider": "openai"` in its `model` object.
- A reply that fails its schema is retried once and then reported as an
  error, never parsed as prose. If you see that often, try another model.

## Related

- [Choose a model](choose-a-model.md)
- [Verify with Azure](verify-with-azure.md), for OpenAI models on Azure
- [Verify with OpenRouter](verify-with-openrouter.md)
- [Use a custom OpenAI-compatible endpoint](use-a-custom-openai-compatible-endpoint.md)
- [Use as a GitHub Action](use-as-github-action.md)
