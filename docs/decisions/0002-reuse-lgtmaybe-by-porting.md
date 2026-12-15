---
description: Which lgtmaybe modules feature-complete reuses, how each is reused now that both binaries are Go, and how the two stay in step.
---

# 0002: Reuse lgtmaybe by Porting

- **Status:** accepted
- **Date:** 2026-12-14

## Context

lgtmaybe already solves the hard, boring host work:

- [forge](../reference/glossary.md#forge) URL parsing and four code host gateways;
- idempotent comments with hidden markers, and check runs;
- slash commands with a permission gate;
- keyless OIDC and WIF, and a GitHub App identity;
- layered config, four output formats, an MCP server and a release pipeline.

The product spec planned to import lgtmaybe as a Python library.
[0010](0010-go-for-both-binaries.md) makes both binaries Go, so nothing in
lgtmaybe can be imported. Reuse now means porting behaviour and copying
patterns, with tests that prove the port matches.

## Decision

Reuse lgtmaybe by porting. Each port keeps lgtmaybe's names where they still
fit. It also carries lgtmaybe's test cases as shared fixtures, JSON or text
files under `testdata/lgtmaybe/`, so a behaviour change in either project
shows up as a fixture diff.

The table names every module read for this decision, at lgtmaybe commit
`700e63cbb6bd678ff40c816fdfe06440ab16c357` (version 3.2.0). "Port" means a Go
rewrite of the behaviour with its tests. "Copy" means the same file shape with
names swapped. "Extend" means a port that adds something lgtmaybe lacks.

| lgtmaybe module | What it gives | Reuse | Go home |
|---|---|---|---|
| `src/lgtmaybe/core/forge.py` | `Forge`, `PRLocator`, `parse_pr_url`, token variables | Port | `internal/host/forge/locator.go` |
| `src/lgtmaybe/core/ports.py` | `ReviewGateway` and the `Supports*` capability protocols | Extend: adds `SupportsStickyComment`, `SupportsEvidenceUpload`, `SupportsInlineFindings` | `internal/host/forge/ports.go` |
| `src/lgtmaybe/core/comment.py` | `defang_fences`, `strip_markers`, `marker`, `code_span`, watermarks | Port, with the `fc-` [marker family](../reference/glossary.md#marker-family) | `internal/core/comment/` |
| `src/lgtmaybe/core/models.py` | `ReviewFinding`, `Severity` | Port as the finding schema (see [0006](0006-verdict-from-rules-over-evidence.md)) | `schemas/finding.schema.json`, `internal/contract/` |
| `src/lgtmaybe/github/rest_gateway.py` | PR context, comments, check runs, `has_repo_write` | Port the subset fcx needs | `internal/host/github/` |
| `src/lgtmaybe/gitlab/gateway.py` | MR context, notes, commit status | Port, plus project uploads | `internal/host/gitlab/` |
| `src/lgtmaybe/gitea/gateway.py` | PR context, comments, commit status, `has_repo_write` | Port | `internal/host/gitea/` |
| `src/lgtmaybe/azure_devops/gateway.py` | PR context, threads, token fallback | Port | `internal/host/azuredevops/` |
| `src/lgtmaybe/cli/commands.py`, `cli/__init__.py` | `action`, `gitlab-ci`, `azure-pipelines`, `comment` entrypoints; `execute_comment` gate | Port: `created`-only, fail-closed write check | `internal/host/cli/`, `internal/host/slash/` |
| `src/lgtmaybe/cli/slash.py` | `parse_command`, `dispatch` | Port for `/fc verify`, `/fc criteria`, `/fc rerun` | `internal/host/slash/` |
| `src/lgtmaybe/cli/render.py` | human, json, agent and SARIF renderers | Port; SARIF keeps the versioned `partialFingerprints` keys | `internal/core/render/` |
| `src/lgtmaybe/cli/mcp_server.py` | local review over MCP stdio | Port as `fcx mcp` with `verify_changes` | `internal/host/mcp/` |
| `src/lgtmaybe/config/loader.py`, `config/store.py` | defaults, user file, repo file, flags; keys never stored | Port | `internal/host/config/` |
| `src/lgtmaybe/providers/credentials.py` | provider credential chain | Port as the model credential resolver | `internal/runner/model/credentials.go` |
| `src/lgtmaybe/providers/federation.py` | CI OIDC to AWS, GCP, Azure | Port | `internal/host/federation/` |
| `src/lgtmaybe/engine/injection.py` | untrusted block families, `neutralise` | Port, with fcx's own families | `internal/core/injection/` |
| `src/lgtmaybe/engine/redact.py` | secret patterns, line-preserving PEM redaction | Port, shared fixture test | `internal/core/redact/` |
| `services/github_app_identity/`, `scripts/github-app-identity.py` | OIDC to App token broker | Reuse the broker shape for `feature-complete[bot]`, new audience | `services/github-app-identity/` (Phase 2) |
| `action.yml`, `Dockerfile` | composite Action, OIDC steps, then `docker run` | Copy | `action.yml`, `Dockerfile` |
| `.github/workflows/release-please.yml`, `release.yml`, `homebrew.yml` | release automation | Copy, with GoReleaser in place of PyPI | `.github/workflows/` |
| `openspec/config.yaml`, `openspec/specs/*/anchors.yml`, `tests/specs/` | living specs with anchors | Copy; anchors target Go once code exists | `openspec/` |
| `mkdocs.yml`, `docs/*.py`, `scripts/doc_readability.py`, `tests/docs/` | the docs site and its gates | Copy | same paths |

Two ports need care:

- **[Redaction](../reference/glossary.md#redaction).** `redact.py` uses atomic groups (`(?>...)`) to keep the PEM
  pattern linear on attacker input. Go's RE2 engine has no atomic groups,
  but it never backtracks, so every pattern is linear by construction. The
  port rewrites the PEM matcher as a small scanner where RE2 cannot express
  it, and proves parity with lgtmaybe's `tests/engine/test_redact.py` cases
  copied into `testdata/lgtmaybe/redact/`.
- **Gateways.** lgtmaybe's gateways hardcode the `lgtmaybe` marker family
  (`marker("lgtmaybe", marker_key)` in each constructor) and its check run name
  (`_CHECK_RUN_NAME = "lgtmaybe"`). The Go ports take the family and check
  name as parameters from the start.

## Consequences

- No version pin on lgtmaybe internals. There is no import, so there is no
  "stable public surface" problem (brief, Section 6 item 6): every module is
  internal to lgtmaybe as far as fcx is concerned.
- Behaviour drift is the new risk. The fixture files carry the lgtmaybe commit
  they came from. A scheduled job (Phase 2) diffs them against lgtmaybe's
  `main` and opens an issue when they move.
- The shared-package idea from the spec becomes a Go module
  (`forgekit`-style) that both tools could use, if lgtmaybe ever adds a Go
  component. Until then, fcx owns its ports.
- The port is more work than an import. `tasks.md` sizes each gateway as its
  own task.

## Sources

- lgtmaybe source at commit `700e63c`, every path in the table, read
  2026-12-14.
- Product spec, "Reuse From lgtmaybe" (Claude doc, revision 24).
- Go RE2 syntax: <https://pkg.go.dev/regexp/syntax> (no atomic groups, linear
  time).
