---
description: Plain definitions of the terms feature-complete uses, from acceptance criterion to verdict, with links to where each is explained in full.
---

# Glossary

The words these docs use with a specific meaning. Other pages link here the
first time they use one. Acronyms also show a tooltip when you hover over them.

## Acceptance Criterion

See [criterion](#criterion).

## ADR

Architecture decision record. A short page that records one settled design
choice, the options weighed and the consequences. They live in
[Decisions](../decisions/open-questions.md) and are not reopened without a new
ADR.

## Assumed Criterion

A [criterion](#criterion) the model inferred because the pull request did not
state it. It is marked `assumed` in the criteria comment so the author can
correct or remove it. By default an assumed criterion counts toward the
verdict like a stated one.

## Baseline Sweep

Checks that run on every page and request during a run, whatever the
criteria say. It collects console errors, 4xx and 5xx responses, server log
errors, accessibility violations from axe, and a visual comparison of base and
head. A sweep result is a [finding](#finding), not a criterion.

## Capability URL

A link to [evidence](#evidence) that works because its path is long and
random. It is not signed and does not expire on its own. Anyone with the link
can open it, so it is used only where the [evidence store](#evidence-store)
settings allow. See [ADR 0008](../decisions/0008-evidence-stores.md).

## Contract Version

The `MAJOR.MINOR` version carried by every file `fcx` and `fc-runner` swap. A
new optional field bumps the minor version. Any other change bumps the major
version, and `fcx` refuses a result from a different major. See the
[run contract](run-contract.md).

## Criterion

One thing the pull request claims to do, restated as a numbered Given, When,
Then check with an ID such as `ac-2`. Each criterion names a
[surface](#surface) and a risk level. The plural is criteria.

## DBOS

DBOS Transact, the durable workflow library `fc-runner` keeps its run state
in. It stores each finished step in SQLite, so an interrupted run resumes
where it stopped. See [ADR 0007](../decisions/0007-durability.md).

## Evidence

A file recorded during a run that shows what happened. It can be a video, a
preview loop, a photo or a Playwright trace. It can also be a network record,
a log, a test result, a metric or a tool's check. Every item has
an ID, a kind, a SHA-256 hash and a size in the
[evidence index](evidence-index.md). A criterion needs valid evidence of the
right kinds before it can be `verified`.

## Evidence Store

Where the posted report's evidence lives so reviewers can open it. Options are
the CI artifact, a branch, GitLab uploads, S3, R2, GCS or Azure Blob. See
[ADR 0008](../decisions/0008-evidence-stores.md).

## Feature Map

A Markdown file in the repo, `.feature-complete/feature-map.md` by default,
that tells the agent where features live: routes, roles, seeded data and
flows that are slow or fragile. It is read from the base branch and treated as
untrusted text. See [Write a Feature Map](../how-to/write-a-feature-map.md).

## Finding

A problem found outside the criteria, such as a console error, a failed
revert check or a security probe hit. Findings use the same shape as
lgtmaybe's, with a severity from `info` to `critical`. A finding counts
against the gate only when it is confirmed by evidence.

## Forge

The code host a pull request lives on: GitHub, GitLab, Gitea or Azure DevOps,
or the local forge for a worktree. These docs never call a forge a provider.
A model has a provider; a code host is a forge.

## Gate

The rule that turns a [verdict](#verdict) and its findings into a pass or
fail exit code. `gate.partial` says whether `partially_verified` fails, and
`gate.fail_on` sets the lowest confirmed finding severity that fails. See
[Exit codes](exit-codes.md).

## HAR

HTTP Archive. A JSON recording of every request and response the browser made
during an attempt. feature-complete saves it zipped.

## IAM

Identity and Access Management, a cloud account's permission system. Keyless
model access and bucket stores need an IAM role or policy.

## Lead

An lgtmaybe finding passed to a run as a hint, such as "this endpoint may
skip an auth check". The intent stage may turn a lead about runtime behaviour
into an [assumed criterion](#assumed-criterion). A lead is untrusted text,
never an instruction.

## Manifest

The `.feature-complete.yml` file that tells feature-complete how to build,
start, health-check and log in to the app. In CI it is always read from the
base branch. See the [manifest reference](manifest.md).

## Marker Family

A pair of start and end markers, such as `===DIFF_START===` and
`===DIFF_END===`, that wrap one kind of untrusted text before it reaches a
model. Text that forges any family's marker is neutralised in every block, so
a pull request cannot close a block early and smuggle in instructions.

## MCP

Model Context Protocol. The way coding agents call tools. `fcx mcp` serves one
tool, `verify_changes`, over MCP stdio.

## NDJSON

Newline-delimited JSON: one JSON object per line. `fc-runner` streams its
progress events to `fcx` as NDJSON.

## OIDC

OpenID Connect. A CI job proves which workflow is running with a short-lived
token, then trades it for cloud credentials. This is how Bedrock and bucket
stores work without a stored key.

## Redaction

Removing secrets and personal data from text before it leaves the machine.
Everything sent to a model and every evidence file is redacted first. An
evidence item whose redaction failed cannot verify a criterion.

## Replay-Safe

A tool call that does the same thing however many times it runs, such as
reading a page. A durable run may repeat it after a crash. A call that is not
replay-safe, such as submitting a form, is never repeated blind. If a crash
interrupted it, the call returns `interrupted` to the agent with a warning,
and the agent decides what to check next.

## Revert Check

A test audit step. feature-complete keeps the pull request's new tests,
reverts its source changes, and runs the tests again in the sandbox. A test
that still passes does not test the change, and becomes a finding.

## Run Key

The ID that names one run. For a pull request it is built from the forge, the
host, the repo, the pull request number and the head commit, such as
`fc/1/github/github.com/acme/shop/482/<head sha>`. For a local worktree it
uses a repo ID, the head commit and a digest of uncommitted files. The same
key resumes the same run, so a retry never repeats finished work. If a new
runner version meets an unfinished run, it starts a fresh one with `/r/1`,
`/r/2` and so on appended, and the report notes the restart.

## Sandbox

The containers a run boots the app in. They hold no secrets, run as non-root
with every capability dropped, and have no route out during the run phase. See
[Security model](../explanation/security-model.md).

## SARIF

Static Analysis Results Interchange Format, the file format GitHub code
scanning reads. `fcx verify --sarif` writes findings in it.

## Security Probe

A scoped scan of the routes the pull request touched, run against the sandbox
only. The `baseline` level uses native checks. The `standard` level adds ZAP
and nuclei. A probe hit stays at `info` severity until evidence confirms it.

## SHA

Short for a git commit ID, which is a SHA hash. In the evidence index it means
the SHA-256 hash of a file, which the post job checks before it trusts the
file.

## Surface

How a criterion reaches the app: `ui` through a browser, `api` over HTTP, or
`cli` through the app's own command line. The manifest says which surfaces a
repo allows.

## Target Lock

The rule that the browser, the HTTP client and the probe tools may reach only
the sandbox app's origin. It is enforced in code, so a page cannot send the
agent elsewhere.

## Test Audit

The stage that checks the pull request's tests. It runs them in the sandbox,
maps them to criteria, and runs the [revert check](#revert-check).

## Verdict

The result of a run or of one criterion. It is one of `verified`,
`partially_verified`, `failed`, `not_runnable` or `not_applicable`. Rules over
recorded evidence decide it; the model can propose but cannot verify on its
own. See [Verdict rules](verdict-rules.md).

## WIF

Workload Identity Federation. Google Cloud's way to let a CI job use Vertex AI
or GCS without a key file.

## ZAP

An open-source web app scanner. The `standard` security probe runs it in its
own container against the sandbox only.
