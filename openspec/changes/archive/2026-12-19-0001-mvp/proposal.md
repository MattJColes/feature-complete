## Why

Nothing in feature-complete runs yet. The specs, schemas and ADRs say what it
must do, and the spike proved the riskiest part (durable resume with browser
evidence in Go). The MVP turns that into a tool the author can run on their
own repos: `fc verify` on a local change to a web app with an HTTP API, end to
end, with `report.html` and full media evidence.

Posting to a forge waits for Phase 2 on purpose. Trust in a single run's
evidence and verdict has to come before anything appears on someone else's
pull request.

## What Changes

- A Go module with two binaries, `fc` and `fc-runner`, and the import boundary
  test between them.
- The run contract as Go types, validated against `schemas/`.
- Ports of lgtmaybe's redaction and injection defence, with shared fixtures.
- Verdict rules v1 as pure functions, table-tested against ADR 0009 and the
  sample report.
- Manifest loading from the base branch, the local forge, and launching the
  runner with an allowlisted environment.
- The durable runtime on DBOS, following the spike's findings.
- The Docker sandbox with the build proxy, the internal network and container
  hardening; boot, health and setup.
- The browser with the target lock and recording; evidence capture, ffmpeg
  transcoding and the evidence index.
- Model access for Anthropic and OpenAI-compatible routes, then intake,
  intent, the exercise loop and tools, the baseline sweep, the test audit and
  the verdict stage with budgets.
- Rendering of `report.md`, `report.html`, JSON, agent and SARIF output.
- `fc verify` end to end against a sample app, then `fc init`, `fc doctor`,
  `fc map init`, `fc report`, `fc criteria` and `fc drive`.
- A first GoReleaser build and the release image, so the author can install
  it on another machine.
- Each task completes named docs pages; the tutorial works at the end.

## Capabilities

### New Capabilities

None. Every capability already has a living spec in `openspec/specs/`. This
change implements the MVP subset of these:

- `cli-and-local`, `run-contract`, `manifest-and-boot`, `feature-map`,
  `intent-and-criteria`, `exercise-and-evidence`, `evidence-delivery`
  (`report.html`, caps, redaction; stores wait for Phase 2), `test-audit`,
  `verdict-and-gating` (exit codes; check runs wait for Phase 2),
  `durability`, `sandbox-hardening` (runner side), `cost-and-budget`
  (budgets, tiers, caching), `distribution` (binaries and image).

### Out of Scope for This Change

- `forge-posting`, `slash-commands`, evidence stores and the post job: Phase 2.
- `security-probe` and GitLab: Phase 3.
- Parallel criteria and remote sandboxes: Phase 4.

## Gate

The MVP is done when `fc verify` boots and verifies three of the author's own
repos locally, each run's verdict matches the author's own judgement, and a
seeded bug in one of them is caught with evidence a reviewer can open.
