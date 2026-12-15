---
description: The rules, version 1, that turn the model's proposals and the recorded evidence into each criterion's status and the run's verdict.
---

# Verdict Rules

Rules version `1`. These rules decide every [verdict](glossary.md#verdict).
The model proposes a status for each [criterion](glossary.md#criterion), with
the [evidence](glossary.md#evidence) IDs it relied on. The rules then check
that evidence and decide. They can move a criterion away from `verified`,
never towards it. The reasoning behind this is in
[Evidence and verdicts](../explanation/evidence-and-verdicts.md), and the
decision record is [ADR 0009](../decisions/0009-verdict-rules.md).

Each rule has an ID. The result names the rule that fired, so a reviewer can
see why a criterion ended where it did. The post job runs the same rules again
on the artifact before it posts anything.

The rules live in `internal/core/verdict`, as pure functions with one table
test row per rule. A test runs them over the sample report and requires the
statuses and verdict it publishes.

## Valid Evidence

An evidence item counts for a criterion only when all five hold:

1. Its `criterion_id` is that criterion's ID.
2. It is in the [evidence index](evidence-index.md), and the file's SHA-256 and size match.
3. Its [redaction](glossary.md#redaction) status is `applied` or `not_needed`, never `failed`.
4. Its `captured_at` time falls inside the criterion's attempt window.
5. A tool recorded it. The model cannot add evidence (`source` is `tool`).

Every item in the index for the criterion is checked, not only the ones the
model cites. So the model cannot leave out a failed check. An item belongs to
one attempt, and its window includes both ends.

## Sufficient Evidence per Surface

A criterion has sufficient evidence when its valid items include the kinds
its [surface](glossary.md#surface) needs.

| Surface | Required evidence |
|---|---|
| `ui` | A `photo` taken after the last action, plus a `video` or `trace` that records at least one user action |
| `api` | A `network` item with at least one completed request to the sandbox origin |
| `cli` | A `log` item with `subkind: transcript` holding the command, its output and its exit code |

## Criterion Rules

The first rule that matches decides.

| Rule | Condition | Status | Reason |
|---|---|---|---|
| C1 | Never attempted: out of budget, interrupted or skipped | `unverified` | `not_attempted` |
| C2 | A valid `check` item has `outcome: fail`, and the model proposed `verified` | `unverified` | `check_disputed` |
| C2 | A valid `check` item has `outcome: fail`, and the model proposed anything else | `failed` | `check_failed` |
| C3 | Proposed `failed`, with at least one valid evidence item | `failed` | `model_failed` |
| C4 | Proposed `failed`, with no valid evidence | `unverified` | `no_evidence` |
| C5 | Proposed `verified`, without sufficient evidence | `unverified` | `no_evidence` |
| C6 | Proposed `verified`, but the last attempt saw an uncaught page error or a 5xx from the sandbox | `unverified` | `runtime_errors` |
| C7 | Proposed `verified`, with sufficient evidence | `verified` | `ok` |
| C8 | Anything else, including no proposal | `unverified` | `model_unverified` |

C2 comes before C7, so a claim of `verified` never survives a failed check.
The model writes its own checks, and a check can be wrong. So when the model
saw a check fail and still proposed `verified`, the criterion is `unverified`
with `check_disputed`. Open its evidence to see which one was right. Any other
proposal with a failed check is `failed`.

For C6 the runner reads only the attempt whose proposal stands. It counts an
uncaught page error from the attempt's Playwright trace, and any 5xx response
from the sandbox origin in its HAR or its `http` exchanges. A 4xx is not a
runtime error: a criterion may well expect a `404` or a `422`. An earlier
attempt that went stale does not count, even if it saw a 500.

## Run Verdict

The first rule that matches decides.

| Rule | Condition | Verdict |
|---|---|---|
| V1 | No manifest, boot failed, no model credentials, or the sandbox could not start | `not_runnable` |
| V2 | Intake found a docs-only, config-only, infrastructure-only or library-internal change and skipped the runtime stages | `not_applicable` |
| V3 | No criterion was attempted | `not_runnable` |
| V4 | Any criterion is `failed`, or a confirmed finding is at or above `gate.fail_on` | `failed` |
| V5 | Every criterion is `verified` | `verified` |
| V6 | Anything else | `partially_verified` |

An [assumed criterion](glossary.md#assumed-criterion) counts like a stated
one. The report marks it, so a reviewer can discount it.

A `not_runnable` result always carries a reason, such as `no_manifest`,
`boot_failed` or `no_model_credentials`. The full list is in the
`run-result` schema.

## Worked Example

The [sample report](https://github.com/MattJColes/feature-complete/tree/main/examples/report)
is a pull request that adds CSV export to an invoices page. It has five
criteria.

| Criterion | Proposed | Rule | Status | Why |
|---|---|---|---|---|
| `ac-1` | `verified` | C7 | `verified` | A photo and a video of the export |
| `ac-2` | `failed` | C2 | `failed` | A tool check found the date filter ignored |
| `ac-3` | `verified` | C7 | `verified` | A network item with the API call |
| `ac-4` | `verified` | C7 | `verified` | A network item with the export call |
| `ac-5` | `verified` | C5 | `unverified` | The model claimed success without the evidence a `ui` criterion needs |

The run also has a confirmed `high` finding from the
[security probe](glossary.md#security-probe). V4 matches on `ac-2` alone, so
the run is `failed`. It would still be `failed` without `ac-2`, because the
finding is at the default `gate.fail_on` of `high`.

## Gate

How each verdict becomes an exit code and a status on the
[forge](glossary.md#forge). The [Exit codes](exit-codes.md) page has the
detail.

| Verdict | Exit code | GitHub check conclusion | Commit status |
|---|---|---|---|
| `verified` | 0 | `success` | `success` |
| `not_applicable` | 0 | `neutral` | `success` |
| `partially_verified` | 1, or 0 with `gate.partial: pass` | `failure`, or `neutral` | `failure`, or `success` |
| `failed` | 1 | `failure` | `failure` |
| `not_runnable` | 2 | `action_required` | `error` |

## Versioning

The result records `rules_version`. A change to any rule bumps it. The post
job applies the version the result names, and refuses a version it does not
know.
