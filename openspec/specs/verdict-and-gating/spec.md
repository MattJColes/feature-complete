# verdict-and-gating Specification

## Purpose

How proposed results and recorded evidence become criterion statuses, a run
verdict, an exit code, a check run and a commit status. Rules v3 are in
ADR 0009; this spec states what the code in `internal/core/verdict` must do.

## Requirements

### Requirement: Only valid evidence counts

The rules SHALL count an evidence item for a criterion only when its
`criterion_id` matches, it is listed in the index with a matching SHA-256 and
size, its `redaction` is not `failed`, its `captured_at` is inside its
attempt's window, and its `source` is `tool`. Every index item for the
criterion SHALL be a candidate, not only those the model cites.

<!-- anchor: verdict-and-gating.valid-evidence -->

#### Scenario: a photo from before the attempt
- **WHEN** a photo for criterion 1 was captured before attempt 1 started
- **THEN** it does not count toward criterion 1

### Requirement: Each surface needs its own kinds of evidence

A `ui` criterion SHALL need a photo after the last action and a video or
trace with at least one action. An `api` criterion SHALL need a network item
with at least one completed request to the sandbox origin. A `cli` criterion
SHALL need a `log` transcript.

<!-- anchor: verdict-and-gating.surfaces -->

#### Scenario: a UI claim with only a photo
- **WHEN** the model proposes `verified` for a `ui` criterion with a photo and no recording
- **THEN** the status is `unverified` by rule C5

### Requirement: Criterion rules C1 to C8 apply in order

The rules SHALL record the first matching rule and reason for each criterion.
Apply C1 (no attempt), C2 (failed check), C3 and C4 (proposed failure with
or without evidence), C5 (missing interaction or outcome proof), C6 (runtime
errors in the window), C7 (verified) and C8 (otherwise) in order. No rule
MAY promote an unverified proposal.

<!-- anchor: verdict-and-gating.criterion-rules -->

#### Scenario: interaction without the expected result
- **WHEN** a verified proposal has surface evidence but lacks a passing check for the expected result
- **THEN** C5 returns `unverified` with reason `missing_outcome_check`

#### Scenario: a failed check disputes a verified claim
- **WHEN** the model proposes `verified` and a valid check item has `outcome: fail`
- **THEN** the status is `unverified` by rule C2 with reason `check_disputed`

#### Scenario: a failed check fails the criterion
- **WHEN** the model proposes `failed` or `unverified`, or makes no proposal, and a valid check item has `outcome: fail`
- **THEN** the status is `failed` by rule C2 with reason `check_failed`

#### Scenario: a 5xx during a passing attempt
- **WHEN** the model proposes `verified` with sufficient evidence and the attempt's HAR has a 500 from the app
- **THEN** the status is `unverified` by rule C6

### Requirement: Run rules V1 to V6 decide the verdict

The rules SHALL decide `not_runnable` (V1: no manifest, boot failed, no model
credentials or no sandbox), `not_applicable` (V2), `not_runnable` (V3: nothing
attempted), `failed` (V4: a failed criterion or a confirmed finding at or
above `gate.fail_on`), `verified` (V5: every criterion verified) or
`partially_verified` (V6), in that order. Assumed criteria SHALL count like
stated ones.

<!-- anchor: verdict-and-gating.run-rules -->

#### Scenario: all verified but a confirmed high finding
- **WHEN** every criterion is verified and a confirmed `high` IDOR finding exists with `fail_on: high`
- **THEN** the verdict is `failed` by V4

### Requirement: The verdict stage gathers the facts the rules read

The runner's verdict stage SHALL measure SHA-256 and size for every indexed
file. Only the attempt whose proposal stands SHALL count. An uncaught page
error in its trace or a sandbox-origin 5xx in its HAR or HTTP exchanges
SHALL count as a runtime error in that attempt. Before applying the rules it SHALL number
findings from all stages starting at `f-1`.

<!-- anchor: verdict-and-gating.facts -->

#### Scenario: evidence is missing
- **WHEN** an indexed file is gone
- **THEN** it is omitted from measurements and its item does not count

#### Scenario: the evidence folder contains unexpected data
- **WHEN** an item is a link or an exchange exceeds its cap
- **THEN** the stage stops with an error because the runner wrote neither and the evidence cannot be trusted

#### Scenario: an uncaught error behind a passing claim
- **WHEN** the model proposes `verified` with sufficient evidence and the attempt's trace records a `pageError` event
- **THEN** the status is `unverified` by rule C6 with reason `runtime_errors`

#### Scenario: a 500 in a stale attempt
- **WHEN** attempt 1 saw a 500 and went stale, and attempt 2 passed cleanly
- **THEN** the 500 does not count against the criterion

