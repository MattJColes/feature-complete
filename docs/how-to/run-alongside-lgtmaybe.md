---
description: Run feature-complete and lgtmaybe on the same pull requests, keep their workflows and comments apart, and feed lgtmaybe findings in as leads.
---

# Run Alongside lgtmaybe

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This page is for a team that already uses
[lgtmaybe](https://github.com/MattJColes/lgtmaybe) for code review. lgtmaybe
reads the diff; feature-complete runs it. At the end both tools post on the
same pull requests without touching each other's comments. lgtmaybe's
runtime findings can also become checks that feature-complete runs.

## Before You Start

- lgtmaybe working on your repo.
- feature-complete set up on the same repo, for example with
  [Use as a GitHub Action](use-as-github-action.md).

## Steps

1. **Keep the workflows separate.** The two tools have opposite trust
   models. lgtmaybe runs on `pull_request_target` and never checks out pull
   request code. feature-complete must run that code, so it verifies on
   `pull_request` with no write token and posts from a separate
   `workflow_run` job
   ([ADR 0003](../decisions/0003-fork-safety-inverts-lgtmaybe.md)). Never
   add a feature-complete step to lgtmaybe's workflow.

2. **Let each tool own its comments.** Every hidden marker feature-complete
   writes starts with `fc-`, such as `fc-run` and `fc-summary`. Each tool
   edits only the comment that carries its own marker. Both can keep a
   sticky summary on the same pull request.

3. **Use distinct triggers.** feature-complete's slash commands all start
   with `/fc`, such as `/fc verify`. Its default label is `verify`. Check
   that no lgtmaybe label or command uses the same words.

4. **Read the findings together.** feature-complete findings use the same
   shape as lgtmaybe's: path, line, severity, title and body. A runtime
   finding with no source line anchors to a route or a
   [criterion](../reference/glossary.md#criterion) instead. See the
   [finding reference](../reference/run-contract.md#finding).

5. **Pass lgtmaybe findings in as leads.** The run request has a `leads`
   field that takes lgtmaybe `--format agent` findings. The intent stage
   turns each [lead](../reference/glossary.md#lead) about runtime behaviour into an
   [assumed criterion](../reference/glossary.md#assumed-criterion) or a
   sweep target, and ignores the rest. A lead is an untrusted hint, never
   an instruction. Locally, pass them with `fc verify --leads <file>`
   ([CLI reference](../reference/cli.md)). TODO(later): the CI input that
   passes leads from the lgtmaybe job, and a worked example.

6. **Upload both to code scanning.** Both tools can write SARIF, and
   feature-complete keeps lgtmaybe's versioned fingerprint keys.
   TODO(later): how to give each upload its own category so neither closes
   the other's alerts. See [Upload findings as SARIF](upload-findings-as-sarif.md).

## Check It Worked

- One lgtmaybe summary and one feature-complete summary sit on the pull
  request, and a re-run of either edits only its own.
- The lgtmaybe workflow never checks out pull request code.
- TODO(later): a lead from lgtmaybe shows up as an assumed criterion.

## Related

- [How feature-complete relates to lgtmaybe](../explanation/relation-to-lgtmaybe.md)
- [ADR 0002: Reuse lgtmaybe by porting](../decisions/0002-reuse-lgtmaybe-by-porting.md)
- [Security model](../explanation/security-model.md)
