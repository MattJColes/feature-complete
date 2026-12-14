# security-probe Specification

## Purpose

A scoped security probe of the routes and endpoints the change adds or
modifies, run only against the sandbox. Two levels: `baseline` (native Go
checks) and `standard` (adds ZAP and nuclei). Decision: ADR 0013.

## Requirements

### Requirement: The probe is scoped to changed routes

The probe SHALL target only routes the change adds or modifies, found from
the diff, the OpenAPI document and the HAR of the exercise stage, minus
`security.exclude_paths`. With `security.level: off` it SHALL not run, and
the report SHALL say so.

#### Scenario: an excluded route
- **WHEN** a changed route matches `/admin/billing/*` in `exclude_paths`
- **THEN** no probe request is sent to it and the report lists it as excluded

### Requirement: Every probe request stays inside the sandbox

Every probe tool MUST use the same origin allowlist as the HTTP tool, run on
the internal network, and have update checks, template downloads,
telemetry and out-of-band callbacks off (ZAP `-silent`; nuclei `-duc -ni`,
never `-pd`, `-ai` or `-uc`). A probe request to any other origin MUST be
refused before it is sent.

#### Scenario: a nuclei template asks for an interactsh callback
- **WHEN** a template needs an out-of-band server
- **THEN** it is skipped because `-ni` is set and the network has no route out

### Requirement: Baseline checks are deterministic replays

At `baseline`, `fc-runner` SHALL check each changed route for: a missing auth
check (request with no session), cross-user access (the same request as a
second seeded user of another account), security headers and cookie flags,
CORS that reflects any origin, and secrets or stack traces in responses. Each
check SHALL be a fixed replay with no model judgement of the result.

#### Scenario: IDOR on an export endpoint
- **WHEN** a member of account A requests `/api/invoices/export?account_id=B` and gets B's rows
- **THEN** a `security` finding with rule `idor` cites the request and response

### Requirement: Standard adds ZAP and nuclei on the changed routes

At `standard`, the runner SHALL also run ZAP 2.17.1 with an automation plan
that has no spider, one context whose `includePaths` are the changed routes,
and an `activeScan` with `defaultThreshold: Off` and listed rules only; and
nuclei v3.11.1 in DAST mode with `-l` and `-im` over a HAR or OpenAPI subset
of the changed endpoints. Both images SHALL be pinned by digest.

#### Scenario: ZAP finds SQL injection
- **WHEN** ZAP reports SQL injection on `POST /api/invites`
- **THEN** the native client replays the request before any finding is confirmed

### Requirement: Only replayed findings are confirmed

A probe finding SHALL be `confirmed` only when the native client replays the
request and sees the issue again, and the exchange is recorded as evidence.
Any other probe finding SHALL be `unconfirmed` at `info` and MUST NOT affect
the gate.

#### Scenario: a scanner alert that does not reproduce
- **WHEN** a nuclei match is not reproduced on replay
- **THEN** the finding is `info`, `confirmed: false`, and the verdict is unchanged