### Requirement: The gate maps the verdict to exit codes and statuses

The verdict SHALL map to exit code, check conclusion and commit status as
ADR 0009's gate table says, with `gate.partial` choosing `failure` or a
neutral pass for `partially_verified`. The check run SHALL be named
`feature-complete` so branch protection can require it.

<!-- anchor: verdict-and-gating.gate -->

#### Scenario: a partial report
- **WHEN** the verdict is `partially_verified`
- **THEN** the terminal, agent, Markdown and HTML reports name the partial policy, distinguish unverified criteria from failures and explain how to retry in a new folder

#### Scenario: not runnable on GitHub
- **WHEN** the verdict is `not_runnable`
- **THEN** the check conclusion is `action_required` and the CLI exits 2

### Requirement: The post job re-runs the rules

The post job SHALL re-run the rules over the downloaded result and evidence
index and MUST refuse a result whose statuses or verdict differ, posting a
short failure notice instead. It SHALL refuse a `rules_version` it does not
know.

<!-- anchor: verdict-and-gating.recheck -->

#### Scenario: a tampered verdict
- **WHEN** an artifact says `verified` but its evidence gives `partially_verified`
- **THEN** nothing is posted except a notice that the result failed validation

#### Scenario: a tampered probe finding
- **WHEN** a probe finding cites an unknown item or one outside the probe's tool evidence
- **THEN** the post job refuses the report and posts only a validation notice

#### Scenario: a confirmed probe finding
- **WHEN** a security finding claims confirmation
- **THEN** it must name a route and cite a run-wide probe exchange on an allowed origin that matches the path and any stated method
- **AND** it may cite criterion-linked probe tool items as supporting evidence

### Requirement: The post job re-derives the facts the rules read

The post job SHALL measure every evidence file's SHA-256 and size, take each
attempt's window from the result's optional `attempt_windows` (contract
4.1), and decide C6's runtime errors from the bundle's traces, HAR files and
http exchanges with the readers `fc-runner` uses, kept in `internal/core`. It
MUST NOT take a hash, a runtime error or a gate field on trust, and SHALL
refuse a result without `attempt_windows` as one it cannot re-check.

<!-- anchor: verdict-and-gating.runtime-facts -->

#### Scenario: a hidden page error
- **WHEN** the result says criterion 1 is `verified` by C7 and its trace in the bundle records a `pageError` inside attempt 1's window
- **THEN** the post job reaches `unverified` by C6, refuses the result and posts a validation notice

#### Scenario: a result from a 4.0 runner
- **WHEN** a contract 4.0 result has no `attempt_windows`
- **THEN** the post job accepts its schema, refuses to post its verdict, and names the runner version in the notice

### Requirement: The post job recounts the mutation score from its record

The post job SHALL recount `tests.mutation` from the mutation test result
item, with a timed-out mutant killed and a not-viable one not counted. It
MUST refuse a result whose counts differ, whose `mutant-survived` findings
do not match the record's survivors line for line, or that claims a run or
a survivor with no record.

<!-- anchor: verdict-and-gating.mutation-score -->

#### Scenario: a hidden survivor
- **WHEN** the result says `mutants 6/6 killed` and the mutation record holds one survived mutant
- **THEN** the post job refuses the result and its notice names the mutation check

#### Scenario: a skipped check
- **WHEN** `tests.mutation.ran` is false and the bundle has no mutation record
- **THEN** the post job accepts the result

### Requirement: Outcome proof supplements interaction proof

Under rules 3, C5 SHALL require a valid passing check of the expected result and the existing surface evidence in the same deciding attempt. Missing proof MUST leave a verified proposal unverified with a reason naming the missing check. C2 MUST still consider every valid failed check, including those outside the model's citations. C6 MUST still prevent verification on runtime errors.

<!-- anchor: verdict-and-gating.outcome-proof -->

#### Scenario: HTTP content
- **WHEN** the Then requires a response value and the exchange returns 200
- **THEN** status alone cannot verify it and a passing body check can supply proof only on a successful response for the expected app origin, method, path and query

#### Scenario: Browser state
- **WHEN** the Then requires a selected option
- **THEN** navigation alone cannot verify it and a matching inspected property can supply outcome proof

#### Scenario: Command output
- **WHEN** the Then requires exported text
- **THEN** exit zero alone cannot verify it and a matching output check needs the expected exit code (zero by default)

#### Scenario: Worker completion
- **WHEN** the Then requires a completed job
- **THEN** submission alone cannot verify it and a check on the observed downstream effect can supply outcome proof

#### Scenario: A redaction marker contains the expected text
- **WHEN** the only match for `RED` comes from `[REDACTED]`
- **THEN** the check cannot prove the outcome
- **AND** a separate match entirely in visible output can still supply proof
