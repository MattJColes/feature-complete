---
description: Install the fc and fc-runner binaries from a release, Homebrew, the container image or source, and check that their versions match.
---

# Install the CLI

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This page is for a developer who wants to run feature-complete on
their own machine. At the end you have `fc` and `fc-runner` on your `PATH`,
at the same version, and you know where the browser and ffmpeg come from.
`fc` is the host side and `fc-runner` is the sandbox side
([ADR 0001](../decisions/0001-split-along-the-trust-boundary.md)). Every
channel ships both, and `fc verify` needs both.

## Before You Start

- Linux, macOS or Windows, on amd64 or arm64.
- Docker, or another runtime that runs Linux containers. The
  [sandbox](../reference/glossary.md#sandbox) always runs in containers.
- To build from source: Go 1.26 or later, which DBOS Transact Go needs.

## Steps

1. **Pick a channel.** Releases are built by GoReleaser with
   `CGO_ENABLED=0`. You can install from GitHub Releases, from Homebrew, from
   the container image `ghcr.io/mattjcoles/feature-complete`, or from source.
   Pick the image if you use macOS or Windows (step 5).

2. **Homebrew.** The formula lives in the `MattJColes/homebrew-tap` tap and
   installs both binaries. TODO(task-24): the formula name and the exact
   `brew install` command.

3. **Release archive.** Download the archive for your platform from the
   [GitHub releases page](https://github.com/MattJColes/feature-complete/releases).
   Each archive has a SHA-256 checksum and a build provenance attestation.
   Check the attestation before you unpack it:

    ```bash
    gh attestation verify <archive> --repo MattJColes/feature-complete
    ```

    Put `fc` and `fc-runner` in the same folder on your `PATH`.
    TODO(task-24): the archive names and the checksum file name.

4. **Container image.** The image holds both binaries, ffmpeg, the pinned
   Playwright driver and Node, and axe-core. It is tagged `X.Y.Z`, `X` and
   `latest`. The browser itself runs from a separate Playwright server image
   pinned by digest.

    ```bash
    docker pull ghcr.io/mattjcoles/feature-complete:1
    ```

    TODO(task-24): how to run `fc verify` from the image against a local
    repo, with the mounts it needs.

5. **macOS and Windows.** Docker Desktop cannot reach a container on an
   internal network from the host. So on those hosts `fc verify` runs
   `fc-runner` inside the release image, next to the Playwright server
   container ([open question 10](../decisions/open-questions.md)). On
   Linux, `fc-runner` may run on the host. TODO(task-24): how `fc` finds the
   image and which tag it uses.

6. **Build from source.** Clone the repo and build both commands with Go
   1.26 or later. CI runs the same command on Linux and macOS, and there is
   no make target:

    ```bash
    git clone https://github.com/MattJColes/feature-complete.git
    cd feature-complete
    CGO_ENABLED=0 go build -o bin/ ./cmd/fc ./cmd/fc-runner
    ```

    `go.mod` has a `toolchain` line, so the `go` command fetches that
    toolchain itself unless you set `GOTOOLCHAIN=local`. The binaries land in `bin/`. Go stamps the
    version from git: a build at a release tag prints that release, and any
    other build prints a pseudo version such as
    `0.0.0-20261214234107-66d4ca4eea85+dirty`.

    A source build outside the image also needs ffmpeg on your `PATH`. playwright-go
    downloads its driver, Node and Chromium on first run
    ([ADR 0012](../decisions/0012-browser-automation.md)). An offline machine
    sets `PLAYWRIGHT_DRIVER_PATH` and `PLAYWRIGHT_NODEJS_PATH` instead.

7. **Check the versions.** Both binaries print their version and the run
   contract version:

    ```bash
    fc version
    fc-runner version
    ```

    Each prints two lines, the binary's version and then the contract
    version:

    ```text
    fc 1.4.2
    contract 1.1
    ```

## Check It Worked

- `fc version` and `fc-runner version` print the same release.
- Both print the same major
  [contract version](../reference/glossary.md#contract-version). `fc`
  refuses a result from a different major.
- `fc doctor`, run in a repo with a manifest, passes its container runtime
  and ffmpeg checks. See
  [Check your setup with fc doctor](check-your-setup-with-fc-doctor.md).

## Related

- [Verify your first change](../tutorial/verify-your-first-change.md)
- [CLI reference](../reference/cli.md)
- [Releasing](releasing.md)
- [ADR 0010: Go for both binaries](../decisions/0010-go-for-both-binaries.md)
