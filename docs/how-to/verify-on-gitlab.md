---
description: Verify GitLab merge requests with a verify stage that holds no write token and a post stage that never runs merge request code.
---

# Verify on GitLab

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This page is for a maintainer of a GitLab project. At the end each
labelled merge request gets a sticky note with the
[verdict](../reference/glossary.md#verdict), photos and video previews shown
inline, and a `feature-complete` commit status. GitLab support is planned
for Phase 3.

## Before You Start

- A [manifest](../reference/glossary.md#manifest) merged to the default
  branch. See [Write a manifest](write-a-manifest.md).
- A GitLab runner that can start containers: one set up for
  Docker-in-Docker, or a shell runner with Docker and gVisor.
- Maintainer rights on the project, to create a project access token and CI
  variables.

## Steps

1. **Understand the two stages.** GitLab has no `workflow_run`, so verify
   and post are two stages of one merge request pipeline
   ([ADR 0003](../decisions/0003-fork-safety-inverts-lgtmaybe.md)). The
   verify job runs the change and gets no write token. The post job holds
   the token, checks out nothing (`GIT_STRATEGY: none`) and uses only the
   verify job's artifact.

2. **Create a project access token.** Give it the `api` scope and the
   Developer role. `CI_JOB_TOKEN` cannot post notes or upload files, so the
   post job needs this token. Save it as the CI variable `FC_GITLAB_TOKEN`:
   masked, with environment scope `fc-post`, so only the post job sees it.

3. **Add the model key.** Save it, such as `ANTHROPIC_API_KEY`, as a masked
   variable with environment scope `fc-verify`. Only the verify job sees it.
   For keyless Vertex or AWS models, use the commented `id_tokens` block in
   the template instead.

4. **Add the pipeline.** Copy
   [`examples/gitlab/.gitlab-ci.yml`](https://github.com/MattJColes/feature-complete/blob/main/examples/gitlab/.gitlab-ci.yml)
   into your `.gitlab-ci.yml`. The verify job fetches the target branch and
   runs `fcx gitlab-ci verify`, which reads the manifest from it with
   `git show`. The post job runs `fcx gitlab-ci post`. TODO(phase-3): the
   `include:` line for the published template and its version tag.

5. **Protect the pipeline file.** A merge request pipeline runs the CI file
   from the merge request's own branch. Anyone who can push a branch can
   change these jobs. If not everyone who can push is trusted with the
   secrets, keep the file in a separate configuration project, or mark both
   variables Protected.

6. **Choose when it runs.** The template runs on merge requests with the
   `verify` label. See [Set budgets and triggers](set-budgets-and-triggers.md).
   TODO(phase-3): how path triggers and `/fc verify` work on GitLab.

7. **Decide on forks.** Merge requests from forks run in the fork, with the
   fork's variables, so they end `not_runnable` with no model credentials.
   GitLab's "Run pipelines in the parent project" is the opt-in, with
   GitLab's own warning. See
   [Harden runners for public repos](harden-runners-for-public-repos.md).

## Check It Worked

- A merge request with the `verify` label runs `fc-verify`, then `fc-post`.
- The note shows GIF previews inline from `/uploads/` links.
- The pipeline has a `feature-complete` commit status.
- On a private project, only members can open the uploads. GitLab uploads
  are the default [evidence store](../reference/glossary.md#evidence-store)
  on GitLab.
- TODO(phase-3): a screenshot of the note.

## Related

- [Use as a GitHub Action](use-as-github-action.md)
- [ADR 0008: Evidence stores](../decisions/0008-evidence-stores.md)
- [Verify with Vertex WIF](verify-with-vertex-wif.md)
- [Security model](../explanation/security-model.md)
