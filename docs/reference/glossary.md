---
description: Plain definitions of the terms feature-complete uses in its output, reports and docs, from acceptance criterion to verdict.
---

# Glossary

The words these docs, `fcx`'s output and its reports use with a specific
meaning. Other pages link here the first time they use one. Acronyms also
show a tooltip when you hover over them.

## Acceptance Criterion

See [criterion](#criterion).

## ADR

Architecture decision record. A short page that records one design choice
and why it was made. feature-complete's are in
[Decisions](../decisions/open-questions.md), for readers curious about the
design. You do not need them to use `fcx`.

## Assumed Criterion

A [criterion](#criterion) the model inferred from the diff, because your
change's description did not state it. Reports mark it `(assumed)`. It counts
towards the [verdict](#verdict) like a stated one. If it is wrong, say what
the change does in your commit message and run again.

## Attempt

One try at a [criterion](#criterion). Its evidence sits under
`evidence/ac-<n>/a<m>/`, such as `ac-2/a1/`. Only the evidence from a
criterion's last attempt counts towards its status.

## Axe

axe-core, the accessibility checker the [baseline sweep](#baseline-sweep)
runs on each page. Each rule it finds broken is an "axe violation" in the
report's runtime line, and an `accessibility` [finding](#finding).

## Base and Head

The two sides of your change. The head is your branch's latest commit, or
your working tree with `--working`. The base is what it is compared with:
`--base`, or by default `origin/HEAD`, then `origin/main`, `origin/master`,
`main` or `master`, whichever exists first.

## Baseline Sweep

Checks a run makes on every page your change touches, whatever the criteria
say. It collects console errors, failed requests, server log errors and
[axe](#axe) violations. It also compares photos of each page on the base and
the head. Each problem it finds is a [finding](#finding), not a criterion.

## Budget

The limits on one run, set under `budget` in the [manifest](#manifest):
`max_minutes`, `max_usd` and `max_turns`. When one runs out, the run starts
no new work and warns `budget_exhausted`. The defaults are defaults to tune.
See [Set a budget](../how-to/set-a-budget.md).

## Capability URL

A link that works because its path is long and random, not because it is
signed. Anyone with the link can open it. `fcx` does not make capability
URLs: a run's [evidence](#evidence) stays in its [run folder](#run-folder).

## Check

An [evidence](#evidence) item that records a pass or fail assertion over
another item, such as "the response status is 403". The agent writes checks
as it works. A failed check decides a criterion under rule C2 of the
[verdict rules](verdict-rules.md).

## Contract Version

The `MAJOR.MINOR` version of the files `fcx` and `fc-runner` pass to each
other. `fcx version` prints it. `fcx` refuses a result from an `fc-runner`
with a different major version, so build both from the same source.

## Criterion

One thing your change claims to do, restated as a numbered Given, When, Then
check with an ID such as `ac-2`. Each criterion names a [surface](#surface)
and a risk level, and ends `verified`, `failed` or `unverified`. The plural
is criteria.

## DBOS

DBOS Transact, the library `fc-runner` keeps a run's progress in. It stores
each finished step in SQLite, under `.fc/state/` in the
[run folder](#run-folder). If a run is interrupted, running `fcx verify`
again on the same commit resumes it where it stopped.

## Evidence

A file a run records to show what happened. It can be a video, a preview
loop, a photo or a Playwright [trace](#trace). It can also be a request log,
a log, a test result, a metric or a [check](#check). A criterion needs valid
evidence of the right kinds before it can be `verified`.

## Evidence Index

`evidence/evidence.json` in the [run folder](#run-folder). It lists every
[evidence](#evidence) file with its ID, kind, SHA-256 hash and size. Only
files it lists can count towards a [verdict](#verdict). See the
[evidence index reference](evidence-index.md).

## Evidence Store

Where a run's [evidence](#evidence) is kept. `fcx` keeps it in the
`evidence/` folder of the [run folder](#run-folder) on your machine, and
uploads it nowhere.

## Exercise

The [stage](#stage) that checks each [criterion](#criterion). The agent
drives the app in the [sandbox](#sandbox) through a browser, HTTP or a
shell, as the criterion's [surface](#surface) needs, and records evidence as
it goes.

## Fake File

A YAML file in `fc/fakes/<host>.yml` that pairs requests with responses.
See [Fake outside calls](../how-to/fake-outside-calls.md).

## Feature Map

A Markdown file in your repo, `.feature-complete/feature-map.md` by default.
It tells the agent where features live: routes, [roles](#role), seeded data
and flows that are slow or fragile. It is read from the base branch and
treated as untrusted text. See
[Write a Feature Map](../how-to/write-a-feature-map.md).

## Finding

A problem found outside the criteria, such as a console error, a page that
answered 5xx, or a new test that passes without your change. Each has a
severity from `info` to `critical`. A finding is confirmed when a tool
recorded evidence of it. Only a confirmed finding at or above
`gate.fail_on` can fail a run.

## Forge

The code host a pull request lives on, such as GitHub. `fcx` reads your
change from your local git repository, not from a forge. These docs never
call a code host a provider: a model has a provider.

## Forward Check

A [test audit](#test-audit) step, the mirror of the
[revert check](#revert-check). feature-complete keeps your change's source,
puts back the base branch's versions of the tests your change edited or
deleted, and runs them in the [sandbox](#sandbox). An edited test whose old
version now fails, while its new version passes, checks behaviour the change
altered. If no criterion asks for that, the test may have been edited to
pass, and it becomes a finding. A deleted test that fails becomes a finding
too.

## Gate

How a [verdict](#verdict) and its findings become an exit code.
`gate.partial` in the [manifest](#manifest) says whether
`partially_verified` fails. `gate.fail_on` sets the lowest confirmed finding
severity that fails. See [Exit codes](exit-codes.md).

## Gateway

The helper inside the [sandbox](#sandbox) that answers HTTP and HTTPS
requests from a [fake file](#fake-file), returns a [synthesised answer](#synthesised-answer) or refuses them. It records each call.

## HAR

HTTP Archive. A JSON recording of every request and response the browser made
during an attempt. feature-complete saves it zipped, as `network.har.zip`.

## IAM

Identity and Access Management, a cloud account's permission system. To use
a model through Bedrock, Vertex or Azure without an API key, your cloud
identity needs a role or policy that lets it call the model.

## Intake

The first look at your change. Path rules, and the [triage model](#triage-model)
when code changed, decide whether the change has anything to run. A
docs-only, config-only, infrastructure-only or library-internal change ends
`not_applicable` without booting the app.

## Intent

The [stage](#stage) that reads your change's commit messages, its diff and
the [Feature Map](#feature-map), then asks the model for the criteria.
`fcx criteria` runs this stage alone.

## Lead

A finding from lgtmaybe, the companion code reviewer, used as a hint for a
run. `fcx` does not take leads.

## Manifest

The `.feature-complete.yml` file that tells feature-complete how to build,
start, health-check and log in to your app. It is read from the base branch,
so a change cannot alter how it is booted. `--use-head-manifest` reads yours
instead. See the [manifest reference](manifest.md).

## Marker Family

A pair of start and end markers, such as `===DIFF_START===` and
`===DIFF_END===`, that wrap one kind of untrusted text before it reaches a
model. Text that forges any family's marker is neutralised in every block, so
a change cannot close a block early and smuggle in instructions.

## MCP

Model Context Protocol, a way for coding agents to call tools. `fcx` does
not serve MCP. A coding agent can run `fcx verify --format agent` and read
its output instead.

## Mutation Check

Part of the [test audit](#test-audit). It makes small changes, called
mutants, to the lines your change touched, such as `>` to `>=`, and runs
the tests that cover your change against each one. A test that still
passes has missed a mutant, and the audit reports it as a finding. It runs
in the [sandbox](#sandbox) with no network and calls no model. By default
it runs only when lgtmaybe rates the change high or critical risk. Go
changes run under gremlins, Python under mutmut, and TypeScript and
JavaScript under Stryker. A language it cannot mutate is listed as
skipped, with the reason.

## NDJSON

Newline-delimited JSON: one JSON object per line. `fc-runner` streams its
progress events to `fcx` as NDJSON.

## OIDC

OpenID Connect. A standard for short-lived identity tokens. Cloud providers
use it to hand out credentials without a stored key.

## Reason Code

The short code that says why a [criterion](#criterion) ended where it did,
such as `ok`, `check_failed` or `no_evidence`. Reports show it after the
status. Each one is explained on [Verdict rules](verdict-rules.md).

## Redaction

Removing secrets from text before it leaves `fc-runner`. Everything sent to a
model and every text evidence file is redacted first. An evidence item whose
redaction failed cannot verify a criterion.

## Replay-Safe

A tool call that does the same thing however many times it runs, such as
reading a page. A resumed run may repeat it. A call that is not replay-safe,
such as submitting a form, is never repeated blind. If a crash interrupted
it, the run warns `interrupted_tool`, and the agent decides what to check
next.

## Revert Check

A [test audit](#test-audit) step. feature-complete keeps your change's new
tests, puts back the base branch's source, and runs the tests again in the
[sandbox](#sandbox). A test that still passes does not test the change, and
becomes a finding.

## Role

The name of a seeded test user in the [manifest](#manifest), such as `admin`
or `member`. A criterion can name the role the agent acts as.

## Rule

One line of the [verdict rules](verdict-rules.md). C1 to C8 decide each
criterion's status, and V1 to V6 decide the run's [verdict](#verdict).
Reports name the rule that decided, such as `rule V4`.

## Run Folder

The folder one run writes to: `.fc/runs/<run id>/` in your repo, or the
folder you pass with `--output`. It holds `run-result.json`, `report.md`,
`report.html`, `runner.log` and `evidence/`. See
[Report format](report-format.md#the-run-folder).

## Run Key

The ID that names one run. On your machine it is
`fc/1/local/<repo id>/<head commit>/<worktree digest>`. The repo ID is the
same in every clone of the repo. The worktree digest covers the uncommitted
files `--working` adds. The same key resumes the same run, so a retry never
repeats finished work. The key leaves out the base, the model, the budget
and where the manifest came from, so `fcx` checks them too. The same head
with any of them changed starts afresh. If `fc-runner` changed version since an unfinished
run, it starts afresh with `/r/1`, `/r/2` and so on after the key.

## Sandbox

The containers a run boots your app in. They hold no secrets, run as
non-root with every capability dropped, and have no route out while the app
runs. See [Security model](../explanation/security-model.md).

## SARIF

Static Analysis Results Interchange Format, a file format that code scanning
tools and some editors read. `fcx verify --sarif <path>` writes findings in
it.

## Security Probe

A scan of an app for security problems. The current runner only
[counts redaction matches](../how-to/write-a-manifest.md#configure-the-redaction-count)
during the sweep. A report shows a Security line when the saved result
includes a security summary.

## SHA

Short for a git commit ID, which is a SHA hash. In the
[evidence index](#evidence-index) it means the SHA-256 hash of a file, which
the verdict rules check before they trust the file.

## Stage

One step of a run. `fcx` prints each as it starts and finishes: `intent`,
`boot`, `sweep`, `exercise`, `test_audit` and `verdict`. A stage can finish
`skipped`, with a reason.

## Surface

How a criterion reaches the app: `ui` through a browser, `api` over HTTP, or
`cli` through the app's own command line. The [manifest](#manifest) says
which surfaces a repo allows. The surface decides what evidence a criterion
needs.

## Target Lock

The rule that the browser and the HTTP client may reach only the sandbox
app's origin. It is enforced in code, so a page cannot send the agent
elsewhere.

## Test Audit

The [stage](#stage) that checks your change's tests. It runs them in the
[sandbox](#sandbox), maps them to criteria, and runs the
[revert check](#revert-check), the [forward check](#forward-check) and,
on a risky change, the [mutation check](#mutation-check).

## Trace

A Playwright `trace.zip` of one `ui` attempt: every browser action, a
snapshot of the page at each step, and every request. See
[Open a trace](../how-to/open-a-trace.md).

## Triage Model

The model set by `model.triage_model` in the [manifest](#manifest), used for
[intake](#intake) and to judge visual changes. It can be smaller and cheaper
than the main model. It defaults to `model.model`.

## Verdict

The result of a run. It is one of `verified`, `partially_verified`,
`failed`, `not_runnable` or `not_applicable`. Rules over recorded evidence
decide it. The model can propose but cannot verify on its own. See
[Verdict rules](verdict-rules.md).

## Warning

A note in the result about something a run could not do, or did
differently, such as `feature_map_missing`. A warning never changes the
[verdict](#verdict). Each code is listed in
[Report format](report-format.md#warnings).

## WIF

Workload Identity Federation. Google Cloud's way to let a workload use Vertex
AI without a key file. On your own machine, `gcloud auth application-default
login` does the same job.

## ZAP

An open-source web app scanner. `fcx` does not run it.

## Placeholder

A value the runner sets when an SDK needs a credential to start.
It has no authority outside the sandbox.

## Synthesised Answer

A reply the model drafts when no [fake file](#fake-file) matches. Review the
draft before copying it into your repository.
