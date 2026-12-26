---
description: The verdict rules, version 3, that turn the model's proposals and the recorded evidence into each criterion's status, the run's verdict and the exit code.
---

# Verdict Rules

Rules version `3`. These rules decide every [verdict](glossary.md#verdict).
For each [criterion](glossary.md#criterion), the model proposes a status:
`verified`, `failed` or `unverified`. The rules then look at the recorded
[evidence](glossary.md#evidence) and decide. They can move a criterion away
from `verified`, never towards it. So a criterion is `verified` only when the
evidence backs it.

Each rule has an ID, and each criterion outcome has a reason code. The report
shows both, so you can see why a criterion ended where it did. Why rules
decide instead of the model is covered in
[Evidence and verdicts](../explanation/evidence-and-verdicts.md).

## Valid Evidence

An evidence item counts for a criterion only when all of these hold:

1. Its `criterion_id` is that criterion's ID.
2. It belongs to the criterion's last attempt, and its `captured_at` time falls inside that attempt, ends included.
3. It is in the [evidence index](evidence-index.md), and the file on disk still has the SHA-256 and size the index records.
4. Its [redaction](glossary.md#redaction) status is `applied` or `not_needed`, never `failed`.
5. A tool recorded it (`source` is `tool`). The model cannot add evidence.

The rules check every item the index holds for the criterion, not only the
ones the model cites. So the model cannot hide a failed check by leaving it
out. Evidence from an earlier attempt does not count, even if it looks good.

## Sufficient Evidence per Surface

A criterion needs the following kinds of evidence for the interaction that
its [surface](glossary.md#surface) needs.

| Surface | Required evidence |
|---|---|
| `ui` | A `photo` with `after_last_action: true`, plus a `video` or `trace` with `actions` of 1 or more |
| `api` | A `network` item with `requests_completed` of 1 or more |
| `cli` | A `log` item with `subkind: transcript`: the command, its output and its exit code |

A `ui` attempt records the photo, video, trace and request log itself. A
video over its [size cap](report-format.md#size-caps) is dropped, and the
trace still counts. A photo over its cap is dropped too. The attempt
carries on, but without that photo the criterion cannot end `verified`.
Without ffmpeg there is no video at all. The trace still counts then too,
and the result warns `evidence_dropped`. The rules do not change: a photo
and a trace with an action still show the interaction.

Rules v3 also require a passing check of the expected result. Intake fixes
the observation and comparison before exercise. The runner and post job
replay the same check on the saved observation from the same attempt.
HTTP proof must match the app origin, method, path and query. Body checks
need a successful response. A status alone cannot prove body contents. A command must
produce the expected output and exit with the expected code (zero by default).
A queue receipt alone cannot prove a job finished. If the tools cannot check the promise,
keep it unverified. Inspect the missing observation and retry with a
criterion that names a result the tools can measure.

## Criterion Rules

The rules run in order. The first one that matches decides.

| Rule | Condition | Status | Reason code |
|---|---|---|---|
| C1 | The criterion was never attempted | `unverified` | `not_attempted` |
| C2 | A valid `check` item has `outcome: fail`, and the model proposed `verified` | `unverified` | `check_disputed` |
| C2 | A valid `check` item has `outcome: fail`, and the model proposed anything else | `failed` | `check_failed` |
| C3 | Proposed `failed`, with at least one valid evidence item | `failed` | `model_failed` |
| C4 | Proposed `failed`, with no valid evidence | `unverified` | `no_evidence` |
| C5 | Proposed `verified` without interaction or outcome proof | `unverified` | `no_evidence` for missing interaction, else `missing_outcome_check` |
| C6 | Proposed `verified`, but the last attempt saw a runtime error | `unverified` | `runtime_errors` |
| C7 | Proposed `verified`, with sufficient evidence | `verified` | `ok` |
| C8 | Anything else, including no proposal | `unverified` | `model_unverified` |

C2 comes before C7, so a claim of `verified` never survives a failed check.
The model writes its own checks, and a check can be wrong. When the model saw
its check fail and still proposed `verified`, the rules cannot tell which one
is right. The criterion ends `unverified` with `check_disputed`, never
`verified`.

The runner and the planned post job use the same readers. They read page
errors from the Playwright trace and HTTP statuses from the HAR and
recorded exchanges. Only server errors from the sandbox count in a HAR.
The [run contract](run-contract.md#versioning) records the attempt window.

The readers limit both the archive and the selected entry to 64 MiB each.
An HTTP exchange has an 8 MiB limit. These are defaults to tune. A missing
or duplicate trace or HAR entry stops the check.

For C6, a runtime error is either of these, in the last attempt's evidence:

- an uncaught page error in its Playwright trace;
- a 5xx response from the app, in its request log (HAR) or in a request the `http` tool made.

A 4xx is not a runtime error, since a criterion may well expect a `404` or a
`422`.

### What Each Reason Code Means

| Reason code | What happened | What to do |
|---|---|---|
| `ok` | The evidence backs the claim | Nothing. Open the evidence if you want to see it |
| `check_failed` | A check the agent ran on a page or response failed | Open the failed `check` item and the item it checks. Fix the change, or the claim if the change is right |
| `check_disputed` | The model said it works, but its own check failed | Open the `check` item and the photo or response it checks. Decide which is right |
| `model_failed` | The model saw the change not do what it claims, and recorded evidence | Watch the video or open the trace, then fix the change |
| `no_evidence` | The claim, `verified` or `failed`, had no valid evidence behind it | Look in `report.html` for a file left out for size, or an item whose redaction `failed` |
| `runtime_errors` | It looked right, but the app threw a page error or a 5xx on the way | Open the trace or request log for the error, then fix it |
| `not_attempted` | The run never started this criterion | Read the `budget_exhausted` warning. See [Set a budget](../how-to/set-a-budget.md) |
| `model_unverified` | The model could not decide | Read the model's reasoning in `report.html`. Make the criterion clearer in your description, or add the route to your [Feature Map](glossary.md#feature-map) |

## Run Verdict

The run rules also run in order. The first one that matches decides.

| Rule | Condition | Verdict |
|---|---|---|
| V1 | The run could not start: one of the `not_runnable` reasons below | `not_runnable` |
| V2 | Intake found a change with nothing to run: one of the `not_applicable` reasons below | `not_applicable` |
| V3 | No criterion was attempted | `not_runnable`, reason `no_criteria_attempted` |
| V4 | Any criterion is `failed`, or a confirmed [finding](glossary.md#finding) is at or above `gate.fail_on` | `failed` |
| V5 | Every criterion is `verified` | `verified` |
| V6 | Anything else | `partially_verified` |

An [assumed criterion](glossary.md#assumed-criterion) counts like a stated
one. The report marks it `(assumed)`, so you can weigh it yourself.

`gate.fail_on` in the [manifest](glossary.md#manifest) defaults to `high`.
Only confirmed findings count. Today the
[baseline sweep](glossary.md#baseline-sweep) can raise a confirmed `high`
finding: a 5xx from a page or from a request a page made. So a run can be
`failed` with every criterion `verified`.

A 5xx the base branch gives too was not caused by your change, so it does
not fail the run. When the run has a base checkout, the sweep asks the base
build for the same page. If base also answers 5xx, the finding stays in the
report as `low` and unconfirmed, with rule `pre-existing`. A run with no base
checkout cannot tell, so every 5xx stays a confirmed `high` finding. Nor can
a run whose base build does not boot, or cannot answer for one 5xx. That
5xx stays a confirmed `high` finding too, and a `base_photos_missing`
[warning](report-format.md#warnings) says the check was skipped.

### Reasons

A `not_runnable` or `not_applicable` verdict always names its reason.

| Reason | Verdict | What it means | What to do |
|---|---|---|---|
| `no_manifest` | `not_runnable` | The base branch has no `.feature-complete.yml` | Run `fcx init`, then commit the manifest to the base branch. To try it first, pass `--use-head-manifest` |
| `manifest_invalid` | `not_runnable` | The manifest does not match its schema | Fix the field stderr names. See the [manifest reference](manifest.md) |
| `boot_failed` | `not_runnable` | A build, start, health check or setup step failed in the [sandbox](glossary.md#sandbox) | Run `fcx doctor` to see which step failed |
| `no_model_credentials` | `not_runnable` | No model is named, or the provider's key or cloud identity is missing or rejected | See [Connect a model](../how-to/connect-a-model.md) |
| `sandbox_unavailable` | `not_runnable` | Docker could not be reached, or `fc-runner` was not found, did not start, or stopped without writing a result | Start Docker, run `fcx doctor`, and read `runner.log` in the run folder |
| `no_criteria_attempted` | `not_runnable` | The run attempted no criterion | Read the run's warnings. The budget may have run out first, or the change gave no criteria |
| `docs_only` | `not_applicable` | The change touches documentation only | Nothing |
| `config_only` | `not_applicable` | The change touches repo tooling, such as CI or lint settings | Nothing |
| `infra_only` | `not_applicable` | The change touches infrastructure as code only | Nothing. The sandbox cannot deploy it |
| `library_internal` | `not_applicable` | The triage model found no effect a user or API client could see | Nothing. If it is wrong, describe the visible change in your commit message |

A finished run is kept and reused for the same [run key](glossary.md#run-key),
unless it ended `not_runnable`. After you fix something outside the change,
such as starting Docker, run `fcx verify` again. It starts that run again
from scratch.

## Worked Example

A change adds CSV export to an invoices page. The run has five criteria.

| Criterion | Proposed | Rule | Status | Why |
|---|---|---|---|---|
| `ac-1` | `verified` | C7 | `verified` | A photo after the export, and a video and trace of it |
| `ac-2` | `failed` | C2 | `failed` | A check found the CSV ignores the date filter |
| `ac-3` | `verified` | C2 | `unverified` | The model's own check of the response status failed (`check_disputed`) |
| `ac-4` | `verified` | C7 | `verified` | A request log with the export call |
| `ac-5` | `verified` | C5 | `unverified` | The model claimed success, but no photo was taken after the last action |

The sweep also raised a confirmed `low` accessibility finding. It is below
the default `gate.fail_on` of `high`, so it does not count.

V4 matches on `ac-2`, so the run is `failed` and exits 1. Without `ac-2` the
run would be `partially_verified` under V6, because `ac-3` and `ac-5` are
not `verified`.

## Gate

The verdict sets the exit code. The [Exit codes](exit-codes.md) page has the
detail.

| Verdict | Exit code |
|---|---|
| `verified` | 0 |
| `not_applicable` | 0 |
| `partially_verified` | 1, or 0 when the manifest sets `gate.partial: pass` |
| `failed` | 1 |
| `not_runnable` | 2 |

## Versioning

`run-result.json` records the version in `rules_version`. A change to any
rule bumps it. Version 2 added `check_disputed`: before it, a failed check
always failed the criterion. `fcx report` refuses a result from another
rules version.

The design behind these rules is in
[decision 0009](../decisions/0009-verdict-rules.md).

## Outside Calls

Neither `dependency_refused` nor `dependency_synthesised` changes the
[verdict](glossary.md#verdict). A 502 from the [gateway](glossary.md#gateway)
alone does not trigger C6. An error the app returns still counts.
