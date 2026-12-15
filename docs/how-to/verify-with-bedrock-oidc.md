---
description: Run feature-complete with Claude on AWS Bedrock with no stored AWS keys, using GitHub or GitLab OIDC in CI and your own AWS sign-in locally.
---

# Verify with Bedrock (OIDC)

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal:** your team reaches Claude through AWS Bedrock and stores no AWS keys
in CI. At the end, the verify job swaps its
[OIDC](../reference/glossary.md#oidc) token for short-lived AWS credentials,
and `fc-runner` calls Bedrock with them. Locally, your normal AWS sign-in
works.

## Before You Start

- `fcx` and `fc-runner` installed, and a
  [manifest](../reference/glossary.md#manifest) that boots your app. See
  [Write a manifest](write-a-manifest.md).
- An AWS account where you can create an
  [IAM](../reference/glossary.md#iam) role and an OIDC identity provider.
- The Claude models you want enabled for your region in the Bedrock console.

## Steps

1. **Create the OIDC identity provider.** In IAM, add a provider for
   `token.actions.githubusercontent.com` (GitHub). GitLab uses its own issuer
   and the audience `https://feature-complete.coles.codes`, as
   [`examples/gitlab/.gitlab-ci.yml`](https://github.com/MattJColes/feature-complete/blob/main/examples/gitlab/.gitlab-ci.yml)
   shows.
2. **Create a role that only the verify job can assume.** Scope the trust
   policy to your repository. Grant `bedrock:InvokeModel` on the models you
   use. Inference profile IDs need both the `inference-profile/*` and the
   `foundation-model/*` resource ARNs. TODO(phase-2): confirm whether the
   runner also needs the streaming permission.
3. **Set the provider and model in the manifest.** Use the inference profile
   ID Bedrock lists for your region. This sketch comes from
   `examples/manifests/fastapi-postgres-redis.feature-complete.yml`:

    ```yaml
    model:
      provider: bedrock
      model: us.anthropic.claude-sonnet-5-5-v1:0
    ```

    The MVP calls Bedrock through `anthropic-sdk-go`, so it serves Claude
    models only. Other Bedrock models need a fourth adapter that is not in the
    MVP ([ADR 0011](../decisions/0011-model-access.md)).

4. **Grant the verify job an OIDC token.** Add `id-token: write` to the verify
   job only, as
   [`examples/github/verify.yml`](https://github.com/MattJColes/feature-complete/blob/main/examples/github/verify.yml)
   does. The post job does not need it.
5. **Pass the role to `fcx`.** In CI, `fcx` mints the AWS credentials with a
   port of lgtmaybe's federation code. It passes them to `fc-runner` as
   environment variables. TODO(phase-2): name the Action inputs for the role
   ARN and region. TODO(phase-2): say whether a separate
   `configure-aws-credentials` step is needed. ADR 0011 leaves that open.
6. **Run locally with your own sign-in.** The Bedrock adapter loads the
   standard AWS credential chain, so a profile or SSO sign-in works.
   TODO(phase-2): say how ambient AWS credentials reach `fc-runner` through
   the launch allowlist, which drops static AWS keys.
7. **Plan for fork pull requests.** GitHub gives a fork's run no OIDC token,
   so it ends `not_runnable` with reason `no_model_credentials`.

## Check It Worked

- Your repository secrets hold no AWS access key.
- `report.md` ends with a `Model:` line naming your inference profile ID.
- `run-result.json` has `"provider": "bedrock"` in its `model` object.
- A Bedrock error such as an invalid model identifier usually means the ID does
  not match your region, or the model is not enabled there.

## Related

- [Choose a model](choose-a-model.md)
- [Verify with Anthropic](verify-with-anthropic.md)
- [Store evidence in S3 or R2](store-evidence-in-s3-or-r2.md), which can use
  the same keyless approach
- [Security model](../explanation/security-model.md)
- [ADR 0003: fork safety](../decisions/0003-fork-safety-inverts-lgtmaybe.md)
