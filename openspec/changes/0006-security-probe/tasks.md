# Phase 3 Tasks: The Security Probe

**Deferred beyond 1.0 ([#277](https://github.com/MattJColes/feature-complete/issues/277)).**
Keep the passive sweep count and warning. Tasks 68 to 74 and 76 to 79
remain open for the planned checks in ADR 0013. Existing contract fields
and report fixtures do not establish that a probe ran. Tasks 75 and 80
have no comparison results. The separate team evaluation stays in #290.

One task per pull request, in order. Start each with its acceptance test and
watch it fail. Every probe request goes to the sandbox only, through the
target lock. Keep forge tokens in `fcx`.

Numbering carries on from the mutation testing list, which holds 58 to 67.
If another change takes these numbers first, renumber this list before
starting. Requirements marked "(delta)" are in this change's `specs/`
folder. Fold each into its living spec, with its anchor, in the task that
builds it. The living `security-probe` requirements get their anchors in the
task named beside them.

Tasks 68 to 75 belong to baseline and 76 to 80 to standard. Phase 4
implementation can proceed independently. Defer complex or human-led
verification and the stored benchmarks in tasks 75 and 80 to
[final acceptance](../../../plan/README.md#final-acceptance).

## 68. Contract 4.4 and the Test User's Account

- **Side:** shared (`internal/contract`, `schemas/`)
- **Spec:** run-contract, "Contract 4.4 carries the probe's scope and skips" (delta); manifest-and-boot, "A test user may name its account" (delta)
- **Outputs:** optional `account` on `auth.users` entries; `security.public_paths`, route globs that are meant to answer with no session; result `security.excluded` (route globs that matched) and `security.skipped` (check and reason); `Version = "4.4"`; updated `examples/`.
- **Acceptance test:** a 4.3 result reads with no `excluded` or `skipped`; a manifest with two users in one account, one with two accounts and one with `public_paths` all validate; `scripts/validate_examples.py` passes.
- **Docs:** regenerate `docs/reference/manifest.md` and `docs/reference/run-contract.md`.

- [ ] 68.1 Red
- [ ] 68.2 Green
- [ ] 68.3 Docs

## 69. Probe Targets

- **Side:** fc-runner (`internal/runner/probe`)
- **Spec:** security-probe, "The probe is scoped to changed routes" (anchor here)
- **Inputs:** a diff, exercise HAR files and an OpenAPI document, each with changed and unchanged routes.
- **Outputs:** `Targets(diff, hars, openapi, cfg) ([]Target, []Excluded)`, where a target is a method, a path template and the recorded requests that hit it. The sweep's `Routes` covers GET only; this covers every method. Targets the lock refuses are dropped before they are returned.
- **Acceptance test:** a table: a route only in the diff, only in a HAR, only in OpenAPI, an unchanged route, a route matching `exclude_paths`, a path with `..`, a path on another origin. Excluded routes come back named, never silently dropped.

- [ ] 69.1 Red
- [ ] 69.2 Green

## 70. Probe Stage and the Native Replayer

- **Side:** fc-runner (`internal/runner/probe`, `internal/runner/live`, `internal/runner/stages`)
- **Spec:** security-probe, "Every probe request stays inside the sandbox" (anchor on the replayer), "Only replayed findings are confirmed" (anchor here); "An interrupted unsafe replay is not repeated" (delta); durability, "Tools declare a replay class"
- **Outputs:** the probe stage between sweep and verdict as a durable step; a `Replayer` that sends a recorded request with a changed session, header or origin through the target-locked client, redacts the exchange and writes it as evidence; `Confirm`, which replays a candidate once more and keeps it only when the issue shows again; `level: off` skips the stage and the report says so; `security.routes_probed`.
- **Acceptance test:** a replay to another origin is refused before it is sent; an unsafe replay killed mid-flight is reported `interrupted` and not sent again on resume; a candidate that does not reproduce is `info`, `confirmed: false`; an evidence item whose redaction failed confirms nothing.
- **Docs:** `docs/explanation/how-a-run-works.md` (the stage list).

- [ ] 70.1 Red
- [ ] 70.2 Green
- [ ] 70.3 Refactor with the sweep's HTTP path
- [ ] 70.4 Docs

## 71. Passive Response Checks

- **Side:** fc-runner (`internal/runner/probe`, `internal/runner/stages/sweep`)
- **Spec:** security-probe, "Baseline checks are deterministic replays" (anchor on the check table)
- **Inputs:** a testdata app with a changed route per rule and a clean twin of each.
- **Outputs:** rules `security-headers`, `cookie-flags`, `cors-reflects-origin` (one replay with a foreign `Origin` header), `secret-in-response` and `stack-trace-in-response`. Each rule states its default severity as a default to tune. The sweep's redaction count and its `probe_tool_missing` warning go; that warning now fires only at `standard`.
- **Acceptance test:** each seeded route raises exactly its rule with the exchange cited; each clean twin raises nothing; a secret in a response never reaches a finding's text unredacted.

- [ ] 71.1 Red: seeds and clean twins
- [ ] 71.2 Green
- [ ] 71.3 Remove the sweep's passive count

## 72. Missing Auth Check

- **Side:** fc-runner (`internal/runner/probe`)
- **Spec:** security-probe, "Baseline checks are deterministic replays"; "Public paths skip the auth check" (delta)
- **Inputs:** a route that serves data with no session, a route that redirects to sign-in, a route that answers 401, and a route that matches `security.public_paths`.
- **Outputs:** rule `missing-auth`: a recorded signed-in request replayed with no session, flagged when the answer is a success and its body matches the signed-in answer once volatile fields are dropped. Routes matching `public_paths` are skipped by name.
- **Acceptance test:** only the first route raises `missing-auth`; the public route appears in `security.skipped` with its reason.

- [ ] 72.1 Red
- [ ] 72.2 Green

## 73. Cross-User Access (IDOR)

- **Side:** fc-runner (`internal/runner/probe`, `internal/runner/auth`)
- **Spec:** security-probe, "Baseline checks are deterministic replays"; "Cross-user access needs two accounts" (delta)
- **Inputs:** the export example from the spec: `/api/invoices/export?account_id=B` that returns B's rows to a member of A; a control that answers 403.
- **Outputs:** rule `idor`: each recorded request of a user in account A replayed with the session of a user in account B, flagged when B gets A's data. The red test decides and records the matching rule. A manifest with no second account puts `idor` in `security.skipped` with reason `one_account`.
- **Acceptance test:** the seed raises `idor` citing both exchanges; the control raises nothing; a one-account manifest skips with its reason and never reports a pass.

- [ ] 73.1 Red
- [ ] 73.2 Green

## 74. Report and Post Job

- **Side:** fcx (`internal/core/render`, the post job)
- **Outputs:** the security line in `report.md`, `report.html` and text output, with routes probed, excluded and skipped checks; the post job validates the probe's findings and cited items like any other stage's; `README.md` and `AGENTS.md` describe what the probe does at each level.
- **Acceptance test:** golden reports for a clean probe, a confirmed `idor`, an unconfirmed candidate and `level: off`; a tampered probe finding is refused by the post job.
- **Docs:** `docs/reference/report-format.md`, `docs/how-to/read-a-report.md`, a how-to for `security` in the manifest.

- [ ] 74.1 Red
- [ ] 74.2 Green
- [x] 74.3 Docs

## 75. Baseline Bench Cases and Gate Re-Score

- **Side:** `MattJColes/feature-complete-bench`, `plan/phase-3-gate.md`
- **Outputs:** new versioned cases: one seed per baseline rule and one clean control per seed, using the finding-rule case field from task 67. Then the registered Phase 3 sample re-scored with the probe on, with probe findings on correct changes counted and listed. The re-score gets its own registration section in the gate record, written before the verifier runs, as earlier releases did.
- **Acceptance test:** every seed raises its rule and no control raises any; the gate record states the false failure rate with and without the probe, and lists which checks were skipped on the sample and why.

- [ ] 75.1 Cases
- [ ] 75.2 Stored run and `RESULTS.md`
- [ ] 75.3 Register the re-score
- [ ] 75.4 Re-score and gate record

## 76. Spike: ZAP and nuclei at Pinned Versions

- **Side:** spike (`spikes/probe-scanners/`)
- **Outputs:** for ZAP 2.17.1 and nuclei v3.11.1 with no network: the automation plan and flags from ADR 0013 working against a testdata app; whether either tries to reach any host but the target; run time and image size on one changed route; what each writes when stopped mid-run.
- **Acceptance test:** the record answers all four for both tools with the commands that showed each. Where a tool cannot meet ADR 0013, the ADR is updated before task 78.

- [ ] 76.1 Spike and record
- [ ] 76.2 Update ADR 0013 if needed

## 77. Scanner Images

- **Side:** release and runner (`internal/runner/sandbox`)
- **Spec:** security-probe, "Standard adds ZAP and nuclei on the changed routes" (anchor on the pins)
- **Outputs:** ZAP and nuclei images pinned by digest in `fc-runner` at build time, following the mutation tools image (ADR 0016); pulled only at `standard`; `probe_tool_missing` when a pull or start fails.
- **Acceptance test:** a Docker test pulls each image, checks its digest and refuses another; a `baseline` run pulls neither.

- [ ] 77.1 Red
- [ ] 77.2 Green

## 78. ZAP Adapter

- **Side:** fc-runner (`internal/runner/probe`)
- **Outputs:** the automation plan from the targets (no spider, anchored `includePaths`, `requestor` or `openapi` seeds, one `activeScan` with `defaultThreshold: Off` and listed rules); SARIF and JSON output parsed into candidates; each candidate through `Confirm`.
- **Acceptance test:** the spec's SQL injection seed on `POST /api/invites` is confirmed by replay; a ZAP alert that does not reproduce stays `info`; ZAP never requests a path outside the targets.

- [ ] 78.1 Red
- [ ] 78.2 Green

## 79. nuclei Adapter

- **Side:** fc-runner (`internal/runner/probe`)
- **Outputs:** a HAR or OpenAPI subset of the targets; nuclei with `-l`, `-im`, `-duc`, `-ni`, `-rl`, `-timeout` and `-jsonl`, never `-pd`, `-ai` or `-uc`; JSONL parsed into candidates; each through `Confirm`.
- **Acceptance test:** a seeded injection is confirmed; a template that needs interactsh is skipped; a test fails if any forbidden flag appears in the command line.

- [ ] 79.1 Red
- [ ] 79.2 Green

## 80. Standard Bench Suite

- **Side:** `MattJColes/feature-complete-bench`
- **Outputs:** a `security-standard` suite with seeds only the scanners catch and their controls, with minutes reported beside accuracy.
- **Acceptance test:** bench's own tests score a confirmed scanner finding on a seed as correct and any confirmed finding on a control as wrong.

- [ ] 80.1 Cases
- [ ] 80.2 First stored run and `RESULTS.md`
