---
description: The versioned JSON contract between fcx and fc-runner - the run request, the NDJSON event stream, the run result, criteria and findings.
---

# Run Contract

`fcx` and `fc-runner` are separate programs on either side of the trust
boundary ([ADR 0001](../decisions/0001-split-along-the-trust-boundary.md)).
They talk only through the files and stream on this page. The JSON schemas in
[`schemas/`](https://github.com/MattJColes/feature-complete/tree/main/schemas)
are the source of truth. This page explains them.

| Piece | Direction | Schema |
|---|---|---|
| `run-request.json` | `fcx` to `fc-runner` | `run-request.schema.json` |
| Event stream on stdout | `fc-runner` to `fcx` | `run-event.schema.json` |
| `run-result.json` | `fc-runner` to `fcx` | `run-result.schema.json` |
| `evidence/evidence.json` | `fc-runner` to `fcx` | `evidence.schema.json` |
| A criterion, inside the request and result | both | `criterion.schema.json` |
| A finding, inside the result | `fc-runner` to `fcx` | `finding.schema.json` |

Worked examples live in
[`examples/contract/`](https://github.com/MattJColes/feature-complete/tree/main/examples/contract)
and [`examples/report/`](https://github.com/MattJColes/feature-complete/tree/main/examples/report).
CI validates every example against its schema.

## Launch

`fcx` writes `run-request.json` into the run directory, then starts:

```bash
fc-runner run --request <run dir>/run-request.json
```

The runner gets an allowlisted environment. Model credentials, the durable
runtime's settings and the container runtime socket pass through. Every
`*_TOKEN` variable, every [forge](glossary.md#forge) variable and every store
credential is dropped. The request itself never holds a secret.

`fcx map init` and `fcx doctor` start a tool instead: `fc-runner map init`
or `fc-runner doctor`, with `--request` last. A tool boots the head app but
calls no model, so it gets no model credential either. `fc-runner doctor`
writes `doctor.json`, checked against `doctor-report.schema.json`: one
check per boot step, login and photo, each `pass`, `fail` or `skip`. It is
local only and never posted.

Four operator settings also pass through. None of them is a secret.

| Variable | What it sets |
|---|---|
| `FC_REGISTRY_MIRRORS` | Comma-separated registry mirrors for the sandbox's image pulls. The build proxy lets their hosts through on top of `egress.build` |
| `FC_REGISTRY_CA` | A CA bundle the sandbox's builds trust, for a proxy or a private mirror |
| `FC_REQUIRE_GVISOR` | `1` to refuse to run without gVisor |
| `FC_SELF_CONTAINER` | The container `fc-runner` runs in, when it runs in one. The runner joins it to each run network it makes |

Two more settings are `fcx`'s own and stay with it:

| Variable | What it sets |
|---|---|
| `FC_RUNNER` | `host` starts `fc-runner` as a process beside `fcx`. `container` starts it in the release image, which sets `FC_SELF_CONTAINER`. `remote` uses the same image on a [trusted remote Docker engine](../how-to/run-on-a-mac.md#use-a-remote-docker-engine). The default is `container` on macOS and `host` elsewhere |
| `FC_REMOTE_DOCKER_GID` | Numeric group ID of the remote Docker socket. Required in remote mode. Stays on the host |
| `FC_RUNNER_IMAGE` | The image container mode runs. The default is `ghcr.io/mattjcoles/feature-complete` tagged with `fcx`'s version |

In container mode the runner's environment loses the variables that name
places on the host, such as `PATH`, `HOME`, `TMPDIR` and `DOCKER_HOST`, and
any credential file. See [Run on a Mac](../how-to/run-on-a-mac.md).

## Run Request

One JSON object. The main fields:

| Field | What it holds |
|---|---|
| `contract_version` | `MAJOR.MINOR`, currently `6.0` |
| `rules_version` | The [verdict](glossary.md#verdict) rules the runner must apply, currently `3` |
| `run_key` | The [run key](glossary.md#run-key) that names this run |
| `mode` | `local` for a worktree, `ci` for a pull request |
| `forge` | Where the pull request lives. Absent in local mode |
| `base`, `head` | The two revisions, each with a commit SHA |
| `change` | The pull request title, body and diff. All of it is untrusted |
| `workspace` | Where the base and head checkouts are |
| `manifest`, `manifest_source` | The parsed [manifest](glossary.md#manifest), and whether it came from `base` (always in CI) or `head` |
| `config_changed` | True when the pull request edits the manifest or [Feature Map](glossary.md#feature-map). The run uses the base copy and warns |
| `feature_map_path` | The base Feature Map copied into the workspace |
| `criteria` | Criteria to use instead of generating them, from `/fc criteria` or an earlier run |
| `rerun` | Sorted numbers of the criteria to check afresh. Requires `correction` |
| `correction` | The host receipt, retained results and evidence index entries for the other criteria |
| `leads` | lgtmaybe findings to check at runtime. Untrusted hints |
| `risk` | lgtmaybe's risk level for the head and where `fcx` read it. Absent means `unknown` |
| `model` | The model choice after flags. Never credentials |
| `budget`, `sandbox` | Limits and sandbox settings for this run |

### Correction receipts

Contract 6.0 reserves selective runs for GitHub pull requests within one
repository. The schema alone grants no permission to run. The host still
needs to check the writer, the comment and the source of the earlier run.
The repository workflow is opt-in. The normal comment job only checks
syntax. Never use a fork or the verification cache as a source.

Send the full list in `criteria`. Mark each changed or added entry with
`edited_by_author: true`. Set its expectation to `unsupported` until the
runner derives a fresh check. List its number in `rerun` once.

The receipt carries the repository, artifact, comment and writer IDs,
an expiry time and a replay key. It includes SHA-256 digests of the
original comment, effective inputs and parent bundle. It omits the raw
comment. The parent digest hashes the two binary SHA-256 sums of the
exact result and evidence index bytes, in that order.

Each unchanged criterion needs its original result in `retained` and
the entries it cites in `items`. Each item must match the criterion,
attempt and time window. Send empty lists if every criterion changed.
The receipt holds no files. Check the files against the index and
replay the verdict rules before relying on a result.

### GitHub correction workflow

The repository uses `fc-correction.yml` for a controlled trial. Leave
`FC_CORRECTIONS` unset outside an approved trial. The trial uses model
calls. The separate `correction-proof.yml` rehearsal uses scripted replies,
two fresh jobs and a synthetic artifact. It posts no result.

1. For a budgeted trial, set the repository variable `FC_CORRECTIONS` to
   `enabled`. Dispatch `fc-correction.yml` from the default branch with
   `pr` and the exact `head_sha`. Wait for a successful checked report.
2. Post a new comment starting with `/fc criteria`. Give the whole list
   in order. Write one line per entry, such as
   `1. [api] Given an invoice | When I export | Then I get a CSV`.
   Keep every unchanged line intact. Never include secrets.
3. Check the report for the author edit and fresh proof. The workflow
   checks the writer, inputs and original files again. A changed base,
   head, title, description or workflow revision needs a fresh parent.

The post job updates the check before the summary. It reads the summary
back and compares it to the receipt. A missing, replaced or duplicate
summary blocks reuse. If the summary cannot be confirmed after an accepted
check, the same job looks once for
an exact, completed GitHub Actions check on this head and run. It can
accept a matching summary or update the unchanged parent comment by ID.
It never creates a second comment or repeats verification. If the job
itself stops, compare the check and comment links before starting a fresh
parent. Never rerun the job.

A duplicate or cancelled delivery cannot start another attempt. Check
the Actions history before posting a new comment. A newer queued edit
can replace a pending one. The host refuses incomplete history, more
than 1,000 workflow runs in 15 days or too little retention time.
It reserves a day for the jobs and needs a full day for the new files.

To roll back, unset the variable and cancel any pending trial runs.
Keep the old report with its original binaries. Never resume a contract
6 journal with an older runner. The ordinary verification path stays
separate.

## Event Stream

`fc-runner` writes one JSON object per line on stdout, as NDJSON. Logs go to
stderr, never stdout. Each event has an envelope:

```json
{"contract_version": "6.0", "run_key": "fc/1/...", "seq": 3, "ts": "2026-12-14T09:00:51Z", "type": "stage_finished", "data": {}}
```

`seq` goes up by one per event. After a resume it carries on from the last
recorded event, and earlier events may be sent again with the same `seq`.
The event types are:

| Type | When |
|---|---|
| `run_started` | First, at every start |
| `run_resumed` | Right after `run_started`, when the runner picks up a run with saved progress. `recovery_attempt` says how many times the run has been recovered after it was stopped or crashed |
| `stage_started`, `stage_finished` | Around each stage, in this order: intent, boot, sweep, exercise, test audit, verdict. The security probe stage is planned and not run yet |
| `criteria_proposed` | When the intent stage has the criteria, before any exercise event |
| `attempt_started`, `attempt_finished` | Around each attempt at one criterion. `attempt_finished` lists the [Feature Map](glossary.md#feature-map) entries the agent was given as `feature_entries` |
| `evidence_recorded` | After each attempt, one per item the attempt wrote. Sweep and test audit items are only in the evidence index |
| `finding_recorded` | In the verdict stage, one per finding in the result |
| `budget` | Before each criterion and once after the last, with the minutes and estimated spend used so far |
| `warning` | Something the result will also list, such as `config_changed` |
| `run_finished` | Last, with the verdict |

Events are progress only. `fcx` shows them, but never decides anything from
them. The result file is the record.

## Run Result

`fc-runner` writes `run-result.json` and `evidence/evidence.json` on every
exit path except a crash, then exits 0. A runner that fails to start the app
still writes a result: `not_runnable` with reason `boot_failed`. So does a
runner with no model credentials, with reason `no_model_credentials`. A non-zero
runner exit means the runner itself failed. When it reports a failure of its
own, such as a run that passed its recovery limit, it exits 3, and with no
result `fcx` reports `not_runnable` with reason `sandbox_unavailable`. Any
other exit, such as a panic's 2 or a signal, is a crash. A crash after
`run_started` leaves the run's saved progress in place, so `fcx` writes no
result and the next start resumes the run.

The main fields:

| Field | What it holds |
|---|---|
| `verdict`, `verdict_rule` | The run verdict and the rule (`V1` to `V6`) that chose it |
| `reason` | Why a run is `not_runnable` or `not_applicable` |
| `gate` | Exit code, check conclusion and commit status |
| `criteria` | One result per [criterion](glossary.md#criterion): the criterion, the model's `proposed_status`, the final `status`, the `rule` (`C1` to `C8`), a `reason_code`, attempts and evidence IDs |
| `findings` | Every [finding](#finding) |
| `tests`, `sweep`, `security` | The test audit, baseline sweep and security probe summaries. The probe is planned, so `security` is absent for now |
| `model` | The provider and models that answered. Shown in the report |
| `usage` | Minutes, calls, tokens and estimated spend. For budgets and the operator only. Never posted |
| `outside_calls` | Up to 200 calls with host, answer, status and evidence ID. `omitted` counts later calls. `fake_files` names the files used and flags changed ones |
| `warnings` | Coded warnings, such as `config_changed`, `budget_exhausted` or `redaction_failed` |
| `resumed` | How many times the run recovered after it was stopped or crashed. Left out when it never was |
| `evidence_index` | Always `evidence/evidence.json`, described in [Evidence index](evidence-index.md) |

The post job does not trust the result. It validates it against the schema,
checks every evidence file, runs the [verdict rules](verdict-rules.md) again
and refuses the result if they disagree.

## Criterion

A criterion has an `id` (`ac-1`, `ac-2`), a `number`, `given`, `when` and
`then` text, a [surface](glossary.md#surface) (`ui`, `api` or `cli`) and a
`risk` (`low`, `medium` or `high`). Its `source` is `stated` when the pull
request says it, or `assumed` when the model inferred it. A stated criterion
keeps the `quote` it came from. `route` and `role` say where to start and
which test user to act as.

## Finding

A finding is a problem found outside the criteria. Its fields match
lgtmaybe's review finding, so a finding with a `path` and `line` converts to
one by dropping the extra fields.

| Field | Meaning |
|---|---|
| `id`, `title`, `body` | Identity and description |
| `severity` | `info`, `low`, `medium`, `high` or `critical` |
| `category` | Such as `security`, `runtime`, `accessibility`, `visual` or `tests` |
| `source` | The stage that found it: `exercise`, `sweep`, `test_audit` or `probe` |
| `rule` | The check that fired, such as `idor` or `revert-check-pass` |
| `confirmed` | True only when a tool replayed the problem and saw it again |
| `evidence_ids` | The evidence that shows it |
| `path`, `line`, `side`, `anchor` | Where in the diff, as in lgtmaybe |
| `route`, `criterion_id` | Where in the running app, for a runtime finding |
| `failure_scenario`, `suggestion`, `confidence` | As in lgtmaybe |

A finding anchors to a line, a route or a criterion. An unconfirmed finding
never fails the [gate](glossary.md#gate). A probe finding that is not
confirmed is reported at `info`.

The post job checks that each item a probe finding cites came from a tool
in that stage. A confirmed probe finding must name a route and cite a
recorded HTTP exchange on a sandbox origin. The path must match, as must
the method if given. Items linked to a criterion can support the finding
but cannot confirm it. The post job reads the files without sending requests.
If a check fails, it posts a validation notice and withholds the report.

## Versioning

`contract_version` is `MAJOR.MINOR`. A new optional field bumps the minor
version. Any other change bumps the major version. Each side refuses input
with a different major, naming both versions. Within one major, unknown fields
are ignored, so `fcx` 2.0 accepts a result written as 2.4. Version 2.0 added
the `check_disputed` reason code, which a 1.x reader would refuse.

Version 6.0 pairs `rerun` with a correction receipt. A 5.x reader could
ignore the receipt, so the two versions cannot share a run. Export old
reports and finish saved runs on the original pair. Upgrade the host,
runner and post workflow together. Start with a new full run. To roll
back, restore the old pair, workflow and saved runs. Never resume a
6.0 run with a 5.x runner.

Version 3.0 adds `outside_calls` and two warning codes. `dependency_refused`
names hosts the [gateway](glossary.md#gateway) could not answer.
`dependency_synthesised` names hosts answered by the model. Affected criteria carry `synthesised: true`. A 3.0 reader
rejects 2.0 results.

Version 5.0 requires rules 3 and an `expected` observation per criterion.
Use `unsupported` when the tools cannot check the result. Export reports
before upgrading. Finish saved runs with the original host and runner.
Upgrade both binaries and the post workflow together. Start new runs.
To roll back, restore all three. A 5.0 reader rejects every 4.x result.

Earlier contracts had the following compatibility rules.

Version 4.0 adds `provider` to the allowed values of `answered_by` for
test sign-in. A 4.0 reader rejects 3.0 results.

Version 4.1 adds optional `attempt_windows` to each criterion result. Each
entry gives the attempt's `number`, `started_at` and `finished_at`. The
runner records the attempt whose proposal stands. The count in `attempts`
includes stale attempts too. An unattempted criterion has no window.

A 4.0 result still loads. Without a window the post job cannot independently
check which evidence belongs to an attempted criterion.

Version 4.2 adds the optional `tests.forward_check`. It says whether the
base versions of the edited and deleted tests ran against the change, and
lists those that failed.

Version 4.3 adds two optional fields for the mutation check. The request's
`risk` holds lgtmaybe's risk level for the head (`unknown`, `low`,
`medium`, `high` or `critical`) and its `source`. The result's
`tests.mutation` says whether the check ran, counts the mutants it ran,
killed, let survive, timed out and left unrun, and gives any skip or stop
reason. `partial` is true when the check stopped early, at its time limit
or the run's budget, and kept the results it had. `skipped_languages`
names the languages the change touched that the check has no tool for. A
4.2 document still loads, with the risk read as `unknown`.

Version 4.4 adds two optional lists to the result. `security.excluded`
lists the route patterns that matched. Each entry in `security.skipped`
names the `check`, the `reason` it did not run and the `route` if it
applies to one route. A 4.3 result still loads with neither list.

Version 4.5 adds optional `manifest.parallelism` to the request. It limits
how many criteria can run at once. A 4.4 request without this field runs
one at a time.

Both binaries do this through the Go package
[`internal/contract`](https://github.com/MattJColes/feature-complete/tree/main/internal/contract).
It holds the Go types for every document on this page and embeds the schemas
from `schemas/`. `CheckVersion` compares a version with the build's own, and
`Validator.Validate` checks a document against its schema. A document from a
newer minor is still checked against every rule the build knows. Only its
unknown fields are let through.

## Paths

Every evidence path in a result or evidence index is relative and resolves inside the
run directory's `evidence/` folder. `fcx` refuses a result with an absolute
path, a `..` segment, or a symlink that leaves `evidence/`.

## Test Sessions

A `token` login reads one session per role from the simulated provider or
from the output of `auth.command`. The latter must match
`schemas/sessions.schema.json`. The result records the answer as `provider`
for simulated sign-in calls. It carries no session values.
