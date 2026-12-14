---
description: Host a public GitHub repo's evidence on an orphan fc-evidence branch, so photos and previews show inline with no cloud bucket.
---

# Store Evidence on a Branch

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal:** your repo is public on GitHub, and you want photos and video
previews inline in the posted comment without running a bucket. At the end,
the post job pushes each run's evidence to an orphan `fc-evidence` branch,
and the comment links to those files.

## Before You Start

- A **public** GitHub repo. The branch store is refused on a private repo,
  because a raw file link there needs a token.
- A working verify and post job. See
  [Use as a GitHub Action](use-as-github-action.md).

## Steps

1. **Understand who can open the evidence.** Access is `public`: anyone can
   browse the branch and open every run's files. That matches a public repo,
   where the pull request is public too. The screens show seeded test data
   only, never customer data. See
   [Data and privacy](../explanation/data-and-privacy.md).
2. **Give the post job, and only the post job, write access.** The post job
   needs `contents: write` on its `GITHUB_TOKEN` to push the branch. The
   verify job stays at `contents: read`, as in
   [`examples/github/verify.yml`](https://github.com/MattJColes/feature-complete/blob/main/examples/github/verify.yml).

    ```yaml
    permissions:
      actions: read
      contents: write   # push the fc-evidence branch
      pull-requests: write
      checks: write
      issues: write
    ```

    Start from
    [`examples/github/post.yml`](https://github.com/MattJColes/feature-complete/blob/main/examples/github/post.yml),
    which has `contents: read`, and change that one line.

3. **Add the store to the manifest.**

    ```yaml
    evidence:
      store:
        kind: branch
        ttl_days: 30
    ```

    TODO(phase-2): say whether the branch name can be changed.

4. **Let the post job create the branch.** It is an orphan branch with one
   folder per run, so it shares no history with your code.
   TODO(phase-2): confirm the post job creates it on the first run.
5. **Protect it from people, not from the post job.** Consider a branch rule
   so only the workflow can push to `fc-evidence`. TODO(phase-2): give a
   tested rule that still lets `GITHUB_TOKEN` push.
6. **Know how old runs go.** In the same push that adds a run, the post job
   removes run folders older than `ttl_days` (30 by default, a default to
   tune). TODO(phase-2): say whether removed files stay reachable in the
   branch's history, and how to purge them if they must go.

## Check It Worked

- The posted comment shows photos and the GIF preview inline.
- The `fc-evidence` branch holds one folder for the run.
- Each image has alt text naming the
  [criterion](../reference/glossary.md#criterion) and the shot, and the
  comment ends with a link to the full bundle in the workflow artifact.

## Related

- [Evidence store](../reference/glossary.md#evidence-store) in the glossary
- [Store evidence in S3 or R2](store-evidence-in-s3-or-r2.md), for private
  repos
- [ADR 0008: evidence stores](../decisions/0008-evidence-stores.md)
- [Report format: size caps](../reference/report-format.md#size-caps)
- [Harden runners for public repos](harden-runners-for-public-repos.md)
