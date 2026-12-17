# manifest-and-boot Specification

## Purpose

How a repo tells feature-complete to build, start, seed and log in to its
app (`.feature-complete.yml`), where that file is read from, and what happens
when boot fails. Decisions: ADR 0004 (base branch) and ADR 0005 (sandbox).
Fields: `schemas/manifest.schema.json`.

## Requirements

### Requirement: The manifest is read from the base branch in CI

`fcx` SHALL read the manifest with `git show <base_sha>:.feature-complete.yml`
in every CI entrypoint, and SHALL set `config_changed` with a warning when
the head commit's manifest or Feature Map differs from the base's, each read
with `git show`. Locally, `--working` SHALL read the head copies from the
working tree instead. `--use-head-manifest` MUST be refused in CI and
allowed only for a local run, and SHALL read the head copies the same way.

<!-- anchor: manifest-and-boot.base-branch -->

#### Scenario: a pull request edits the manifest
- **WHEN** a pull request changes `app.start`
- **THEN** the run boots with the base branch's `app.start` and the report warns `config_changed`

#### Scenario: an uncommitted manifest edit
- **WHEN** a developer edits the manifest without committing and runs `fcx verify` without `--working`
- **THEN** the run does not warn `config_changed`, and `--use-head-manifest` reads the committed copy

#### Scenario: the flag in CI
- **WHEN** the `action` entrypoint receives `--use-head-manifest`
- **THEN** it exits 3 naming the flag as local-only

### Requirement: A missing or invalid manifest is not runnable

A run with no manifest on the base branch SHALL end `not_runnable` with
reason `no_manifest` and a suggested manifest from `fcx init` detection. A
manifest that fails the schema SHALL end `not_runnable` with reason
`manifest_invalid` and each schema error.

<!-- anchor: manifest-and-boot.not-runnable -->

#### Scenario: first use
- **WHEN** a repo with a `compose.yml` and no manifest is verified
- **THEN** the report says not runnable and includes a drafted manifest that names the compose file

### Requirement: Boot runs build, start, health and setup in order

`fc-runner` SHALL run `app.build` in the build phase, then `app.start` on the
internal network, then poll `app.health` until it returns 2xx or
`app.boot_timeout` passes, then run each `setup` command in order. Any step
that fails SHALL end the run `not_runnable` with reason `boot_failed`, the
failing step's name, its exit code and the last 200 lines of its output.
Each command SHALL be a `docker compose` call that `fc-runner` runs without a
shell, against a hardened copy of the compose model it froze before boot.

<!-- anchor: manifest-and-boot.boot -->

#### Scenario: a shell command
- **WHEN** `app.start` is `npm start && npm run seed`
- **THEN** the run ends `not_runnable`, reason `boot_failed`, naming `start`, and nothing runs

#### Scenario: a migration fails
- **WHEN** the second setup command exits 1
- **THEN** the run ends `not_runnable`, reason `boot_failed`, naming `setup[1]` and its output

#### Scenario: a slow health check
- **WHEN** the app answers 503 for 60 seconds and then 200, with `boot_timeout` 180s
- **THEN** boot succeeds

### Requirement: A boot removes the sandboxes killed runs left behind

Before it boots, `fc-runner` SHALL remove every labelled sandbox whose
resources all name an owner process on the same machine and PID namespace
that has exited, and every sandbox older than its maximum age. It MUST NOT
remove a sandbox whose owner still runs or cannot be checked, until that
sandbox outlives its maximum age.

<!-- anchor: manifest-and-boot.reap -->

#### Scenario: a run was killed a minute ago
- **WHEN** a run is killed with SIGKILL mid-boot and another run boots a minute later
- **THEN** the second boot removes the first run's containers and networks

#### Scenario: another run is still going
- **WHEN** a second sandbox was made by a process that is still running
- **THEN** the boot leaves it alone until it outlives its maximum age

### Requirement: Test users log in with seeded fake passwords

For each `auth.users` entry, `fc-runner` SHALL read `password_env` from the
app container's environment, log in through the UI (`auth.login: ui`) or the
API (`api`), and keep one browser storage state per role. A password MUST
NOT be written to any log, event or evidence file, and redaction SHALL treat
each value as a secret.

<!-- anchor: manifest-and-boot.test-users -->

#### Scenario: a role cannot log in
- **WHEN** the `admin` login fails at boot
- **THEN** the run ends `not_runnable`, reason `boot_failed`, naming the role, and the password does not appear in the output

### Requirement: fcx init drafts a manifest from what the repo has

