---
description: Run feature-complete with a model deployed on Azure, keyless through Entra workload identity in CI, or with an API key.
---

# Verify with Azure

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal:** your team runs models on Azure and would rather store no Azure key
in CI. At the end, the verify job swaps its OIDC token for an Entra token,
and `fc-runner` calls your Azure deployment with it. A key-based route is
there if you need it.

## Before You Start

- `fcx` and `fc-runner` installed, and a
  [manifest](../reference/glossary.md#manifest) that boots your app. See
  [Write a manifest](write-a-manifest.md).
- An Azure resource with a model deployed that supports tool calling.
- Rights to register an Entra app or a user-assigned managed identity.

## Steps

1. **Register an identity and trust your CI.** Add a federated credential to
   an Entra app or managed identity. For GitHub, the issuer is
   `https://token.actions.githubusercontent.com`. Scope the subject to your
   repository.
2. **Grant it the least role that can call models.** On the Azure resource,
   give the identity a role that can call deployments but not manage the
   resource, such as Cognitive Services OpenAI User.
3. **Set the provider, deployment and endpoint in the manifest.** For Azure,
   `model.model` is your deployment name. `model.api_base` is the resource
   endpoint. Neither is a secret.

    ```yaml
    model:
      provider: azure
      model: <deployment name>
      api_base: https://<resource>.openai.azure.com
    ```

    `fc-runner` uses `openai-go` with `azure.WithEndpoint` and a token
    credential from `azidentity`'s `DefaultAzureCredential`
    ([ADR 0011](../decisions/0011-model-access.md)). TODO(later): say
    whether an API version must be set, and where.

4. **Grant the verify job an OIDC token.** Add `id-token: write` to the verify
   job only, as
   [`examples/github/verify.yml`](https://github.com/MattJColes/feature-complete/blob/main/examples/github/verify.yml)
   does.
5. **Let the Action write the federated token file.** It is not confirmed that
   `azure/login` leaves credentials `DefaultAzureCredential` can use. The
   default ([open question 13](../decisions/open-questions.md)) is that the
   composite Action writes a federated token file and sets
   `AZURE_FEDERATED_TOKEN_FILE`. TODO(phase-2): name the Action inputs for
   the client ID and tenant ID.
6. **Or use a key.** `openai-go` also accepts an API key through
   `azure.WithAPIKey`. lgtmaybe's credential chain, which `fc-runner` ports,
   reads `AZURE_API_KEY`. TODO(later): confirm the variable name the port
   reads.
7. **Run locally.** Sign in with `az login`, then run `fcx criteria` and
   `fcx verify`. TODO(phase-2): say how ambient Azure credentials reach
   `fc-runner` through the launch allowlist.
8. **Plan for fork pull requests.** GitHub gives a fork's run no OIDC token
   and no secrets, so it ends `not_runnable` with reason
   `no_model_credentials`.

## Check It Worked

- `report.md` ends with a `Model:` line naming your deployment.
- `run-result.json` has `"provider": "azure"` in its `model` object.
- A missing endpoint or credential stops the run with a message that names
  what to set.

## Related

- [Choose a model](choose-a-model.md)
- [Verify with OpenAI](verify-with-openai.md)
- [Store evidence in Azure Blob](store-evidence-in-azure-blob.md)
- [Open questions](../decisions/open-questions.md)
- [ADR 0011: model access](../decisions/0011-model-access.md)
