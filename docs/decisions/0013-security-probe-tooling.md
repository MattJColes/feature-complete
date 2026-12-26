---
description: Planned security checks on changed routes. Only the passive redaction count is available for 1.0.
---

# 0013: Security Probe Tooling

- **Status:** accepted design, implementation deferred beyond 1.0
- **Date:** 2026-12-14

## 1.0 scope

Both `baseline` and `standard` only [count responses with redaction matches](../how-to/write-a-manifest.md#configure-the-redaction-count).
The warning `probe_tool_missing` means no scan ran. With `off`, the sweep
omits both the count and warning. Evidence [redaction](../reference/glossary.md#redaction) always applies.
The checks below and their benchmark comparisons remain unavailable.

## Context

The probe must test only routes and endpoints the pull request added or
changed, and only on the sandbox host. The product spec lists two levels:

- `baseline`: auth where expected, cross-user access (IDOR) with two seeded
  users, security headers, cookie flags, CORS, and secrets or stack traces in
  responses;
- `standard`: baseline plus injection probes, SSRF, mass assignment, auth rate
  limiting, and a ZAP API scan from the OpenAPI spec.

## Decision

**Baseline is native Go.** Every baseline check is a small, deterministic HTTP
replay through the same target-locked client as the HTTP tool. No scanner,
no model judgement on the result.

**Standard adds ZAP and nuclei**, each as a pinned container on the internal
network:

- **ZAP 2.17.1** (`ghcr.io/zaproxy/zaproxy:stable` pinned by digest), run
  with `zap.sh -cmd -silent -autorun plan.yaml`. The plan has no spider job.
  One context whose `includePaths` are anchored regexes of the changed routes.
  Seeds come from a `requestor` job (any method), or an `openapi` job whose
  context drops excluded endpoints. One `activeScan` job with a
  `policyDefinition` that sets `defaultThreshold: Off` and enables listed
  rules only. Output from the `report` job's `sarif-json` and
  `traditional-json` templates. `-silent` stops update checks, news and
  telemetry.
- **nuclei v3.11.1** with templates baked into the image. Input is a HAR or
  OpenAPI subset of the changed endpoints through `-l` with `-im`, which turns
  on DAST mode, so only fuzzing templates load and they mutate only the
  supplied requests. Flags: `-duc` (no update check or template download),
  `-ni` (no interactsh callbacks, so out-of-band templates are skipped),
  `-rl` and `-timeout` as fixed defaults to tune (no manifest keys yet), `-jsonl` output. Never `-pd`,
  `-ai` or `-uc`.

Plain `-l` URL lists are not used with ordinary templates, because those
request their own paths on the host (for example `/.git/config`), which
leaves the changed-route scope.

**Proof.** A finding is `confirmed` only with a recorded request and response
that shows the issue, replayed once by the native client. Anything else is
`unconfirmed` at `info` severity, never a vulnerability, and cannot move the
[verdict](../reference/glossary.md#verdict) ([0009](0009-verdict-rules.md)).

## Consequences

- The network layer still blocks egress
  ([0005](0005-sandbox-has-no-secrets-and-closed-egress.md)); the scanner
  flags are a second layer.
- Some useful nuclei checks need out-of-band callbacks and are lost. That is
  the price of closed egress.
- ZAP and nuclei images add size, so they are pulled only at `standard`.

## Sources

- ZAP Automation Framework and jobs: <https://www.zaproxy.org/docs/desktop/addons/automation-framework/>,
  `environment/`, `job-requestor/`, `job-ascan/`, `job-ascanpolicy/`;
  OpenAPI automation: <https://www.zaproxy.org/docs/desktop/addons/openapi-support/automation/>;
  report templates: <https://www.zaproxy.org/docs/desktop/addons/report-generation/templates/>;
  calls home: <https://www.zaproxy.org/faq/what-calls-home-does-zap-make/>;
  release 2.17.1: <https://www.zaproxy.org/docs/desktop/releases/2.17.1/>.
- nuclei v3.11.1 source: `cmd/nuclei/main.go`, `internal/runner/runner.go`,
  `pkg/protocols/common/interactsh/interactsh.go` in
  <https://github.com/projectdiscovery/nuclei>; input formats:
  <https://docs.projectdiscovery.io/opensource/nuclei/input-formats>.
- Licences: ZAP Apache-2.0, nuclei MIT, nuclei-templates MIT.
- All read 2026-12-14.
