---
description: Verify Gitea pull requests and post a sticky comment and commit status, with the verify and post work kept apart.
---

# Verify on Gitea

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This page is for a maintainer of a repo on a Gitea instance. At
the end each pull request you choose gets a sticky comment with the
[verdict](../reference/glossary.md#verdict) and a commit status. Gitea
posting is planned for Phase 3. The gateway is a port of lgtmaybe's Gitea
gateway ([ADR 0002](../decisions/0002-reuse-lgtmaybe-by-porting.md)).

## Before You Start

- A [manifest](../reference/glossary.md#manifest) merged to the default
  branch. See [Write a manifest](write-a-manifest.md).
- A Gitea Actions runner that can start Linux containers.
- A model credential. See [Choose a model](choose-a-model.md).

## Steps

1. **Know what Gitea gets.** Gitea has no upload API that feature-complete
   uses, so photos and videos are not shown inline. The comment links to the
   full report in the CI artifact instead. The summary table is plain text,
   so the verdict reads correctly with no media at all
   ([ADR 0008](../decisions/0008-evidence-stores.md)).

2. **Keep verify and post apart.** The rule from
   [ADR 0003](../decisions/0003-fork-safety-inverts-lgtmaybe.md) holds on
   every [forge](../reference/glossary.md#forge). The job that runs pull
   request code holds no write token. The job that posts never runs pull
   request code, and checks the artifact before it trusts it.
   TODO(phase-3): how that split maps onto Gitea Actions events.

3. **Create a token for the post job.** TODO(phase-3): the account to use,
   the token scopes the gateway needs, and the secret name.

4. **Add the model key.** Store it as a secret that only the verify job
   reads. TODO(phase-3): how to keep it from the post job on Gitea.

5. **Add the workflows.** TODO(phase-3): the example workflow files, where
   to copy them, and the `fcx` entrypoint each one calls.

6. **Choose when it runs.** Runs start on a label, a path trigger or
   `/fc verify`. See [Set budgets and triggers](set-budgets-and-triggers.md).
   Slash commands act only on new comments from users with write access,
   checked through the Gitea API, and fail closed.

## Check It Worked

- A labelled pull request gets one sticky summary comment.
- A second run at the same head SHA edits that comment in place.
- The pull request shows a feature-complete commit status.
- The comment links to the artifact, and no upload is attempted.
- TODO(phase-3): a screenshot of the comment on Gitea.

## Related

- [Use as a GitHub Action](use-as-github-action.md)
- [Verify on GitLab](verify-on-gitlab.md)
- [Read a report](read-a-report.md)
- [Security model](../explanation/security-model.md)
