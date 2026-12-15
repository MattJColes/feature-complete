# cli-and-local Specification

## Purpose

The `fc` command line: the commands a developer runs on their own machine,
the flags they share, the output formats and the exit codes CI gates on.
Every CI entrypoint is a thin layer over the same commands. Decisions:
ADR 0001 (two binaries) and ADR 0010 (Go and Cobra).

## Requirements

### Requirement: fc verify runs a whole verification of a local change

`fc verify` SHALL verify the current worktree's committed changes against the
base branch, resolved as lgtmaybe does (`origin/HEAD`, `origin/main`,
`origin/master`, `main`, `master`, or `--base`). `--working` SHALL add
uncommitted edits. It SHALL build a run request, start `fc-runner`, stream
progress to stderr, and write `run-result.json`, `report.md`, `report.html`
and `evidence/` under `--output` (default `.fc/runs/<run id>/`).

<!-- anchor: cli-and-local.verify-local -->

#### Scenario: a clean branch with one commit
- **WHEN** a developer runs `fc verify` on a branch one commit ahead of `origin/main`
- **THEN** the run key is `fc/1/local/<repo_id>/<head_sha>/<worktree_digest>` and the report lands under `.fc/runs/`

#### Scenario: uncommitted edits
- **WHEN** the developer runs `fc verify --working` with an unsaved edit, then edits again and re-runs
- **THEN** the second run has a different worktree digest and so a new run key

### Requirement: fc verify --pr verifies a remote pull request locally

`fc verify --pr <url or number>` SHALL fetch the pull request through its
forge adapter with the developer's token, check out base and head into a
temporary workspace, and run the same pipeline. It SHALL NOT post anything
unless `--post` is given.

#### Scenario: verify a teammate's pull request
- **WHEN** a developer runs `fc verify --pr 482`
- **THEN** the report is written locally and no comment or check appears on the pull request

### Requirement: Exit codes follow the gate

Every `fc` command that produces a verdict MUST exit 0 for `verified` and
`not_applicable`, 1 for `failed`, 1 or 0 for `partially_verified` as
`gate.partial` says, and 2 for `not_runnable`. A usage error or internal
failure SHALL exit 3, so CI can tell "the tool broke" from "the change failed".

<!-- anchor: cli-and-local.exit-codes -->

#### Scenario: a failed criterion
- **WHEN** a run ends `failed`
- **THEN** `fc verify` exits 1

#### Scenario: a bad flag
- **WHEN** `fc verify --format yaml` is run
- **THEN** it exits 3 with a message naming the valid formats

### Requirement: Output formats

`--format` SHALL accept `human` (default, a terminal summary), `json` (the run
result), `markdown` (the `report.md` body) and `agent` (a compact form for
coding agents, as lgtmaybe's). `--sarif <path>` SHALL also write findings as
SARIF 2.1.0. The HTML report is always written.

#### Scenario: a coding agent calls fc
- **WHEN** an agent runs `fc verify --format agent`
- **THEN** stdout holds one line per criterion and finding, with evidence paths, and no colour codes

### Requirement: Supporting commands exist for the manifest and map

`fc` SHALL provide `init` (draft a manifest), `doctor` (boot and log in
without verifying), `drive` (boot the app and hand the developer a browser),
`criteria` (print a change's criteria without running it), `map init` and
`map refresh` (the Feature Map), `report` (re-render a result folder) and
`mcp` (serve `verify_changes` over MCP stdio). The CLI reference comes from
the Cobra tree, plus `docs/cli-planned.yml`.

<!-- anchor: cli-and-local.supporting-commands -->

#### Scenario: re-render an old run
- **WHEN** a developer runs `fc report .fc/runs/abc123`
- **THEN** `report.md` and `report.html` are rebuilt from the validated result and evidence index

### Requirement: Configuration layers and no stored secrets

`fc` SHALL resolve settings from built-in defaults, then the user file
(`~/.config/feature-complete/config.yml`), then the manifest, then flags, the
later winning. `fc config set` MUST refuse to store any API key or token.

<!-- anchor: cli-and-local.config-layers -->

#### Scenario: a key passed to config
- **WHEN** a developer runs `fc config set model.api_key sk-...`
- **THEN** the command exits 3 and the file is unchanged
