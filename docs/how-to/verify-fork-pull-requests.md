---
description: Let a writer opt a fork pull request into a sandboxed GitHub Actions run with gVisor.
---

# Verify Fork Pull Requests

A fork pull request gets no model key on the normal verify route. A
writer can ask the default branch to run a specific commit after review.

## Install the Workflows

Follow [Verify Pull Requests in GitHub Actions](verify-pull-requests-in-github-actions.md).
Also copy [comment.yml](https://github.com/MattJColes/feature-complete/blob/main/examples/github/comment.yml)
to `.github/workflows/fc-comment.yml`. Pin all three uses of the Action
to the same published commit. Keep the file name `fc-verify.yml` and
its run name. The post job uses that name to identify a dispatched run.

Give only the comment job permission to dispatch workflows. It reads the
comment, checks the author's current access and replies on the pull
request. It has no checkout, Docker socket or model key.

## Ask for a Run

Review the changes first. Then add a new comment containing only:

```text
/fc verify
```

Editing an old comment has no effect. The command needs write access.
If GitHub cannot confirm that access, the job dispatches nothing.
A successful reply names the commit. The job runs even without a label
or matching path and bypasses the initial change filter.

Only `/fc verify` starts a run. The GitHub comment handler checks the
format of a writer's `/fc criteria` list on an open pull request. It
cannot yet reuse earlier evidence, so it leaves the previous report
unchanged. It never treats a correction as approval to run a fork.

If the head moves before checkout, review the new commit and comment
again. If the job reports `sandbox_unavailable`, check that Docker lists
`runsc`. See [Harden Runners for Public Repos](harden-runners-for-public-repos.md).
