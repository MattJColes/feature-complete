---
description: Run feature-complete with Claude or Gemini on Google Vertex AI with no service account key, using Workload Identity Federation in CI.
---

# Verify with Vertex (WIF)

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal:** your team reaches models through Google Vertex AI and stores no
service account key in CI. At the end, the verify job swaps its OIDC token
for a short-lived Google token through
[WIF](../reference/glossary.md#wif), and `fc-runner` calls Vertex with it.
Locally, your Application Default Credentials (ADC) work.

## Before You Start

- `fcx` and `fc-runner` installed, and a
  [manifest](../reference/glossary.md#manifest) that boots your app. See
  [Write a manifest](write-a-manifest.md).
- A Google Cloud project with the Vertex AI API enabled.
- For Claude on Vertex, the model enabled in Model Garden for your region.

## Steps

1. **Create a workload identity pool and provider.** Add a provider for your
   CI's OIDC issuer. GitHub's is `token.actions.githubusercontent.com`. For
   GitLab, request an ID token with the audience
   `https://feature-complete.coles.codes`, as
   [`examples/gitlab/.gitlab-ci.yml`](https://github.com/MattJColes/feature-complete/blob/main/examples/gitlab/.gitlab-ci.yml)
   shows.
2. **Create a service account with the least it needs.** Grant it permission
   to call Vertex models (`roles/aiplatform.user` or narrower). Let only
   identities from your repository impersonate it.
3. **Set the provider and model in the manifest.** Use the model ID Vertex
   lists.

    ```yaml
    model:
      provider: vertex
      model: <Vertex model ID>
    ```

    Claude models go through `anthropic-sdk-go`; Gemini models go through
    Google's `genai` SDK. Both use ADC and accept an `external_account`
    credential ([ADR 0011](../decisions/0011-model-access.md)).
    TODO(later): list the Claude and Gemini IDs that pass the adapter
    fixtures, and say how the project and region are set.

4. **Grant the verify job an OIDC token.** Add `id-token: write` to the verify
   job only, as
   [`examples/github/verify.yml`](https://github.com/MattJColes/feature-complete/blob/main/examples/github/verify.yml)
   does. The post job does not need it.
5. **Pass the pool and service account to `fcx`.** In CI, `fcx` mints the
   Google credential with a port of lgtmaybe's federation code. It passes it
   to `fc-runner` as environment variables. TODO(phase-2): name the Action
   inputs for the WIF provider and service account.
6. **Run locally with ADC.** Sign in with
   `gcloud auth application-default login`, then run `fcx criteria` and
   `fcx verify`. TODO(phase-2): say how ADC reaches `fc-runner` through the
   launch allowlist.
7. **Plan for fork pull requests.** GitHub gives a fork's run no OIDC token,
   so it ends `not_runnable` with reason `no_model_credentials`.

## Check It Worked

- Your repository secrets hold no service account JSON key.
- `report.md` ends with a `Model:` line naming your Vertex model.
- `run-result.json` has `"provider": "vertex"` in its `model` object.

## Related

- [Choose a model](choose-a-model.md)
- [Verify with Anthropic](verify-with-anthropic.md)
- [Store evidence in GCS](store-evidence-in-gcs.md), which can use the same
  pool
- [Security model](../explanation/security-model.md)
- [ADR 0003: fork safety](../decisions/0003-fork-safety-inverts-lgtmaybe.md)
