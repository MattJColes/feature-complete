---
description: feature-complete proves a pull request works by running it, and posts a verdict backed by videos, photos, traces and data to GitHub, GitLab or the terminal.
---

<h1 class="hero">
  <img src="assets/readme-header.png" alt="feature-complete. Proves a pull request works by running it." width="100%">
</h1>

!!! warning "Specified, not built yet"
    The design is settled and documented here. The code is being written now,
    one task at a time. Pages marked "Outline" describe steps that do not run
    yet.

feature-complete reads what a pull request says it does and restates it as
numbered Given, When, Then [criteria](reference/glossary.md#criterion). Then
it runs the change and checks each one.

It boots the app from the pull request head in a
[sandbox](reference/glossary.md#sandbox) with no secrets and no way out. It
drives each criterion through a real browser, HTTP and a shell, and records
what happened. It also:

- **Sweeps every page it visits** for console errors, failed requests, server log errors, accessibility violations and visual changes from the base branch.
- **Audits the tests** with a [revert check](reference/glossary.md#revert-check): it reverts the source change and runs the new tests again. A test that still passes does not test the change.
- **Probes for security problems** on the routes the change touched, against the sandbox only.

The result is a [verdict](reference/glossary.md#verdict) a reviewer can check.
Every criterion links to its proof: a video, a photo, a Playwright trace, a
HAR or a log. A rule decides whether that proof is enough, not the model. The
model can say a criterion failed, but it cannot say one passed without
evidence of the right kind.

```mermaid
flowchart LR
    pr["Pull request<br/>title, body, diff"] --> intent["Intent<br/>Given / When / Then"]
    intent --> boot["Boot<br/>sandbox, no secrets"]
    boot --> exercise["Exercise<br/>browser, HTTP, shell"]
    exercise --> audit["Test audit<br/>revert check"]
    audit --> probe["Security probe<br/>sandbox only"]
    probe --> verdict["Verdict<br/>rules over evidence"]
    verdict --> post["Report<br/>GitHub, GitLab, terminal"]
```

It runs in your own CI or on your machine with `fcx verify`. Results post to
GitHub, GitLab, Gitea or Azure DevOps, or print in the terminal. It works
with hosted models, keyless cloud models on Bedrock, Vertex and Azure, or a
local model through ollama.

Its sister product is [lgtmaybe](https://lgtmaybe.coles.codes/), and the two
complement each other on the same pull request. lgtmaybe reads the diff.
feature-complete runs it. See
[Relation to lgtmaybe](explanation/relation-to-lgtmaybe.md).

## Start Here

<div class="grid cards" markdown>

- **Tutorial:** [Verify your first change](tutorial/verify-your-first-change.md): run `fcx verify` on a sample app and read the report.
- **How-to:** [install the CLI](how-to/install-the-cli.md), [write a manifest](how-to/write-a-manifest.md), [write a Feature Map](how-to/write-a-feature-map.md) ([what it is](reference/glossary.md#feature-map)), [verify before you push](how-to/verify-before-you-push.md), [GitHub Action](how-to/use-as-github-action.md), [GitLab](how-to/verify-on-gitlab.md), [choose a model](how-to/choose-a-model.md), [read a report](how-to/read-a-report.md).
- **Reference:** [Manifest](reference/manifest.md), [CLI](reference/cli.md), [Run contract](reference/run-contract.md), [Verdict rules](reference/verdict-rules.md), [Exit codes](reference/exit-codes.md).
- **Explanation:** [Why run the code](explanation/why-run-the-code.md), [How a run works](explanation/how-a-run-works.md), [Evidence and verdicts](explanation/evidence-and-verdicts.md), [Security model](explanation/security-model.md).

</div>

## Sample Report

This fictional example shows a change that lets walkers save a trail. Compare
the base branch with the pull request, then watch the Save button in action.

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
