# distribution Specification

## Purpose

How feature-complete is built, versioned and shipped: GoReleaser binaries, a
container image with the browser and tools, a composite GitHub Action, a
GitLab CI template and a Homebrew cask, versioned by release-please from
conventional commits, as lgtmaybe is. Decision: ADR 0010.

## Requirements

### Requirement: Releases come from conventional commits

`release-please` SHALL keep a release pull request from conventional commits
on `main`, and merging it SHALL tag `vX.Y.Z`, create the GitHub release and
run the publish jobs in the same workflow. `commitlint` MUST gate pull request
titles and commits, with the types listed in `commitlint.config.cjs`
(the conventional set plus `spec`, `deps` and `spike`).

#### Scenario: a feat commit lands
- **WHEN** a `feat:` commit merges to `main`
- **THEN** the release pull request proposes a minor version bump

### Requirement: GoReleaser builds both binaries for every platform

Each release SHALL publish `fcx` and `fc-runner` for Linux, macOS and Windows
on amd64 and arm64 as archives with SHA-256 checksums and build provenance
attestations, built with `CGO_ENABLED=0`.

#### Scenario: a release asset is checked
- **WHEN** a user runs `gh attestation verify` on a downloaded archive
- **THEN** it verifies against the release workflow

### Requirement: The image carries everything a run needs

`ghcr.io/mattjcoles/feature-complete` SHALL contain both binaries, ffmpeg,
the pinned Playwright driver and Node, axe-core, and at the `standard` probe
level's pinned scanner image references, for linux/amd64 and linux/arm64,
tagged `X.Y.Z`, `X` and `latest`. The browser itself SHALL run from the
Playwright server image pinned by digest.

#### Scenario: a CI job pulls the image
- **WHEN** the Action runs `fcx verify`
- **THEN** no download from npm or nodejs.org happens at run time

### Requirement: fc-runner in the image joins each run network

When `fc-runner` runs in a container, named by `FC_SELF_CONTAINER`, it SHALL
connect that container to each run network it creates and disconnect it
before removing the network. The container MUST publish no port. The
workspace is mounted at its host path, so every path the runner hands
Docker resolves on the host. A runner on the host joins nothing. Decision:
open question 10.

<!-- anchor: distribution.runner-joins-run-network -->

#### Scenario: fcx doctor boots from the image
- **WHEN** `fcx doctor` runs in the image with the Docker socket and the repo mounted at its host path
- **THEN** the boot, login and photos pass, a probe from the app container finds no open port on the runner's container, and no network or container labelled with the sandbox is left

#### Scenario: the runner on the host
- **WHEN** `FC_SELF_CONTAINER` is not set
- **THEN** the sandbox makes no `docker network connect` call

### Requirement: CI integrations wrap the same CLI

The composite Action (`uses: MattJColes/feature-complete@v1`) SHALL take a
`command` input (`verify` or `post`), do the OIDC exchange for keyless
models, and run the image. The GitLab template SHALL define the verify and
post jobs. Both SHALL call `fcx` and add no logic of their own.

#### Scenario: the major tag moves
- **WHEN** v1.4.0 is released
- **THEN** the `v1` tag of the Action points at it

### Requirement: Homebrew installs both binaries

The `homebrew` job in `release.yml` SHALL update the cask in
`MattJColes/homebrew-tap` with the one GoReleaser generates from the release
archives, and install it on macOS as a gate before committing, as lgtmaybe's
does. The gate passes only when `fcx version` and `fc-runner version` print
the release. GoReleaser generates a cask, not a
formula, because it has deprecated formulas for prebuilt binaries.

#### Scenario: a broken cask
- **WHEN** the generated cask fails `brew install --cask`
- **THEN** the tap is not updated and the workflow fails

#### Scenario: no tap token
- **WHEN** the repo secret `HOMEBREW_TAP_TOKEN` is not set
- **THEN** the `homebrew` job fails saying so, and the release itself stays published
