# Phase 4 Tasks: Mutation Testing on Changed Lines

One task per pull request, in order. Start each with its acceptance test and
watch it fail. Keep pull request code in the sandbox, forge tokens in `fcx`
and tool installs off the network.

Start no task here until the Phase 3 gate closes and the scale work makes
a triggered run affordable. Read [issue 186](https://github.com/MattJColes/feature-complete/issues/186) first: if its forward check has
landed, task 61 follows its tree layout.

Numbering carries on from Phase 3's task 57. If another Phase 4 change takes
those numbers first, renumber this list before starting. Requirements marked
"(delta)" are in this change's `specs/` folder. Fold each into its living
spec, with its anchor, in the task that builds it.

## 58. Trigger, Manifest and Contract 4.3

- **Side:** shared (`internal/core/mutation`, `schemas/`)
- **Spec:** cost-and-budget, "Mutation runs only on a risky change or on request" (delta); run-contract, "Contract 4.3 carries the risk level and the mutation summary" (delta)
- **Outputs:** `ShouldRun(cfg, risk) (bool, reason)`, which applies the block's defaults; the `tests.mutation` manifest block (`mode`, `max_mutants`, `timeout`, `lgtmaybe_author`); request `risk` and result `tests.mutation` in contract 4.3; updated `examples/`.
- **Acceptance test:** a table over every mode and level, including a missing level; a 4.1 request reads as `unknown`; `scripts/validate_examples.py` passes.
- **Docs:** regenerate `docs/reference/run-contract.md`. The manifest reference keeps `tests.mutation` hidden as unbuilt until task 66 ships the check's report.

- [x] 58.1 Red
- [x] 58.2 Green
- [x] 58.3 Docs

## 59. Spike: Tool Behaviour at Pinned Versions

- **Side:** spike (`spikes/mutation-tools/`)
- **Outputs:** for gremlins, mutmut and Stryker at the versions to pin: whether each limits itself to line ranges, how it installs with no network, whether it can run a subset of mutants, and what it writes when stopped mid-run. A short record with the commands that showed each answer.
- **Acceptance test:** the record answers all four questions for all three tools. Where a tool cannot do one, `design.md` decisions 2 and 6 are updated before task 61.

- [x] 59.1 Spike and record
- [x] 59.2 Update `design.md` if needed

## 60. Mutation Tools Image

- **Side:** release (`Dockerfile.mutation-tools`, the `mutation-tools` workflow) and runner (`internal/runner/sandbox`)
- **Spec:** sandbox-hardening, "Mutation tools come from the release, never the network" (delta)
- **Outputs:** an image with the gremlins binary, a mutmut wheelhouse and an offline npm cache for Stryker and its runner plugins, published by digest and pinned in `fc-runner` at build time.
- **Acceptance test:** a Docker test pulls the image, checks the digest, installs each tool with no network and refuses an image with another digest.
- **Docs:** ADR 0016 for shipping tools in a pinned image; `docs/explanation/security-model.md`.

- [x] 60.1 Red
- [x] 60.2 Green
- [x] 60.3 Docs and ADR

## 61. Mutation Check With the Go Adapter

- **Side:** fc-runner (`internal/runner/stages/testaudit`)
- **Spec:** test-audit, "The mutation check mutates only changed lines", "The mutation check runs the tests mapped to criteria", "A surviving mutant is a tests finding" (all delta)
- **Inputs:** a Go testdata app where the change adds a `>` check and a test that fails on base but never tests the boundary; a control with a boundary test.
- **Outputs:** the mutation tree, changed line ranges from the diff, test selection from the mapping, the gremlins adapter, the line filter, `mutant-survived` findings and the `test_result` item they cite.
- **Acceptance test:** the seed passes the revert check and raises one `mutant-survived` finding on the `>` line. The control kills every mutant and raises none. A changed line outside the filter is never counted.

- [x] 61.1 Red: seed and control
- [x] 61.2 Green
- [x] 61.3 Refactor: the mutation tree is a copy of the head image's own tree, not the revert tree (design decision 4)

## 62. Budget, Batches and Resume

- **Side:** fc-runner
- **Spec:** cost-and-budget, "The mutation budget stops the check and keeps the partial score" (delta); durability, "Tools declare a replay class"
- **Outputs:** deterministic mutant order, the cap, batches as `safe` durable steps, the time limit taken from the smaller of the timeout and the run's remaining minutes, and `partial` results.
- **Acceptance test:** 120 mutants run 40; a timeout mid-batch keeps finished batches; a crash after batch 2 replays batches 1 and 2 on resume.
- **Docs:** `docs/how-to/set-a-budget.md`.

- [ ] 62.1 Red
- [ ] 62.2 Green
- [ ] 62.3 Docs

## 63. Python Adapter

- **Side:** fc-runner
- **Outputs:** the mutmut adapter, with a skip reason when the app's Python version is one the pinned tool does not support.
- **Acceptance test:** the same seed and control as task 61, written in Python.

- [ ] 63.1 Red
- [ ] 63.2 Green

## 64. TypeScript and JavaScript Adapter

- **Side:** fc-runner
- **Outputs:** the Stryker adapter for the test runners the tools image carries, with a skip reason for any other.
- **Acceptance test:** the same seed and control as task 61, written in TypeScript.

- [ ] 64.1 Red
- [ ] 64.2 Green

## 65. Reading the Risk Marker

- **Side:** fcx (`internal/host/forge`, `internal/host/github`, `internal/host/gitlab`, `internal/host/cli`)
- **Spec:** forge-posting, "fcx reads lgtmaybe's risk from its summary on the head" (delta), "Forges are adapters behind lgtmaybe's port" (modified); cli-and-local, "fcx verify reuses a finished run unless it was not_runnable" (modified)
- **Outputs:** `SupportsRiskMarker` on GitHub and GitLab; the reader; the risk level in the request; no reuse when the level changes.
- **Acceptance test:** a fixture server table: no summary, a summary as a review, a summary as a comment, a stale summary, a newer summary, a forged comment, two markers, an unknown level. A pull request with no marker, or with `low` or `medium`, starts no mutant and pulls no tools image.
- **Docs:** `docs/explanation/relation-to-lgtmaybe.md`, `docs/how-to/write-a-manifest.md`, `AGENTS.md` (the `Supports*` list).

- [ ] 65.1 Red
- [ ] 65.2 Green
- [ ] 65.3 Docs

## 66. Report and Post Job

- **Side:** fcx
- **Outputs:** the mutation score on the tests line of `report.md` and in `report.html`; the post job validates `tests.mutation` and the cited items like other test-audit items.
- **Acceptance test:** golden reports for a full kill, a surviving mutant and a partial run; a tampered score is refused by the post job.
- **Docs:** `docs/reference/report-format.md`, `docs/how-to/read-a-report.md`.

- [ ] 66.1 Red
- [ ] 66.2 Green
- [ ] 66.3 Docs

## 67. Bench Cases

- **Side:** `MattJColes/feature-complete-bench`
- **Outputs:** a case field for the finding rules a run must raise and must not raise, since a surviving mutant leaves the verdict alone under the default gate. New versioned cases, never edits to published ones: the surviving-mutant seed, the all-killed control and a no-marker control that must run no mutants. A `mutation` suite, with minutes and model calls reported beside accuracy.
- **Acceptance test:** bench's own tests score a fake run that raises `mutant-survived` on the seed as correct, and the same finding on the control as wrong.

- [ ] 67.1 Red in bench
- [ ] 67.2 Green in bench
- [ ] 67.3 First stored run and `RESULTS.md`
