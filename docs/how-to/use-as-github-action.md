---
description: Add feature-complete to a GitHub repo as two workflows, a verify job with no write token and a post job that trusts nothing it receives.
---

# Use as a GitHub Action

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This page is for a maintainer who wants pull requests verified in
GitHub Actions. At the end the repo has two workflows. `fc-verify` runs the
pull request in the [sandbox](../reference/glossary.md#sandbox) and uploads
the result. `fc-post` checks that result and posts a
[verdict](../reference/glossary.md#verdict), a summary comment and a check
run. GitHub posting is planned for Phase 2.

## Before You Start

- A [manifest](../reference/glossary.md#manifest) merged to the default
  branch. See [Write a manifest](write-a-manifest.md).
- A model credential: an API key as a repo secret, or a keyless cloud model.
  See [Choose a model](choose-a-model.md).
- A runner that can start Linux containers. `ubuntu-latest` can.

## Steps

1. **Understand why there are two jobs.** feature-complete must run pull
   request code. Running it on `pull_request_target` would put that code
   next to a write token and secrets, the "pwn request" pattern. So the work
   is split ([ADR 0003](../decisions/0003-fork-safety-inverts-lgtmaybe.md)):

    | Job | Trigger | Holds | Does |
    |---|---|---|---|
    | verify | `pull_request` | `contents: read`, a model credential | runs the change, uploads one artifact, posts nothing |
    | post | `workflow_run` | write token, store credentials | validates the artifact, re-runs the rules, re-renders, posts |

    The post job never checks out pull request code. It treats every byte
    of the artifact as hostile: it checks the schemas, SHA-256 sums, sizes,
    content types and paths before it trusts anything.

2. **Add the model secret.** Add your key, such as `ANTHROPIC_API_KEY`, as a
   repo secret. Only the verify job reads it. For Bedrock, Vertex or Azure
   with no key, the verify job also needs `id-token: write`.

3. **Add the verify workflow.** Copy
   [`examples/github/verify.yml`](https://github.com/MattJColes/feature-complete/blob/main/examples/github/verify.yml)
   to `.github/workflows/fc-verify.yml`. It checks out the base into `base/`
   for the manifest and
   [Feature Map](../reference/glossary.md#feature-map), and the head into `head/` for the code
   under test. Neither checkout keeps credentials. It restores `.fc/state`
   from the cache so a crashed job resumes. Then it runs the Action with
   `command: verify` and uploads `fc-out/` as the `fc-result` artifact.

4. **Add the post workflow.** Copy
   [`examples/github/post.yml`](https://github.com/MattJColes/feature-complete/blob/main/examples/github/post.yml)
   to `.github/workflows/fc-post.yml`. It runs when `fc-verify` completes.
   It downloads the artifact by run ID and runs the Action with
   `command: post`. The run ID and head SHA come from the `workflow_run`
   event, never from the artifact. GitHub runs the default branch's copy of
   this file, so merge it before you expect a post.

5. **Pin the Action.** The examples use `MattJColes/feature-complete@v1`.
   Pin it to a commit SHA in production. TODO(phase-2): the Action's full
   input table.

6. **Choose when it runs.** The example runs on pull requests with the
   `verify` label. Path triggers come from the base branch's manifest and
   are checked by `fcx`. See
   [Set budgets and triggers](set-budgets-and-triggers.md).

7. **Choose where evidence lives.** Private repos default to the artifact
   only: no inline media, a link to the workflow artifact. Public repos can
   use the branch store. See
   [Store evidence on a branch](store-evidence-on-a-branch.md) and
   [ADR 0008](../decisions/0008-evidence-stores.md). TODO(phase-2): the
   manifest keys and post job permissions each store needs.

8. **Decide on fork pull requests.** GitHub gives a fork's run no secrets and
   no OIDC token, so it ends `not_runnable` with reason
   `no_model_credentials`. A maintainer can opt one in with `/fc verify`.
   See [Harden runners for public repos](harden-runners-for-public-repos.md).

## Check It Worked

- Add the `verify` label to a pull request. `fc-verify` runs and uploads
  `fc-result`.
- `fc-post` runs after it, from the default branch.
- The pull request shows one summary comment and a feature-complete check
  run. A second run at the same head SHA edits them in place.
- TODO(phase-2): a screenshot of the check run and the summary comment.

## Related

- [Post as a GitHub App](post-as-a-github-app.md)
- [Security model](../explanation/security-model.md)
- [Report format](../reference/report-format.md)
- [Exit codes](../reference/exit-codes.md)
