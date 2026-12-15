---
description: Why feature-complete ships as two Go binaries, fcx and fc-runner, split where trusted code meets pull request code.
---

# 0001: Split Along the Trust Boundary

- **Status:** accepted, amended by [0010](0010-go-for-both-binaries.md)
- **Date:** 2026-12-14

## Context

feature-complete runs pull request code on purpose. Anything that runs beside
that code can be attacked by it. Some parts of the tool need power the pull
request must never reach:

- code host tokens that post comments, set check runs and upload media;
- the cloud credentials that mint those tokens through OIDC;
- the slash command permission gate.

Other parts need to be close to the pull request code: the
[sandbox](../reference/glossary.md#sandbox) driver, the browser and HTTP tools,
the test runner and the agent loop that drives them.

The product spec and the original brief split these into a Python host and a
TypeScript runner, so the language line and the security line were the same.
[0010](0010-go-for-both-binaries.md) moves both halves to Go. The security
line stays.

## Decision

feature-complete is two binaries built from one Go module.

| Binary | Owns | Holds | Never |
|---|---|---|---|
| `fcx` (host) | CLI, config, PR context, posting, check runs, slash commands, OIDC and WIF federation, bot identity, evidence upload | code host tokens, store credentials | runs PR code, imports runner packages |
| `fc-runner` | agent loop, durable runtime, sandbox driver, tools, evidence capture, the first [verdict](../reference/glossary.md#verdict) | model credentials, passed in as environment | holds a code host token, imports host packages |

They talk through a versioned JSON contract, described in the
[run contract reference](../reference/run-contract.md):

1. `fcx` writes `run-request.json` and starts `fc-runner`.
2. `fc-runner` streams NDJSON progress events on stdout.
3. `fc-runner` writes `run-result.json` and an `evidence/` folder.

`fcx` starts `fc-runner` with an allowlisted environment. Only the
credentials for the configured `model.provider`, the runtime's own settings
and the container runtime socket pass through. For a keyless cloud model that
means the cloud's own credential chain: the `AWS_*` variables for Bedrock
(including `AWS_SESSION_TOKEN`), Application Default Credentials for Vertex,
and the `AZURE_*` variables for Azure. Those pass only when that cloud is the
model provider. Every `*_TOKEN` variable, every [forge](../reference/glossary.md#forge) variable and every store
credential is dropped.

The import rule is enforced by a test: `go list -deps ./cmd/fcx` must not
contain `internal/runner/...`, and `go list -deps ./cmd/fc-runner` must not
contain `internal/host/...`. Shared, pure code lives in `internal/core/...`
and `internal/contract/...`, which import neither side.

## Consequences

- A bug in the runner cannot leak a code host token, because the runner
  process never has one.
- In CI the runner and the poster can run in different jobs with different
  permissions ([0003](0003-fork-safety-inverts-lgtmaybe.md)).
- The contract is a real API with versioning rules. Both binaries ship from
  one release, but a CI job can still pair an older `fcx` with a newer image,
  so the compatibility rules in the contract still matter.
- Locally, `fcx verify` needs both binaries installed. Every distribution
  channel ships them together.

## Sources

- Product spec, "Architecture and Runtime" and "Security Model" (Claude doc,
  revision 24, read 2026-12-14).
- lgtmaybe `AGENTS.md`, "Fork safety" and "Security Rules", and
  `tests/test_code_quality.py`, which enforces a similar import rule between
  `engine/` and `features/` (lgtmaybe commit `700e63c`).
