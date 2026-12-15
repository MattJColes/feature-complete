---
description: Why the manifest and Feature Map are always read from the base branch, and what happens when a pull request changes them.
---

# 0004: Manifest and Feature Map Come From the Base Branch

- **Status:** accepted
- **Date:** 2026-12-14

## Context

The [manifest](../reference/glossary.md#manifest) (`.feature-complete.yml`)
says how to build, start, seed and log in to the app. It also sets the
security probe level, budgets and which paths are excluded. The
[Feature Map](../reference/glossary.md#feature-map)
(`.feature-complete/feature-map.md`) tells the agent where features live and
which traps to avoid.

Suppose a pull request could edit either file and have the edit take effect.
It could switch off the probe, exclude its own routes or raise the budget. It
could add an egress host, or tell the agent a broken page is "expected".

lgtmaybe has the same rule for its config: on `pull_request_target`, config
comes from the base checkout and never from the head
(lgtmaybe `AGENTS.md`, "Trusted config only").

## Decision

- `fcx` reads both files from the base commit with `git show
  <base_sha>:<path>`, never from the working tree of the head checkout.
- The base commit is the pull request's merge base with its target branch.
  Locally it is the resolved base (`origin/HEAD`, then `origin/main`,
  `origin/master`, `main`, `master`, or `--base`).
- When the head changes either file, the run continues with the base versions
  and adds a `config_changed` warning to the result. The summary names the
  changed file and says the change takes effect after merge.
- A repo with no manifest on the base branch ends `not_runnable` with reason
  `no_manifest` and a suggested manifest from `fcx init` detection.
- Locally, `fcx verify --use-head-manifest` lets an author test a manifest
  change before pushing. That flag is refused in every CI entrypoint.

## Consequences

- A pull request that adds the first manifest cannot verify itself. The
  author runs `fcx verify --use-head-manifest` locally, and the next pull
  request after merge is verified.
- The Feature Map can lag behind the app. `fcx map refresh` on `main` keeps it
  current ([feature map spec](https://github.com/MattJColes/feature-complete/blob/main/openspec/specs/feature-map/spec.md)).
- Build scripts and compose files referenced by the manifest are still read
  from the head, because they are part of the code under test. They run only
  inside the [sandbox](../reference/glossary.md#sandbox), so a hostile build
  script reaches nothing the sandbox does not.

## Sources

- Product spec, "Security Model" (Claude doc, revision 24).
- lgtmaybe `AGENTS.md`, "Trusted config only" (commit `700e63c`).
- lgtmaybe `src/lgtmaybe/config/loader.py`, layer precedence.