`fcx init` SHALL detect a compose file, a Dockerfile, or package scripts
(`package.json`, `pyproject.toml`, `Gemfile`, `go.mod`) and write a draft
`.feature-complete.yml` with `TODO` comments where it guessed. It MUST NOT
overwrite an existing manifest without `--force`.

<!-- anchor: manifest-and-boot.init -->

#### Scenario: a Next.js repo with compose
- **WHEN** `fcx init` runs in a repo with `compose.yml` and `package.json`
- **THEN** the draft uses `docker compose` for build and start, and runs `npm test --` in the main service with `docker compose exec` for tests

#### Scenario: the compose file runs only data stores
- **WHEN** `fcx init` runs in a repo whose compose file has only a database and an S3 stand-in, such as `pgvector/pgvector` and `adobe/s3mock`
- **THEN** neither is the app: the draft's commands add `-f compose.fc.yml`, `base_url` names an `app` service, and a `TODO` lists the data stores and shows the app service to add

### Requirement: fcx init drafts a Dockerfile when the repo has none

`fcx init` SHALL draft a Dockerfile at the repo root for a Rails, Go, Python
or Node repo (checked in that order) that has none, and MUST NOT overwrite
one. The first line MUST be a `# TODO:` to review it. The draft MUST pin its
base images by tag, install packages only at build time, run as a non-root
user, listen on `0.0.0.0` on the port the manifest draft uses, and write
nothing outside `/tmp`. The manifest's `egress.build` MUST list the
registries the draft needs. `fcx init` MUST say it wrote the Dockerfile.

<!-- anchor: manifest-and-boot.init-dockerfile -->

#### Scenario: a Python repo with no Dockerfile
- **WHEN** `fcx init` runs in a repo with `pyproject.toml` and `uv.lock` and no Dockerfile
- **THEN** it writes a Dockerfile that installs the project with uv, starts as a non-root user, and begins with a `TODO` to review it, and `egress.build` lists `pypi.org` and `files.pythonhosted.org`

#### Scenario: a Dockerfile already exists
- **WHEN** `fcx init` runs in a repo that has a Dockerfile
- **THEN** the Dockerfile is unchanged and `fcx init` does not report writing one

### Requirement: fcx doctor proves the manifest works

`fcx doctor` SHALL validate the manifest, boot the app in the sandbox, hit the
health check, log in as every role and take one photo per role of
`app.base_url`, then stop. It SHALL also check the container runtime,
ffmpeg and the browser image. Each check SHALL print pass, warn or fail
with a fix. With
`--no-boot` it SHALL run only the checks that need no boot, report the boot
as skipped, and exit 0 when every check it ran passed.

<!-- anchor: manifest-and-boot.doctor -->

#### Scenario: Docker is not running
- **WHEN** `fcx doctor` runs and the Docker socket is unreachable
- **THEN** the container runtime check fails with the fix "start Docker" and the command exits 2

#### Scenario: the browser image is not pulled yet
- **WHEN** `fcx doctor` runs and the Playwright image is in neither the image list nor the build cache
- **THEN** the browser image check warns that the first run pulls it from `mcr.microsoft.com`, the boot still runs, and the warning alone does not make it exit 2

#### Scenario: checking the tools without a boot
- **WHEN** `fcx doctor --no-boot` runs where every tool check passes
- **THEN** it prints the boot as skipped for `--no-boot`, starts no fc-runner, and exits 0

### Requirement: Test users sign in without a real provider

The runner SHALL sign test users in without a real provider. For hosts named
in `auth.provider`, the gateway SHALL answer OIDC discovery, the JWKS, the
token endpoint and Cognito `InitiateAuth` with a key pair made for the run,
and the runner SHALL mint a token per test user with the claims in
`auth.users`. A `token` login SHALL take sessions a setup command prints as
JSON. `auth.token_in` SHALL put a token into the browser. Tokens MUST be
redacted.

#### Scenario: an app behind Cognito
- **WHEN** the app verifies tokens against a Cognito user pool's JWKS
- **THEN** the minted token for the `admin` user passes and the app signs it in

#### Scenario: a UI the browser cannot fill in
- **WHEN** `auth.token_in` names local storage key `session`
- **THEN** the browser starts each attempt with the token there and no login page is used

<!-- anchor: manifest-and-boot.test-provider -->

### Requirement: A CLI-only app needs no health check or base URL

The manifest SHALL accept no `app.health` and no `app.base_url` when
`surfaces` names only `cli`. Such a run MUST skip the health wait, the
baseline sweep and the browser.

#### Scenario: a command line tool
- **WHEN** a manifest has only `surfaces.cli` and no `app.health`
- **THEN** it validates and its criteria run through the shell tool

<!-- anchor: manifest-and-boot.cli-only -->
