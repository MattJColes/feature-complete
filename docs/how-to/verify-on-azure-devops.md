---
description: Verify Azure DevOps Repos pull requests from Azure Pipelines and post a sticky comment and status, with verify and post kept apart.
---

# Verify on Azure DevOps

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This page is for a maintainer of an Azure DevOps Repos project.
At the end each pull request you choose gets a sticky comment thread with
the [verdict](../reference/glossary.md#verdict) and a status where Azure
DevOps supports one. Azure DevOps posting is planned for Phase 3. The
gateway is a port of lgtmaybe's Azure DevOps gateway, which reads pull
request context, posts threads and falls back between tokens
([ADR 0002](../decisions/0002-reuse-lgtmaybe-by-porting.md)).

## Before You Start

- A [manifest](../reference/glossary.md#manifest) merged to the default
  branch. See [Write a manifest](write-a-manifest.md).
- An Azure Pipelines agent that can start Linux containers.
- A model credential. Azure OpenAI can run keyless with workload identity.
  See [Verify with Azure OpenAI](verify-with-azure.md).

## Steps

1. **Know what Azure DevOps gets.** Inline media is out of scope for Azure
   DevOps in v1. The comment links to the full report in the pipeline
   artifact. The summary table is plain text, so the verdict reads correctly
   with no media ([ADR 0008](../decisions/0008-evidence-stores.md)).

2. **Keep verify and post apart.** The job that runs pull request code holds
   no write token. The job that posts never runs pull request code, and
   checks the artifact before it trusts it
   ([ADR 0003](../decisions/0003-fork-safety-inverts-lgtmaybe.md)).
   TODO(phase-3): how that split maps onto Azure Pipelines stages.

3. **Protect the pipeline definition.** A pull request build runs the YAML
   from the pull request itself. So a job that holds a secret must not be
   defined only in the repo being verified. TODO(phase-3): the protected
   template layout feature-complete recommends.

4. **Give the post job a token.** TODO(phase-3): which identity posts, and
   the least permission it needs on the repo.

5. **Add the model key.** Store it where only the verify job can read it.
   TODO(phase-3): the variable group and check that enforce this.

6. **Add the pipeline.** TODO(phase-3): the example pipeline files and the
   `fcx` entrypoint each stage calls.

## Check It Worked

- A pull request you mark for verification gets one sticky comment thread.
- A second run at the same head SHA edits that thread in place.
- The comment links to the pipeline artifact.
- TODO(phase-3): a screenshot of the thread on Azure DevOps.

## Related

- [Use as a GitHub Action](use-as-github-action.md)
- [Verify on GitLab](verify-on-gitlab.md)
- [Verify with Azure OpenAI](verify-with-azure.md)
- [Security model](../explanation/security-model.md)
