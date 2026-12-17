---
description: feature-complete checks that a change works by running it. It turns what the change says it does into criteria, boots your app in a sandbox, drives it like a user and gives a verdict backed by videos, photos, traces and logs.
---

<h1 class="hero">
  <img src="assets/readme-header.png" alt="feature-complete. Proves a pull request works by running it." width="100%">
</h1>

!!! note "Before 1.0"
    `fcx` runs on your own machine today, against a branch in a git
    repository. Running in CI and posting results to a pull request come
    next. Until 1.0, a minor release may change commands and the manifest.
    [Install fcx](how-to/install-the-cli.md) to get started.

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
    boot --> exercise["Exercise<br/>browser, HTTP, shell"]
    exercise --> sweep["Sweep<br/>errors, a11y, visual"]
    sweep --> audit["Test audit<br/>revert check"]
    audit --> verdict["Verdict<br/>rules over evidence"]
    verdict --> report["Report<br/>terminal, HTML, Markdown"]
```

It works with any model provider you already use: Anthropic, OpenAI,
OpenRouter, z.ai, Amazon Bedrock, Google Vertex AI, Azure OpenAI, a local
model through Ollama, or any OpenAI-compatible server.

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
fcx doctor    # check your setup and boot the app once
fcx verify    # verify the change on your current branch
```

`fcx init` marks each line it guessed, and drafts a Dockerfile, marked TODO,
when your repository has none. Fix those, as
[Write a manifest](how-to/write-a-manifest.md) explains, before you run
`fcx doctor`.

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

| Verdict | Means | Exit code |
|---|---|---|
| `verified` | Every criterion has the evidence it needs | 0 |
| `partially_verified` | Nothing failed, but some criteria are unproven | 1 by default |
| `failed` | A criterion failed, or a confirmed finding is at or above the gate | 1 |
| `not_runnable` | The app could not be booted or driven. The reason is named | 2 |
| `not_applicable` | A docs-only, config-only, infrastructure-only or library-internal change. Nothing to run | 0 |
