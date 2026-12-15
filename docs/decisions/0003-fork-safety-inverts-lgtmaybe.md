---
description: Why feature-complete verifies on pull_request with no secrets and posts from a separate workflow_run job that treats the run's artifact as hostile.
---

# 0003: Fork Safety Inverts lgtmaybe's

- **Status:** accepted
- **Date:** 2026-12-14

## Context

lgtmaybe triggers on `pull_request_target`. That event runs the base
branch's workflow with secrets and a write token. lgtmaybe can accept that
because it never checks out or runs pull request code: the diff comes through
the API.

feature-complete must run the pull request's code. Running it in a
`pull_request_target` job is the "pwn request" pattern: the code would run
next to a write token and secrets.

## Decision

Split every CI integration into a verify job and a post job.

**Verify job.** Triggered by `pull_request` (GitHub) or a merge request
pipeline (GitLab).

- `permissions: contents: read` and nothing else, except `id-token: write`
  when a keyless model provider needs it.
- Checks out the base branch for the [manifest](../reference/glossary.md#manifest)
  and the [Feature Map](../reference/glossary.md#feature-map)
  ([0004](0004-manifest-and-feature-map-from-base.md)), and the pull request
  head for the code under test.
- Runs `fcx` in `verify` mode, which runs `fc-runner`.
- Uploads `run-result.json`, `report.*` and `evidence/` as one artifact.
- Posts nothing.

**Post job.** Triggered by `workflow_run` on the verify workflow's
`completed` event (GitHub). On GitLab it is a later stage in the same
pipeline, because GitLab has no `workflow_run` equivalent.

- Has the write token (`pull-requests: write`, `checks: write`) and any
  [evidence store](../reference/glossary.md#evidence-store) credentials.
- Never checks out pull request code. It downloads the artifact by run ID.
- Treats the artifact as untrusted input:
  1. Refuses an artifact over the run cap (see
     [evidence delivery](../reference/report-format.md#size-caps)).
  2. Validates `run-result.json` and `evidence.json` against their schemas.
  3. Checks every evidence file's SHA-256 and size against the index, and
     its type by content sniffing, not by name. Paths must stay inside
     `evidence/`.
  4. Re-runs the [verdict](../reference/glossary.md#verdict) rules itself
     ([0009](0009-verdict-rules.md)). A result that the rules would not reach
     from the evidence is refused.
  5. Re-renders `report.md` and `report.html` from the validated data. It
     never publishes HTML the verify job wrote.
  6. Defangs and strips markers from every string before it reaches a comment.
- Sets the check run and posts the summary.

**Fork pull requests.** GitHub gives a fork's `pull_request` run no secrets
and no OIDC token. A model call needs one or the other, so a fork run ends
`not_runnable` with the reason `no_model_credentials` by default. A
maintainer can opt a fork pull request in with `/fc verify`. That dispatches
a verify run on `workflow_dispatch` with a read-only token and a model
credential, but no code host token. The how-to for public repos
([Harden runners for public repos](../how-to/harden-runners-for-public-repos.md))
makes gVisor or an ephemeral VM runner a requirement for that path.

## Consequences

- The verify job holds at most a model credential. A sandbox escape there
  reaches a short-lived model token and a read-only repo token.
- The post job runs only trusted code, but it parses hostile data. Every
  parser on that path is fuzzed (Phase 2 task).
- Results arrive a little later, because the post job queues after the verify
  job.
- GitLab merge requests from forks run in the fork's project with the fork's
  variables, so the same "no model credentials" default applies there.
  "Run pipelines in the parent project" is the GitLab opt-in, with GitLab's
  own warning.
- `CI_JOB_TOKEN` cannot post notes or upload files on GitLab, so the post
  stage needs a project or group access token.

## Sources

- lgtmaybe `AGENTS.md`, "Fork safety", and `.github/workflows/lgtmaybe.yml`
  (commit `700e63c`).
- GitHub Security Lab, "Keeping your GitHub Actions and workflows secure: Preventing pwn requests":
  <https://securitylab.github.com/resources/github-actions-preventing-pwn-requests/>
- GitHub docs, events that trigger workflows (`workflow_run`, `pull_request`
  from forks): <https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows>
- GitLab docs, merge request pipelines with forks:
  <https://docs.gitlab.com/ci/pipelines/merge_request_pipelines/#use-with-forked-projects>
- GitLab docs, job token scope: <https://docs.gitlab.com/ci/jobs/ci_job_token/>
