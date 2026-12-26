---
description: feature-complete checks that a change works by running it. It turns what the change says it does into criteria, boots your app in a sandbox, drives it like a user and gives a verdict backed by videos, photos, traces and logs.
---

<h1 class="hero">
  <img src="assets/readme-header.png" alt="feature-complete. Proves a pull request works by running it." width="100%">
</h1>

!!! note "Before 1.0"
    [Install fcx](how-to/install-the-cli.md) on your own machine or
    [check a pull request in GitHub Actions](how-to/verify-pull-requests-in-github-actions.md).
    Start with an optional check. [GitLab](how-to/verify-merge-requests-in-gitlab.md)
    is in preview. See [release targets](explanation/what-it-works-with.md#release-targets)
    before choosing a setup. Until 1.0, minor releases may change commands and the manifest.

feature-complete checks that a change does what it says, by running it.
Point `fcx verify` at your branch. It reads what your commits say the change
does and restates it as numbered Given, When, Then
[criteria](reference/glossary.md#criterion). Then it runs your app and checks
each one.

Your app boots from your branch in a [sandbox](reference/glossary.md#sandbox):
a set of Docker containers with no secrets and no way out to the internet.
`fcx` drives each criterion through a real browser, HTTP calls and a shell,
and records what happened. It also:

- **Sweeps every page it visits** for console errors, failed requests, server log errors, accessibility problems and visual changes from the base branch.
- **Audits your tests** with a [revert check](reference/glossary.md#revert-check). It undoes your source change and runs the new tests again. A test that still passes does not test the change.

The result is a [verdict](reference/glossary.md#verdict) you can check. Every
criterion links to its proof: a video, a photo, a Playwright trace, a HAR or
a log. A fixed rule decides whether that proof is enough, not the model. The
model can say a criterion failed, but it cannot pass one without evidence of
the right kind.

```mermaid
flowchart LR
    change["Your branch<br/>commits and diff"] --> intent["Intent<br/>Given / When / Then"]
    intent --> boot["Boot<br/>sandbox, no secrets"]
    boot --> sweep["Sweep<br/>errors, a11y, visual"]
    sweep --> exercise["Exercise<br/>browser, HTTP, shell"]
    exercise --> audit["Test audit<br/>revert check"]
    audit --> verdict["Verdict<br/>rules over evidence"]
    verdict --> report["Report<br/>terminal, HTML, Markdown"]
```

[Choose a model](how-to/choose-a-model.md) that can use the tools your app needs.
Review [what the model sees](explanation/data-and-privacy.md)
and [set a budget](how-to/set-a-budget.md) before running verification.

Its sister tool is [lgtmaybe](https://lgtmaybe.coles.codes/), which reviews
the diff. feature-complete runs it. See
[Relation to lgtmaybe](explanation/relation-to-lgtmaybe.md).

## Start Here

<div class="grid cards" markdown>

- **New to feature-complete?** [Verify your first change](tutorial/verify-your-first-change.md) on a sample app and read the report.
- **Setting up your repository?** [Write a manifest](how-to/write-a-manifest.md), write a [Feature Map](reference/glossary.md#feature-map) ([how](how-to/write-a-feature-map.md)) and [check your setup](how-to/check-your-setup-with-fcx-doctor.md).
- **Using it every day?** [Verify before you push](how-to/verify-before-you-push.md), [read a report](how-to/read-a-report.md) and [troubleshoot a run](how-to/troubleshoot-a-run.md).
- **Want to know how it works?** [How a run works](explanation/how-a-run-works.md), [Evidence and verdicts](explanation/evidence-and-verdicts.md) and [Security model](explanation/security-model.md).

</div>

## What You Need

- Docker on Linux, or on a Mac with Docker Desktop, OrbStack or Colima. See [Install fcx](how-to/install-the-cli.md) and [Run on a Mac](how-to/run-on-a-mac.md).
- git, and `fcx` from a [release or Homebrew](how-to/install-the-cli.md). Go 1.26 or later only if you build from source.
- An app that starts with `docker compose`. See [What it works with](explanation/what-it-works-with.md).
- A key for a model provider, or a local model. See [Choose a model](how-to/choose-a-model.md).

## Quick Start

Install both binaries and put them on your `PATH`, as
[Install fcx](how-to/install-the-cli.md) shows. Then, in your app's
repository:

```bash
fcx init      # draft .feature-complete.yml from your compose file
```

`fcx init` marks each line it guessed, and drafts a Dockerfile, marked TODO,
when your repository has none. Fix those, as
[Write a manifest](how-to/write-a-manifest.md) explains, before you run
`fcx doctor`. Commit the manifest on the base branch. On your change
branch, run `fcx verify` and open the printed report path.

## Sample Report

This fictional example shows a change that lets walkers save a trail. Compare
the base branch with the change, then watch the Save button in action.

[![Sample report with three verified criteria, a recording and a comparison of the trail page before and after the change](assets/report-screenshot.png)](assets/report-screenshot.png)

<details>
  <summary>Watch the sample recording (4 seconds)</summary>
  <img src="assets/report-preview.gif" alt="A walker selects Save on Sunset Ridge. The button changes to Saved." width="704">
</details>

## What's New

<!-- whats-new -->

## Verdicts

| Verdict | Means | Exit code | Next step |
|---|---|---|---|
| `verified` | Every criterion has the evidence it needs | 0 | Open the proof and check it matches the promise. |
| `partially_verified` | Nothing failed, but some criteria are unproven | 1 by default | Read the unresolved criteria and check missing proof by hand. |
| `failed` | A criterion failed, or a confirmed finding is at or above the gate | 1 | Reproduce the failure from the cited evidence. |
| `not_runnable` | The app could not be booted or driven. The reason is named | 2 | Fix the named cause and retry. |
| `not_applicable` | A docs-only, config-only, infrastructure-only or library-internal change. Nothing to run | 0 | Check that the change really has no behaviour to test. |

See [exit codes](reference/exit-codes.md) for what to do next.
Exit 3 means the command failed or stopped before a trustworthy result.
For local Docker problems, [start with doctor](how-to/troubleshoot-a-run.md).
On a [Mac](how-to/run-on-a-mac.md#troubleshooting), check the shared folders.
After a [remote disconnect](how-to/run-on-a-mac.md#use-a-remote-docker-engine),
confirm the previous runner has stopped before retrying.
