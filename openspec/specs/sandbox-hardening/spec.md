# sandbox-hardening Specification

## Purpose

How the sandbox keeps pull request code away from secrets and the internet,
and how the post job handles the verify job's output as hostile data.
Decisions: ADR 0003 and ADR 0005.

## Requirements

### Requirement: The runner and sandbox hold no forge secrets

`fcx` SHALL start `fc-runner` with an allowlisted environment: the
credentials of the configured `model.provider` only (for `bedrock`, the
AWS credential chain's variables, including `AWS_SESSION_TOKEN`), the
runtime's own settings and the container runtime socket. Every other
`*_TOKEN`, forge variable and store credential MUST be dropped. No credential
of any kind SHALL be passed into a sandbox container.

<!-- anchor: sandbox-hardening.runner-env -->

#### Scenario: cloud credentials for a different purpose
- **WHEN** `model.provider` is `anthropic` and `AWS_SECRET_ACCESS_KEY` is set for an S3 evidence store
- **THEN** `fc-runner` receives `ANTHROPIC_API_KEY` and no AWS variable

#### Scenario: a build script dumps its environment
- **WHEN** the app's build step prints `env`
- **THEN** the output holds no token, key or password from the host

### Requirement: Egress is limited to the build allowlist, then closed

The build phase SHALL reach only the hosts in `egress.build`, through an
allowlisting proxy that `fc-runner` starts. The proxy also lets through the
hosts of the registry mirrors in `fc-runner`'s own `FC_REGISTRY_MIRRORS`;
the manifest and the pull request cannot add one. The run phase SHALL put
the app, its services, the gateway, the browser and the probes on a Docker network
created with `--internal`, and stop the proxy.

<!-- anchor: sandbox-hardening.egress -->

#### Scenario: the app phones home at runtime
- **WHEN** the running app requests `https://telemetry.example.com`
- **THEN** the gateway answers locally or refuses it, and direct connections fail

#### Scenario: the operator set a registry mirror
- **WHEN** `FC_REGISTRY_MIRRORS` is `mirror.gcr.io` and `egress.build` does not list it
- **THEN** the build proxy lets `mirror.gcr.io` through, and allows no other host the manifest did not list

### Requirement: Containers run with least privilege

Every sandbox container SHALL run as a non-root user with `--cap-drop ALL`,
`--security-opt no-new-privileges`, a read-only root filesystem with tmpfs
for scratch paths, and memory, CPU and PID limits (defaults to tune: 4 GB,
2 CPUs, 512 PIDs; the browser container 2 GB, 2 CPUs, 1024 PIDs). It MUST
NOT mount the Docker socket or any host path but its own workspace.

<!-- anchor: sandbox-hardening.least-privilege -->

#### Scenario: a fork bomb
- **WHEN** a test spawns processes without limit
- **THEN** the PID limit stops it and the test audit records the failure

### Requirement: gVisor is used when available and required for forks

When `runsc` is installed, `fc-runner` SHALL use it as the container runtime.
A maintainer opt-in run of a fork pull request MUST use `runsc` or an
ephemeral VM runner and SHALL end `not_runnable` without one.

<!-- anchor: sandbox-hardening.gvisor -->

#### Scenario: an opted-in fork without gVisor
- **WHEN** `/fc verify` on a fork dispatches to a runner without `runsc`
- **THEN** the run ends `not_runnable` with a message naming the requirement

### Requirement: The post job treats the artifact as hostile

The post job SHALL refuse an artifact over the bundle cap, validate the
result and index against their schemas, check every file's SHA-256, size and
sniffed content type against the index, refuse paths outside `evidence/` and
symlinks, re-run the verdict rules, and re-render the reports itself. It MUST
NOT check out or run pull request code, and MUST NOT publish HTML from the
artifact.

<!-- anchor: sandbox-hardening.artifact -->

#### Scenario: a PNG that is really HTML
- **WHEN** an item says `image/png` but its bytes start with `<html`
- **THEN** the post job refuses the item and posts a validation notice

### Requirement: Mutation tools come from the release, never the network

`fc-runner` SHALL take gremlins, mutmut and Stryker only from the mutation
tools image pinned by digest in its own build, and SHALL install them with
no network. The mutation container SHALL get the head build's limits and no
network. The tools MUST NOT add a host to `egress.build`, and the manifest
MUST NOT choose a tool version.

<!-- anchor: sandbox-hardening.mutation-tools -->

#### Scenario: the tools image does not match its digest
- **WHEN** the pulled tools image's digest differs from the pinned one
- **THEN** the mutation check skips with that reason and no tool runs

#### Scenario: a mutant reaches for the network
- **WHEN** mutated code opens a connection to `pkg.example.com` during a test
- **THEN** the connection fails, because the mutation container has no network

### Requirement: Remote execution requires an explicit trusted host

fcx SHALL use remote placement only when the operator selects it, with a Docker SSH alias and a non-root socket group. It MUST check the shared run directory before sending model credentials. The remote fc-runner MUST use the same Docker sandbox adapter, allowlisted environment and durable run directory as a local container.

<!-- anchor: sandbox-hardening.remote -->

#### Scenario: the run directory is missing
- **WHEN** the remote engine cannot remove a fresh marker in the shared run directory
- **THEN** fcx reports the sandbox as unavailable without launching fc-runner or passing model credentials

#### Scenario: the runner stops mid-run
- **WHEN** a remote runner crashes after starting the run
- **THEN** fcx keeps the run key and workspace for recovery and does not switch to a local engine

#### Scenario: the SSH client loses contact
- **WHEN** the Docker client loses contact before or after the first runner event
- **THEN** fcx preserves the shared checkouts for teardown, writes no substitute result and tells the operator to check the runner has stopped before retrying
- **AND** a retry reuses a finished result and clears the retained checkouts, or resumes the unfinished run

#### Scenario: cancellation
- **WHEN** the operator cancels a connected remote run
- **THEN** fcx asks the selected engine to stop its runner with the normal cleanup grace period
