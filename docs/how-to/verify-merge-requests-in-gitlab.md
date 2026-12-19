---
description: Run a GitLab merge request in a sandbox and post a checked report from a separate job.
---

# Verify Merge Requests in GitLab

Use two jobs for a merge request in the same project. The first runs
the app in a [sandbox](../reference/glossary.md#sandbox). The second
checks the [evidence](../reference/glossary.md#evidence) and posts a note.
Forks and merged results pipelines are out of scope.

## Set up the jobs

1. Copy the [pipeline template](https://github.com/MattJColes/feature-complete/blob/main/examples/gitlab/.gitlab-ci.yml)
   to a separate project that only maintainers can change. Set it as
   your project's CI configuration. Keep the whole pipeline there.
   A merge request must never supply the jobs or scripts.
2. Set `FC_IMAGE` to a trusted Linux image pinned by digest. It needs
   Git, `fcx gitlab-ci` and the matching `fc-runner`. Set
   `FC_GITLAB_SERVER` to your GitLab origin, such as `https://gitlab.com`.
3. Give the `fc-sandbox` runner Docker access. Use a separate `fc-post`
   runner with no Docker access. Use a fresh machine for each job.
4. Set two masked project tokens named `FC_GITLAB_TOKEN`. Scope the
   read-only token to the `fc-verify` environment with `read_api`.
   Give the `fc-post` token the Developer role and `api` scope.
   Keep the model key in `fc-verify` only.

## Run a check

Commit the [manifest](../reference/glossary.md#manifest) on the target
branch first. By default, GitLab stores photos and previews as project
uploads. Anyone with an upload link may see the image. For private
media, set `evidence.store.kind` to `artifact` before you run the job.

Add the `verify` label and start a merge request pipeline. The verify
job saves the result. The post job starts with an empty folder and
checks the project, commit and files before it writes to GitLab.
Look for the note and the `feature-complete` commit status. If the
head changed, run a new pipeline on the latest commit.
