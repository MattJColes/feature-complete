---
description: The exact rules that turn proposed criterion results and recorded evidence into the final verdict, version 3.
---

# 0009: Verdict Rules, Version 3

- **Status:** accepted
- **Date:** 2026-12-14
- **Rules version:** `3`

## Context

[0006](0006-verdict-from-rules-over-evidence.md) says rules over evidence
decide the [verdict](../reference/glossary.md#verdict). This record states the
rules precisely enough to implement and test. The reference page
[Verdict rules](../reference/verdict-rules.md) is the reader's version.

## Decision

### Inputs

- Each [criterion](../reference/glossary.md#criterion) with its `surface`
  (`ui`, `api`, `cli`) and `assumed` flag.
- Each proposal: `proposed_status`, `evidence_ids`, `reasoning`.
- The evidence index (`evidence.json`).
- The findings, each with `severity` and `confirmed`.
- Run facts: boot outcome, stages completed, budget state, intake
  classification.
- Config: `gate.fail_on` (default `high`), `gate.partial` (default `fail`).

### Step 1: Valid Evidence

An evidence item counts for a criterion only when all of these hold:

1. Its `criterion_id` equals the criterion's ID.
2. It is listed in `evidence.json`, and the file's SHA-256 and size match.
3. Its `redaction` is `applied` or `not_needed`, never `failed`.
4. Its `captured_at` falls inside that criterion's attempt window.
5. It came from a tool, not from the model (`source: "tool"`).

Every item in the index for the criterion is a candidate, not only the IDs the
proposal cites, so the model cannot leave out a failed check. An item's window
is that of the attempt it names, both ends included.

### Step 2: Required Kinds per Surface

The valid items must show the interaction:

| Surface | Required |
|---|---|
| `ui` | a `photo` taken after the last action, and a `video` or a `trace` that records at least one user action (`actions` of 1 or more) |
| `api` | a `network` item with at least one completed request to the sandbox origin |
| `cli` | a `log` item of `subkind: transcript` with the command, its output and its exit code |

Rules v3 also require a passing check of the expected result. Intake fixes
the observation and comparison before exercise. The runner and post job
replay the same check on the saved observation from the same attempt.
HTTP proof must match the app origin, method, path and query. Body checks
need a successful response. A status alone cannot prove body contents. A command must
produce the expected output and exit with the expected code (zero by default).
A queue receipt alone cannot prove a job finished. If the tools cannot check the promise,
keep it unverified. Inspect the missing observation and retry with a
criterion that names a result the tools can measure.

### Step 3: Criterion Rules

Apply in order. The first rule that matches decides.

| # | Condition | Final status | Reason code |
|---|---|---|---|
| C1 | The criterion was never attempted (budget, interruption, skip) | `unverified` | `not_attempted` |
| C2 | A valid `check` item for the criterion has `outcome: fail` | `unverified` if proposed `verified`, else `failed` | `check_disputed` if proposed `verified`, else `check_failed` |
| C3 | Proposed `failed` and at least one valid evidence item | `failed` | `model_failed` |
| C4 | Proposed `failed` and no valid evidence | `unverified` | `no_evidence` |
| C5 | Proposed `verified` without interaction or outcome proof | `unverified` | `no_evidence` for missing interaction, else `missing_outcome_check` |
| C6 | Proposed `verified`, and the attempt window has an uncaught page error or a 5xx response from the sandbox origin | `unverified` | `runtime_errors` |
| C7 | Proposed `verified` with sufficient evidence | `verified` | `ok` |
| C8 | Anything else (`unverified` proposed, or no proposal) | `unverified` | `model_unverified` |

C2 runs before C7, so no claim of `verified` survives a failed check. No
rule turns `unverified` into `verified`.

C2 reads the proposal (rules v2). The model writes its own checks, so a
failed check proves only that the app and the model's assertion disagree.
When the model saw the check fail and still proposed `verified`, the rules
cannot tell which one is wrong, so the criterion ends `unverified` with
`check_disputed`. Dogfooding found the case: the model asserted invoice IDs 1
and 2, the app had already used them, and a working export was `failed`. When
the proposal is `failed`, `unverified` or missing, a failed check fails the
criterion as before. Counting only the checks a proposal cites was rejected:
a model talked out of its own failing check would then end `verified`.

### Step 4: Run Verdict

Apply in order:

| # | Condition | Verdict |
|---|---|---|
| V1 | No manifest, boot failed, no model credentials, or the sandbox could not start | `not_runnable` |
| V2 | Intake classified the change as docs-only, config-only, infrastructure-only or library-internal, and the runtime stages were skipped | `not_applicable` |
| V3 | No criterion was attempted | `not_runnable` |
| V4 | Any criterion is `failed`, or any confirmed finding has severity at or above `gate.fail_on` | `failed` |
| V5 | Every criterion is `verified` | `verified` |
| V6 | Otherwise | `partially_verified` |

`assumed` criteria count like stated ones. The report marks them so a
reviewer can discount them.

### Step 5: Gate

| Verdict | CLI exit | GitHub check conclusion | Commit status |
|---|---|---|---|
| `verified` | 0 | `success` | `success` |
| `not_applicable` | 0 | `neutral` | `success` |
| `partially_verified` | 1 (`gate.partial: fail`) or 0 (`pass`) | `failure` or `neutral` | `failure` or `success` |
| `failed` | 1 | `failure` | `failure` |
| `not_runnable` | 2 | `action_required` | `error` |

Exit codes 0, 1 and 2 match the product spec. `partially_verified` is not in
the spec's exit list, so it follows `gate.partial`. Exit code 3 is reserved
for a usage error or a failure of the tool itself, so CI can tell "the tool
broke" from "the change failed"; it is never a verdict.

## Consequences

- Every rule is a pure function with a table-driven test. The rule IDs (`C1`
  to `C8`, `V1` to `V6`) appear in the result so a reviewer can see which rule
  fired.
- A rule change bumps `rules_version`. The post job checks a result with the
  version it names, and refuses versions it does not know. Rules v2 changed
  C2 as above; its new reason code made run contract 2.0.
- `not_applicable` is a fifth verdict that the brief did not list. The product
  spec asks for it for docs-only and library-only changes.

## Sources

- Product spec, "Verification Pipeline" and "Outputs and Integrations"
  (Claude doc, revision 24).
- GitHub check run conclusions: <https://docs.github.com/en/rest/checks/runs>
- GitHub commit statuses: <https://docs.github.com/en/rest/commits/statuses>
