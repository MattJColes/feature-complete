# cli-and-local Specification

## Purpose

The `fcx` command line: the commands a developer runs on their own machine,
the flags they share, the output formats and the exit codes CI gates on.
Every CI entrypoint is a thin layer over the same commands. Decisions:
ADR 0001 (two binaries) and ADR 0010 (Go and Cobra).

## Requirements

### Requirement: fcx verify runs a whole verification of a local change

`fcx verify` SHALL verify the current worktree's committed changes against the
base branch, resolved as lgtmaybe does (`origin/HEAD`, `origin/main`,
`origin/master`, `main`, `master`, or `--base`). `--working` SHALL add
uncommitted edits. It SHALL build a run request, start `fc-runner`, stream
progress to stderr, and write `run-result.json`, `report.md`, `report.html`
and `evidence/` under `--output` (default `.fc/runs/<run id>/`).

<!-- anchor: cli-and-local.verify-local -->

#### Scenario: a clean branch with one commit
- **WHEN** a developer runs `fcx verify` on a branch one commit ahead of `origin/main`
- **THEN** the run key is `fc/1/local/<repo_id>/<head_sha>/<worktree_digest>` and the report lands under `.fc/runs/`

#### Scenario: uncommitted edits
- **WHEN** the developer runs `fcx verify --working` with an unsaved edit, then edits again and re-runs
- **THEN** the second run has a different worktree digest and so a new run key

### Requirement: fcx runs fc-runner on the host or in the release image

`fcx` SHALL start `fc-runner` in its matching release image for
`FC_RUNNER=container` (default on macOS) or as a sibling process for
`FC_RUNNER=host` (default elsewhere). Without an explicit mode, `criteria`
and the `doctor --no-boot` runner check SHALL use the host on all platforms.
`FC_RUNNER_IMAGE` SHALL override the image. The `fc-runner` check in
`fcx doctor` SHALL name the mode.

<!-- anchor: cli-and-local.runner-mode -->

#### Scenario: starting a runner container
- **WHEN** `fcx` starts the container
- **THEN** it MUST mount the Docker socket and run folder at its host path, pass only allowlisted environment variables by name and mount no credential file
- **AND** for `bedrock`, `fcx` resolves the AWS chain on the host and passes the keys

#### Scenario: cancelling a container run
- **WHEN** the run is cancelled
- **THEN** `fcx` stops the container with `docker stop` and the cleanup grace

#### Scenario: a Mac without Docker
- **WHEN** a developer runs `fcx criteria` with no `FC_RUNNER` set
- **THEN** fcx uses the native runner without resolving an image

#### Scenario: a Mac with Docker Desktop
- **WHEN** a developer runs `fcx verify` on macOS with no `FC_RUNNER` set
- **THEN** fc-runner runs in `ghcr.io/mattjcoles/feature-complete:<fcx version>` and the events, result and evidence reach the run folder as on Linux

#### Scenario: the image cannot be pulled
- **WHEN** Docker is not running or the image cannot be pulled
- **THEN** the run ends `not_runnable` with reason `sandbox_unavailable`, and the detail names the image or Docker and the fix

### Requirement: fcx verify reuses a finished run unless it was not_runnable

`fcx verify` SHALL print again a valid result for the same run key that the
run folder already holds, rather than run twice, unless its verdict is
`not_runnable`. A `not_runnable` result, or a run folder whose request
has a different title, description, base, model choice, budget,
manifest source or risk level, MUST NOT be reused: `fcx` SHALL
remove the result, the evidence and the durable state, and run again.

<!-- anchor: cli-and-local.verify-reuse -->

#### Scenario: a failed run
- **WHEN** a run ends `failed` and the developer runs `fcx verify` again on the same commit
- **THEN** `fcx` prints the finished result again and does not start `fc-runner`

#### Scenario: a run that could not run
- **WHEN** a run ends `not_runnable` because Docker was stopped, and the developer starts Docker and runs `fcx verify` again on the same commit
- **THEN** `fcx` runs it again from scratch

#### Scenario: edited pull request text
- **WHEN** the author changes the title or description without a new commit and the developer repeats `fcx verify --pr`
- **THEN** `fcx` runs again from scratch against the updated text

#### Scenario: the same head against another base
- **WHEN** a run against `--base main` finished and the developer runs `fcx verify --base release` on the same commit, whose base commit differs
- **THEN** `fcx` runs it again from scratch rather than reusing the run against `main`

