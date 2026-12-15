---
description: How feature-complete pairs with lgtmaybe - one reads the diff, the other runs it - what is ported from lgtmaybe and why, and how both share one pull request.
---

# Relation to lgtmaybe

!!! note "Design settled, code in progress"
    The design is settled in the decision records and the code is being
    built, so this page describes intended behaviour.

[lgtmaybe](https://lgtmaybe.coles.codes/) is feature-complete's sister
product. They come from the same author and are built to complement each
other on the same pull request. Its code is at
[MattJColes/lgtmaybe](https://github.com/MattJColes/lgtmaybe).

**lgtmaybe reads the diff. feature-complete runs it.**

## Two Layers of One Pyramid

Lauren Tan's trust pyramid stacks the checks on a change: codebase, static
analysis, verification, prose, then human review, with cost rising toward the
bottom ([Why run the code](why-run-the-code.md)).

- **lgtmaybe** covers static analysis and the prose read of the diff. It asks
  a model "does this code look right?" It never checks out or runs pull
  request code. That is what lets it run on every pull request cheaply and
  safely.
- **feature-complete** covers verification. It boots the change and asks
  "does this feature work?" It records [evidence](../reference/glossary.md#evidence)
  for each [criterion](../reference/glossary.md#criterion). That costs more
  per run, so it runs on a trigger.

Each catches what the other cannot. lgtmaybe spots a missing permission check
in a handler it reads. feature-complete shows the endpoint returning another
account's rows when a second user calls it. lgtmaybe flags a risky query.
feature-complete shows that the export button does nothing.

## Ported, Not Imported

lgtmaybe already solves the boring host work: [forge](../reference/glossary.md#forge)
gateways, idempotent comments, check runs, slash commands, keyless cloud auth,
config layers and renderers. The original plan was to import it as a Python
library.

feature-complete is written in Go
([0010](../decisions/0010-go-for-both-binaries.md)), and Go cannot import
Python. So reuse means porting
([0002](../decisions/0002-reuse-lgtmaybe-by-porting.md)). Each port rewrites
lgtmaybe's behaviour in Go, keeps its names where they fit, and carries its
test cases as shared fixture files under `testdata/lgtmaybe/`. The ported
pieces are:

- the forge gateways for GitHub, GitLab, Gitea and Azure DevOps, and pull
  request URL parsing;
- the `Supports*` capability ports, extended with sticky comments, evidence
  upload and inline findings;
- comment markers, Markdown defanging and watermarks;
- [redaction](../reference/glossary.md#redaction) and the untrusted-block
  injection defence;
- the slash command parser and its permission gate;
- the human, JSON, agent and SARIF renderers, with the same SARIF fingerprint
  keys;
- config layering, the model credential chain and CI federation to AWS, GCP
  and Azure;
- the MCP server, as `fcx mcp` with one tool, `verify_changes`.

Porting has a cost: every module is rewritten and tested, and the two copies
can drift. The fixtures make drift visible. Each fixture file records the
lgtmaybe commit it came from, so a behaviour change in either project shows
up as a fixture diff. A scheduled job that diffs them against lgtmaybe's
`main` is planned for Phase 2.

There is an upside too. Nothing is imported, so there is no version pin on
lgtmaybe internals, and no question of which modules are a stable public
surface.

## What the Two Tools Share

**The finding shape.** Findings use lgtmaybe's `ReviewFinding` fields: path,
line, severity, title, body and an optional suggestion. The severity scale is
the same, `info` to `critical`. A runtime finding with no source line anchors
to a route or a criterion instead ([finding schema](../reference/run-contract.md#finding)).
So both tools' findings read the same way, side by side.

**Comment markers.** Every hidden marker feature-complete writes starts with
`fc-`: `fc-run`, `fc-criteria`, `fc-summary` and `fc-finding`. lgtmaybe's
start with `lgtmaybe`. Each tool edits only the comments carrying its own
marker, so the two never overwrite each other's summary.

**The slash command gate.** Both act only on a comment's `created` event,
from a user with write access, and fail closed when the check errors.
feature-complete's commands are `/fc verify`, `/fc criteria` and
`/fc rerun <n>`, so they never collide with lgtmaybe's `/review` family.

**Redaction fixtures.** The redaction port must pass lgtmaybe's own test
cases, copied into `testdata/lgtmaybe/redact/`. A secret lgtmaybe catches,
feature-complete catches too.

**Model providers.** Both reach the same providers, with keyless Bedrock,
Vertex and Azure. The one gap is lgtmaybe's ChatGPT subscription route,
which has no Go client ([0011](../decisions/0011-model-access.md)).

## Running Both on One Pull Request

The two tools post separate summaries and separate check runs, `lgtmaybe` and
`feature-complete`, so branch protection can require either or both. A common
setup is lgtmaybe on every pull request and feature-complete on the `verify`
label.

lgtmaybe's findings can also feed a run as leads. A finding about runtime
behaviour, such as "this endpoint skips its permission check", becomes an
[assumed criterion](../reference/glossary.md#assumed-criterion) or a target
for the [baseline sweep](../reference/glossary.md#baseline-sweep). The other
leads are ignored. Leads are untrusted text, wrapped in their own LEADS
marker family before they reach the model. [Run alongside
lgtmaybe](../how-to/run-alongside-lgtmaybe.md) shows the setup.

## The Inverted Fork Posture

The two tools handle CI permissions in opposite ways, and for the same
reason: what each one does with pull request code
([0003](../decisions/0003-fork-safety-inverts-lgtmaybe.md)).

lgtmaybe triggers on `pull_request_target`. That runs the base branch's
workflow with secrets and a write token. It is safe because lgtmaybe never
checks out or runs the pull request; it fetches the diff through the API.

feature-complete must run the pull request's code. Doing that in a
`pull_request_target` job would put hostile code next to a write token, the
pattern known as a "pwn request". So feature-complete splits the work:

- A **verify job** on `pull_request`, with a read-only token and at most a
  model credential. It runs the change in the sandbox and posts nothing.
- A **post job** on `workflow_run`, with the write token. It never checks out
  pull request code, and it treats the verify job's artifact as hostile.

Both tools read their config from the base branch, never from the head. The
details are in the [Security model](security-model.md).
