---
description: Run feature-complete with Claude through the Anthropic API, with the key held by fc-runner only, locally and in CI.
---

# Verify with Anthropic

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal:** you have an Anthropic API key and want Claude to drive your runs.
At the end, `fcx verify` works on your machine with the key in your shell, and
your CI verify job gets the key as its only secret.

## Before You Start

- `fcx` and `fc-runner` installed. See [Install the CLI](install-the-cli.md).
- A [manifest](../reference/glossary.md#manifest) that boots your app. See
  [Write a manifest](write-a-manifest.md) and
  [Check your setup with fcx doctor](check-your-setup-with-fcx-doctor.md).
- An API key from the [Anthropic Console](https://console.anthropic.com/).

## Steps

1. **Set the provider and model in the manifest.** Model names are spelt as
   Anthropic spells them. This sketch comes from
   `examples/manifests/nextjs-postgres.feature-complete.yml`:

    ```yaml
    model:
      provider: anthropic
      model: claude-sonnet-5-5
      triage_model: claude-haiku-5-5
    ```

    The triage model is optional. Your key needs access to both models.

2. **Put the key in your environment, never in a file.** The manifest has no
   key field, and `fcx config set` refuses any key or token with exit code 3.

    ```bash
    export ANTHROPIC_API_KEY=...
    ```

    `fcx` starts `fc-runner` with an allowlisted environment. The model key
    passes through; code host tokens do not. The
    [sandbox](../reference/glossary.md#sandbox) never sees the key.

3. **Try the intent stage first.** `fcx criteria` prints the
   [criteria](../reference/glossary.md#criterion) for your branch without
   booting anything. Then run `fcx verify` for the whole pipeline. If the key
   is missing, `fc-runner` stops before any model call with:

    ```text
    anthropic needs an API key: set ANTHROPIC_API_KEY
    ```

    If Anthropic rejects the key, the run stops with an error that starts
    `anthropic rejected the credential (HTTP 401): check ANTHROPIC_API_KEY`.
    The key itself is never printed. `ANTHROPIC_BASE_URL`, if set, sends the
    calls to that address instead, such as a gateway your company runs.
4. **Add the key to CI.** On GitHub, add a repository secret named
   `ANTHROPIC_API_KEY` and pass it to the verify step only, as
   [`examples/github/verify.yml`](https://github.com/MattJColes/feature-complete/blob/main/examples/github/verify.yml)
   does:

    ```yaml
    - name: Verify
      uses: MattJColes/feature-complete@v1
      with:
        command: verify
      env:
        ANTHROPIC_API_KEY: ${{ secrets.ANTHROPIC_API_KEY }}
    ```

    The post job never gets the key. TODO(phase-2): confirm the composite
    Action's inputs once it exists. On GitLab, add a masked variable scoped to
    the `fc-verify` environment, as
    [`examples/gitlab/.gitlab-ci.yml`](https://github.com/MattJColes/feature-complete/blob/main/examples/gitlab/.gitlab-ci.yml)
    describes.

5. **Plan for fork pull requests.** GitHub gives a fork's run no secrets, so
   it ends `not_runnable` with reason `no_model_credentials`. A maintainer can
   opt one in with `/fc verify`. TODO(phase-2): link the slash command steps.

## Check It Worked

- `report.md` ends with `Model: claude-sonnet-5-5` (or your model).
- `run-result.json` has `"provider": "anthropic"` in its `model` object.
- The run's [verdict](../reference/glossary.md#verdict) is not `not_runnable`
  with reason `no_model_credentials`.

## Related

- [Choose a model](choose-a-model.md)
- [Verify with Bedrock (OIDC)](verify-with-bedrock-oidc.md)
- [Verify with Vertex (WIF)](verify-with-vertex-wif.md)
- [Verify with OpenRouter](verify-with-openrouter.md)
- [Use as a GitHub Action](use-as-github-action.md)