#### Scenario: the same head with another model or manifest
- **WHEN** a run finished and the developer runs `fcx verify --model <another model>`, adds `--use-head-manifest`, or sets another budget with `fcx config set`, on the same commit
- **THEN** `fcx` says what changed and runs it again from scratch

#### Scenario: lgtmaybe rates the head after a run
- **WHEN** a run finished with risk `unknown` and lgtmaybe then posts a `high` summary on the same head
- **THEN** `fcx verify` on the same commit runs it again from scratch with risk `high`

### Requirement: fcx verify --pr verifies a remote pull request locally

`fcx verify --pr <url or number>` SHALL fetch the pull request through its
forge adapter with the developer's token, check out base and head into a
temporary workspace, and run the same pipeline. It SHALL NOT post anything
unless `--post` is given.

<!-- anchor: cli-and-local.verify-pr -->

#### Scenario: verify a teammate's pull request
- **WHEN** a developer runs `fcx verify --pr 482`
- **THEN** the report is written locally and no comment or check appears on the pull request

### Requirement: Exit codes follow the gate

Every `fcx` command that produces a verdict MUST exit 0 for `verified` and
`not_applicable`, 1 for `failed`, 1 or 0 for `partially_verified` as
`gate.partial` says, and 2 for `not_runnable`. A usage error or internal
failure SHALL exit 3, so CI can tell "the tool broke" from "the change failed".

<!-- anchor: cli-and-local.exit-codes -->

#### Scenario: a failed criterion
- **WHEN** a run ends `failed`
- **THEN** `fcx verify` exits 1

#### Scenario: a bad flag
- **WHEN** `fcx verify --format yaml` is run
- **THEN** it exits 3 with a message naming the valid formats

### Requirement: Output formats

`--format` SHALL accept `human` (default, a terminal summary), `json` (the run
result), `markdown` (the `report.md` body) and `agent` (a compact form for
coding agents, as lgtmaybe's). `--sarif <path>` SHALL also write findings as
SARIF 2.1.0. The HTML report is always written.

#### Scenario: a coding agent calls fcx
- **WHEN** an agent runs `fcx verify --format agent`
- **THEN** stdout holds one line per criterion and finding, with evidence paths, and no colour codes

### Requirement: Supporting commands exist for the manifest and map

`fcx` SHALL provide `init` (draft a manifest), `doctor` (boot and log in
without verifying), `drive` (boot the app and hand the developer a browser),
`criteria` (print a change's criteria without running it), `map init` and
`map refresh` (the Feature Map), `report` (re-render a result folder) and
`mcp` (serve `verify_changes` over MCP stdio). The CLI reference comes from
the Cobra tree, plus `docs/cli-planned.yml`.

<!-- anchor: cli-and-local.supporting-commands -->

#### Scenario: re-render an old run
- **WHEN** a developer runs `fcx report .fc/runs/abc123`
- **THEN** `report.md` and `report.html` are rebuilt from the validated result and evidence index

### Requirement: Configuration layers and no stored secrets

`fcx` SHALL resolve settings from built-in defaults, then the user file
(`~/.config/feature-complete/config.yml`), then the manifest, then flags, the
later winning. `fcx config set` MUST refuse to store any API key or token,
and any value the manifest schema does not allow.

<!-- anchor: cli-and-local.config-layers -->

#### Scenario: a key passed to config
- **WHEN** a developer runs `fcx config set model.api_key sk-...`
- **THEN** the command exits 3 and the file is unchanged

#### Scenario: a value the schema does not allow
- **WHEN** a developer runs `fcx config set model.provider nope`
- **THEN** the command exits 3, names the providers the schema allows, and the file is unchanged

### Requirement: Interactive drive stays in the sandbox

`fcx drive` SHALL boot the committed head with the base manifest, validate the requested role and relay one viewer on IPv4 loopback only. The browser MUST stay on the locked run network without the host display socket. Disconnect or cancellation MUST release the listener and sandbox.

<!-- anchor: cli-and-local.drive -->

#### Scenario: local debugging
- **WHEN** a developer starts drive with a valid role
- **THEN** the runner opens the app with that role in the sandbox browser and fcx prints the local VNC address

#### Scenario: the viewer disconnects
- **WHEN** the single viewer closes the connection
- **THEN** the listener refuses new connections and the runner closes its app and browser

#### Scenario: an unattended run
- **WHEN** drive runs in CI
- **THEN** it refuses before booting the sandbox
