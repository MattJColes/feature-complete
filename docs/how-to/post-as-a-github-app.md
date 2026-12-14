---
description: Post feature-complete results as feature-complete[bot] through a GitHub App, so the post job never needs a stored App key.
---

# Post as a GitHub App

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This page is for a maintainer who wants results posted by a named
bot instead of `github-actions[bot]`. At the end the post job posts as
`feature-complete[bot]`. The App changes only who posts. It does not change
which model runs, what is verified, or the
[verdict](../reference/glossary.md#verdict). The App and its identity broker
are planned for Phase 2
([open question 16](../decisions/open-questions.md)).

## Before You Start

- The two workflows from [Use as a GitHub Action](use-as-github-action.md),
  working with the default token.
- Admin rights on the repo, to install an App.

## Steps

1. **Decide whether you need it.** With no App, the post job uses the
   workflow's own `GITHUB_TOKEN` and posts as `github-actions[bot]`. That
   works and needs no setup. Pick the App for a clearer author on comments
   and check runs.

2. **Install the App.** Install the feature-complete App on the repos it
   should post to, and nothing else. TODO(phase-2): the install link and the
   exact permissions the App asks for.

3. **Let the post job prove who it is.** The post job trades GitHub's OIDC
   token for a short-lived App token through an identity broker. The broker
   is modelled on lgtmaybe's and has its own audience,
   `https://feature-complete.coles.codes/github-app-identity`. Add
   `id-token: write` to the post job's permissions. TODO(phase-2): what the
   broker checks before it issues a token.

4. **Keep the verify job as it is.** The verify job runs pull request code,
   so it never gets the App token. It keeps `contents: read`, plus
   `id-token: write` only when a keyless model needs it
   ([ADR 0003](../decisions/0003-fork-safety-inverts-lgtmaybe.md)).

5. **Turn it on in the post step.** TODO(phase-2): the Action input that
   selects the App identity, with a full `fc-post.yml` example.

6. **Use your own App instead.** TODO(phase-2): whether a self-managed App
   with its own key is supported, and how to set it up.

## Check It Worked

- The next summary comment is authored by `feature-complete[bot]`.
- The check run shows the App as its source.
- The verify job's logs show no App token request.
- TODO(phase-2): what the post job logs when the broker refuses a token.

## Related

- [Use as a GitHub Action](use-as-github-action.md)
- [Security model](../explanation/security-model.md)
- [Run alongside lgtmaybe](run-alongside-lgtmaybe.md)
- [ADR 0001: Split along the trust boundary](../decisions/0001-split-along-the-trust-boundary.md)
