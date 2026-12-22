## Why

The security probe is the headline of Phase 3, and it does not exist yet.
`internal/runner/probe` holds only its package comment. Task 56 added a
passive count to the sweep: it runs each response body the sweep already
fetched through redaction and reports how many matched. It raises no
finding, and every run with `security.level` other than `off` carries a
`probe_tool_missing` warning saying the probe is unavailable.

ADR 0013 and the living `security-probe` spec already say what the probe
does. Every Phase 3 task is ticked, but none of them built it, so no list
holds the work. This change is that list.

## What Changes

- A probe stage runs after the sweep and before the verdict. It works from
  a target list of method and path pairs the change adds or modifies,
  taken from the diff, the exercise stage's HAR files and the OpenAPI
  document, minus `security.exclude_paths`.
- Every probe request goes through one native replayer: the same
  target-locked client as the HTTP tool, with every exchange redacted and
  recorded as evidence. Scanner hits are confirmed through the same
  replayer, so one code path decides what is `confirmed`.
- At `baseline`, deterministic checks on each target: security headers,
  cookie flags, CORS that reflects any origin, secrets or stack traces in
  responses, a missing auth check and cross-user access (IDOR). The passive
  redaction count from task 56 becomes real findings.
- At `standard`, ZAP 2.17.1 and nuclei v3.11.1 run from images pinned by
  digest on the internal network, scoped as ADR 0013 describes.
- A test user gains an optional `account`. The IDOR check needs two users
  of different accounts. Without them it is skipped with a named reason,
  never passed.
- `security.public_paths` names routes meant to answer with no session.
  The missing auth check skips them by name.
- Contract 4.4 adds the user's `account` and `public_paths`, plus
  `excluded` routes and a per-check `skipped` list to the result's
  `security` summary. All are optional, so this is a minor bump.
- `probe_tool_missing` keeps its code but means what it says: a `standard`
  run whose scanner image could not be pulled or started.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `security-probe` adds the skip, public path and replay-class rules.
- `manifest-and-boot` adds the test user's `account`.
- `run-contract` adds contract 4.4.

## Impact

- **Phase 3 gate.** The gate measures false failures on correct changes.
  A confirmed `high` probe finding fails a run (rule V4), so the probe can
  move that rate. Baseline lands before the gate closes, and the
  registered sample is re-scored with it on. Closing Phase 3 without its
  headline feature, then turning it on, would measure the wrong tool. The
  registered sample is IT Tools, a client-side app with no sign-in, so the
  re-score tests the passive checks only: `missing-auth` and `idor` skip
  with their reasons there. The bench seeds in task 75 cover those two.
- **Severities.** Each rule's severity is a default to tune, not a
  measured value. The task that builds a rule states its default and the
  bench run reports how often it fired on correct changes.
- **App state.** A replay of a `POST`, `PUT`, `PATCH` or `DELETE` can
  change the app. The probe runs after the sweep, when nothing else reads
  the app's state, and each unsafe replay is an `unsafe` durable step: an
  interrupted one is never repeated blind and its target is reported as not
  probed.
- **Trust boundary.** No change. The probe runs in `fc-runner` against the
  sandbox only. The scanner images join the run's internal network and get
  the sandbox origin as their only allowed target.
- **Release.** Baseline adds no image. `standard` adds two pinned images,
  pulled only when a run asks for `standard`.
- **Bench.** feature-complete-bench needs seeded vulnerabilities and clean
  controls per rule, scored on finding rules as well as verdicts. Task 67
  adds the case field for that.
