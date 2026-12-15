---
description: One feature-complete run from pull request to posted verdict, stage by stage, and how it survives a CI runner dying halfway through.
---

# How a Run Works

!!! note "Design settled, code in progress"
    The design is settled in the decision records and the code is being
    built, so this page describes intended behaviour.

A run turns one pull request into a posted [verdict](../reference/glossary.md#verdict).
Two binaries share the work, split where trusted code meets pull request code
([0001](../decisions/0001-split-along-the-trust-boundary.md)). `fcx` reads the
pull request and posts. `fc-runner` boots the app, drives it and records
[evidence](../reference/glossary.md#evidence).

```mermaid
flowchart TD
  A[Pull request] --> B[Intake and triage]
  B -->|docs, config, infra or library only| NA[not_applicable]
  B --> C[Intent: numbered criteria]
  C -->|criteria_proposed| CC[Criteria comment]
  C --> D[Boot: build, start, health, setup, login]
  D -->|step fails| NR[not_runnable]
  D --> E[Exercise each criterion]
  E --> F[Baseline sweep]
  F --> G[Test audit and revert check]
  G --> H[Security probe]
  H --> I[Verdict rules]
  I --> J[Validate, render and post]
```

## The Two Processes

`fcx` starts `fc-runner` with an allowlisted environment. The runner gets the
credentials of the configured `model.provider` and nothing else: with
`anthropic` that is `ANTHROPIC_API_KEY`, and with `bedrock` it is the AWS
credential chain, `AWS_SESSION_TOKEN` included. It also gets the basics a
process needs (`PATH`, `HOME`, proxy and CA settings) and the container
runtime's `DOCKER_HOST`. Every token, [forge](../reference/glossary.md#forge)
variable and store credential is dropped, and so is `DOCKER_CONFIG`, which
holds registry logins.

```mermaid
sequenceDiagram
  participant fcx as fcx (forge tokens)
  participant runner as fc-runner (model credentials)
  participant sandbox as Sandbox (no secrets)
  fc->>fcx: check run-request.json against its schema, then write it
  fc->>runner: fc-runner run --request run-request.json, allowlisted environment
  runner->>sandbox: build, start, drive
  loop every stdout line
    runner-->>fcx: one NDJSON event
    fc->>fcx: check schema, run key and seq
  end
  alt a line fails a check
    fc->>runner: stop the runner
    fc->>fcx: fail the run, naming the line
  else runner exits non-zero with no result
    fc->>fcx: write not_runnable, reason sandbox_unavailable
  else runner writes its result
    runner-->>fcx: run-result.json and evidence/
    fc->>fcx: check the result, re-run rules, render, post
  end
```

Events are progress only; `fcx` reads the verdict from the result file. A line
on stdout that is not a valid event means the runner broke the contract, so
`fcx` stops it and fails the run with an error that quotes the line. Logs
belong on stderr, which `fcx` passes through. A runner that crashes before it
writes a result gives a `not_runnable` result with reason
`sandbox_unavailable`, and the last lines of its stderr, redacted, say why.
The [run contract](../reference/run-contract.md) has the file formats.

## Intake and Triage

`fcx` resolves the pull request through its forge and reads the manifest and
[Feature Map](../reference/glossary.md#feature-map) from the base branch with
`git show` ([0004](../decisions/0004-manifest-and-feature-map-from-base.md)).
A pull request that edits either file runs with the base copy and gets a
`config_changed` warning. No manifest on the base branch means `not_runnable`
with reason `no_manifest`.

Intake then classifies the change. A `docs_only`, `config_only`,
`infra_only` or `library_internal` change ends `not_applicable` before a
container starts, unless a maintainer comments `/fc verify`.
[What it works with](what-it-works-with.md) explains why infrastructure is
out of scope.

## Intent and Criteria

The intent stage restates the pull request as numbered
[criteria](../reference/glossary.md#criterion) in Given, When, Then form. Each
one names a [surface](../reference/glossary.md#surface) (`ui`, `api` or
`cli`), a risk and a source. A criterion the pull request states is `stated`
and quotes its words. One the model inferred from the diff is an
[assumed criterion](../reference/glossary.md#assumed-criterion). A criterion
on a surface the manifest turns off is dropped, and the report names it.

The pull request text reaches the model only after
[redaction](../reference/glossary.md#redaction), inside marker blocks
([Security model](security-model.md)). As soon as the criteria exist, `fcx`
posts them as a sticky comment. The run does not wait for a reply. If the
author answers with `/fc criteria` and an edited list, only the changed
criteria run again.

## Boot

Boot has two network phases
([0005](../decisions/0005-sandbox-has-no-secrets-and-closed-egress.md)).
`app.build` runs first, reaching only the `egress.build` hosts through an
allowlisting proxy. Then `app.start` brings up the app and its services on a
Docker network created with `--internal`, which has no route out, and the
proxy stops.

The runner polls `app.health` until it returns 2xx or `app.boot_timeout`
passes, then runs each `setup` command in order. It logs in once per role in
`auth.users` and keeps one browser storage state per role. Each password is
a seeded fake read inside the sandbox, and never appears in any output. A
failed boot step ends the run `not_runnable`, reason `boot_failed`, with the
step, its exit code and its last 200 lines of output.

**Clean up.** When the run ends, the runner removes the
[sandbox](../reference/glossary.md#sandbox) in order. Containers go first,
then the build phase's builder, the volumes and the images compose built.
Networks go last, since Docker cannot remove a network that a container still
uses. Clean up runs even when the run was cancelled. If a removal fails, the
runner keeps a note of it, so a second try removes what the first one left.

When `fcx` stops a runner, after a bad event or an interrupt, it sends
SIGTERM rather than a kill. The runner removes its sandbox and exits. `fcx`
waits up to two minutes for that, a default to tune, and kills the runner
only after that. A second interrupt quits `fcx` at once.

A run that is killed never cleans up. So every network, container and image
the sandbox makes carries three labels: its project, when it was made and
how long it may live. That last one is twice the run's `budget.max_minutes`,
or three hours with no time limit, and never less than 30 minutes. All three
numbers are defaults to tune. Before the next boot makes anything, it removes
each project whose newest resource is past that age. It never touches a
resource without the sandbox label, and it logs what it removed. A failure
here is logged and never stops the new run.

## Exercise

Each criterion runs as its own attempt: a fresh browser context, logged in as
the criterion's role, with video, HAR and tracing on. The agent loop works
until the model proposes `verified`, `failed` or `unverified`, or reaches
`budget.max_turns`. It gets the Feature Map entry for the criterion's route.

The agent has four tools: `browser`, `http`, `shell` (inside a sandbox
container) and `check`, which asserts a condition over recorded data
([0012](../decisions/0012-browser-automation.md)). Each tool refuses any
origin but the sandbox app's. That [target lock](../reference/glossary.md#target-lock)
lives in code, so nothing a page says can move it. A `check` can assert an
exchange's status, a response header by name, or text in a body, transcript
or page snapshot. Its text conditions read the body, never the headers.
Every file a tool writes
is hashed and listed in `evidence.json`. A note the model writes is marked
`source: model` and can never verify anything.

## Baseline Sweep

After the criteria, the [baseline sweep](../reference/glossary.md#baseline-sweep)
visits every touched page and endpoint at each viewport. It records console
errors, 4xx and 5xx responses, server log errors and axe violations. It
photographs base and head, and an unexplained visual change becomes a low
[finding](../reference/glossary.md#finding).

## Test Audit

The [test audit](../reference/glossary.md#test-audit) runs `tests.command`
in the sandbox and maps new tests to criteria. The
[revert check](../reference/glossary.md#revert-check) then runs the new tests
against base source. One that still passes does not test the change.

## Security Probe

At `security.level: baseline` or `standard`, the
[security probe](../reference/glossary.md#security-probe) targets only routes
the change added or modified, on the sandbox only
([0013](../decisions/0013-security-probe-tooling.md)). Baseline checks are
native Go replays, and `standard` adds ZAP and nuclei. A finding is confirmed
only when the native client replays it and sees the issue again.

## Verdict, Render and Post

The model proposes a status for each criterion, and rules over the evidence
index decide ([0009](../decisions/0009-verdict-rules.md)). The runner writes
`run-result.json` and `evidence/evidence.json`. `fcx` validates both, re-runs
the rules, renders the reports and uploads the evidence to the
[evidence store](../reference/glossary.md#evidence-store). It posts a sticky
summary, inline findings and a check run, then exits with the
[gate](../reference/glossary.md#gate)'s code. In CI the post step is a
separate job that never checks out pull request code
([0003](../decisions/0003-fork-safety-inverts-lgtmaybe.md)). Locally, the
reports land under `.fc/runs/` and nothing is posted.

## Durability

CI runners get pre-empted and time out. A retry should pick up where the
last attempt stopped ([0007](../decisions/0007-durability.md)).

**One workflow per run.** `fc-runner` runs each run as one DBOS workflow on
SQLite ([DBOS](../reference/glossary.md#dbos)). Its ID is the
[run key](../reference/glossary.md#run-key), built from the forge, host,
repo, pull request number and head commit. Each stage is a step whose output
is recorded. Each model turn is a step too, so a resumed run returns the
recorded response and never pays for it twice. Each criterion attempt is a
child workflow, `<run key>/c/<n>/a/<attempt>`.

**Two kinds of tool.** A [replay-safe](../reference/glossary.md#replay-safe)
tool, such as a screenshot, may run again after a crash. A tool that changes
app state, such as a form submit, is two steps. The intent step records the
process epoch, a random ID made at each process start. The execute step
first compares that epoch with the current one. If they differ,
the call began in a process that died, so it returns `interrupted` to the
agent without acting.

**On a crash.** Relaunching with the same request resumes the workflow:

- Finished stages and tool calls return their recorded output.
- The sandbox is not durable, so the runner boots the app again. Each
  attempt's first step records the sandbox it began on. An attempt begun on
  the old sandbox is abandoned, and the next attempt starts clean. The
  evidence its finished steps recorded is kept under its own attempt number,
  so it never counts for the new attempt.
- A killed attempt loses its video, HAR and trace, which are saved only when
  the browser context closes. Photos from finished steps survive. A file no
  finished step recorded is removed.
- The run gets 5 recovery attempts (a default to tune). If the first run and
  all five recoveries crash, the seventh start ends the run `not_runnable`
  with reason `sandbox_unavailable` instead of trying again.
- Model spend is summed from recorded steps, so the budget still counts what
  was spent before the crash.

The [spike](https://github.com/MattJColes/feature-complete/blob/main/spikes/durable-evidence/FINDINGS.md)
proved this on 2026-12-14: after two SIGKILLs, the form was submitted once.
In that one measured run, recovery to the `interrupted` result took 4 ms.
The runtime's own tests now repeat it on every CI run. They kill a child
process with SIGKILL inside step 2 of a three-step workflow and relaunch it.
Steps 1 and 3 run once. Step 2 runs twice when it is safe, and returns
`interrupted` without running again when it is not. The agent's tests do the
same to a whole criterion. They kill the runner while a void request is in
flight. On the same sandbox the void reaches the app once and the agent sees
`interrupted`. On a new sandbox, attempt 2 runs and attempt 1's evidence stays.

**A new runner version.** DBOS recovers only workflows of its own application
version, `<fc-runner version>+contract.<major>`. So the runner looks the run
key up first. A finished run returns its recorded result, and a pending run
of this version is waited on. A pending run of another version would never
be picked up, so it is cancelled and a fresh run starts as
`<run key>/r/<n>`. The report notes the restart. In the spike, waiting on
the old version's run hung until a timeout killed it. The runtime's test of
the fix finished under `/r/1` in 18 ms on one run.

**What CI caches.** State lives under `.fc/state/`: the SQLite `.db` file and
its `-wal` and `-shm` files. After a crash most of the state sits in the
`-wal` file, and in the spike a copy of the `.db` alone had lost it. So CI
caches the whole directory, keyed by pull request and head commit.
