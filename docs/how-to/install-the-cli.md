---
description: Install the fcx and fc-runner binaries from a release, Homebrew, the container image or source, and check that their versions match.
---

# Install the CLI

**Goal.** This page is for a developer who wants to run feature-complete on
their own machine. At the end you have `fcx` and `fc-runner` on your `PATH`,
at the same version, and you know where the browser and ffmpeg come from.
`fcx` is the host side and `fc-runner` is the sandbox side
([ADR 0001](../decisions/0001-split-along-the-trust-boundary.md)). Every
channel ships both, and `fcx verify` needs both. The name is `fcx`, not
`fc`, because bash and zsh have an `fc` builtin that runs before anything on
your `PATH`.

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

2. **Homebrew.** Each release generates a Homebrew cask named
   `feature-complete` that installs both binaries. The
   release keeps it as the `homebrew-cask` artifact of its workflow run.
   Publishing it to the `MattJColes/homebrew-tap` tap is not automated yet,
   so until it is, install from a release archive.

3. **Release archive.** Download the archive for your platform from the
   [GitHub releases page](https://github.com/MattJColes/feature-complete/releases).
   Archives are named `feature-complete_<version>_<os>_<arch>`, where
   `<os>` is `linux`, `darwin` or `windows` and `<arch>` is `amd64` or
   `arm64`. They are `.tar.gz` files, except on Windows, which gets a
   `.zip`. Each holds `fcx`, `fc-runner`, the licence and the README.
   `checksums.txt` lists the SHA-256 of every archive, and one build
   provenance attestation covers them all. Check both before you unpack:

    ```bash
    sha256sum --ignore-missing -c checksums.txt
    gh attestation verify <archive> --repo MattJColes/feature-complete
    ```

    Put `fcx` and `fc-runner` in the same folder on your `PATH`.

4. **Container image.** The image holds both binaries, ffmpeg, git, the
   docker CLI with its compose and buildx plugins, and playwright-go's
   driver: Playwright 1.64.1 and Node 24.21.0. axe-core is built into
   `fc-runner`. The browser itself, Chromium 1248, runs from a separate
   Playwright server image pinned by digest. The image is tagged `X.Y.Z`,
   `X` and `latest`, for linux/amd64 and linux/arm64. Nothing in it is
   downloaded at run time: `PLAYWRIGHT_DRIVER_PATH` points at the driver.

    ```bash
    docker pull ghcr.io/mattjcoles/feature-complete:1
    ```

    The image runs `fcx`. It runs as a non-root user, so give it the
    Docker socket's group. To check the image's tools against a repo,
    mount the socket and the repo and pass `--no-boot`:

    ```bash
    docker run --rm \
      -v /var/run/docker.sock:/var/run/docker.sock \
      --group-add "$(stat -c %g /var/run/docker.sock)" \
      -v "$PWD:/repo:ro" \
      ghcr.io/mattjcoles/feature-complete:1 doctor --no-boot --output /tmp/doctor
    ```

    `--no-boot` skips booting the app, so the last line reads `5 passed,
    0 failed, 1 skipped`. Booting from the image, and `fcx verify`, do not
    work yet. The runner inside the
    container would have to join the
    [sandbox](../reference/glossary.md#sandbox)'s run network to reach the
    app, and that arrives with the composite GitHub Action in phase 2.

5. **macOS and Windows.** Docker Desktop cannot reach a container on an
   internal network from the host. So on those hosts `fcx verify` is meant
   to run `fc-runner` inside the release image, next to the Playwright
   server container ([open question 10](../decisions/open-questions.md)).
   That is not built yet. Today `fcx verify` needs Linux, where `fc-runner`
   runs on the host. `fcx doctor --no-boot` works from the image on any host
   (step 4).

6. **Build from source.** Clone the repo and build both commands with Go
   1.26 or later. CI runs the same command on Linux and macOS, and there is
   no make target:

    ```bash
    git clone https://github.com/MattJColes/feature-complete.git
    cd feature-complete
    CGO_ENABLED=0 go build -o bin/ ./cmd/fcx ./cmd/fc-runner
    ```

    `go.mod` has a `toolchain` line, so the `go` command fetches that
    toolchain itself unless you set `GOTOOLCHAIN=local`. The binaries land in `bin/`. Go stamps the
    version from git: a build at a release tag prints that release, and any
    other build prints a pseudo version such as
    `0.0.0-20261214234107-66d4ca4eea85+dirty`.

    A source build outside the image also needs ffmpeg on your `PATH`.
    playwright-go downloads its driver and Node from npm and nodejs.org on
    first run ([ADR 0012](../decisions/0012-browser-automation.md)). An
    offline machine sets `PLAYWRIGHT_DRIVER_PATH`, and optionally
    `PLAYWRIGHT_NODEJS_PATH`, to a driver it already has. `fcx` passes both
    to `fc-runner`. `fc-runner driver` prints the driver's folder, and
    downloads the driver first if it is missing, so offline it fails on a
    missing driver instead of starting a run that cannot open a browser.

7. **Check the versions.** Both binaries print their version and the run
   contract version:

    ```bash
    fcx version
    fc-runner version
    ```

    Each prints two lines, the binary's version and then the contract
    version:

    ```text
    fcx 1.4.2
    contract 1.2
    ```

## Check It Worked

- `fcx version` and `fc-runner version` print the same release.
- Both print the same major
  [contract version](../reference/glossary.md#contract-version). `fcx`
  refuses a result from a different major.
- `fcx doctor`, run in a repo with a manifest, passes its container runtime
  and ffmpeg checks. See
  [Check your setup with fcx doctor](check-your-setup-with-fcx-doctor.md).

## Related

- [Verify your first change](../tutorial/verify-your-first-change.md)
- [CLI reference](../reference/cli.md)
- [Releasing](releasing.md)
- [ADR 0010: Go for both binaries](../decisions/0010-go-for-both-binaries.md)
