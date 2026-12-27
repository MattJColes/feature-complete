---
description: Install fcx and fc-runner with Homebrew, download them from a release, or build them from source, then check them with fcx version and fcx doctor.
---

# Install the CLI

**Goal.** At the end you have `fcx` and `fc-runner` on your `PATH`, built
from the same release, and `fcx doctor` passes its tool checks. You
install both with Homebrew on macOS, download them from a GitHub release,
or build them from source.

You use `fcx` for every command. It starts `fc-runner`, which boots your app
in the [sandbox](../reference/glossary.md#sandbox) and drives it. `fcx
verify` needs both. The name is `fcx`, not `fc`, because bash and zsh have
an `fc` builtin that runs before anything on your `PATH`.

## Before You Start

- **Linux or macOS.** On Linux, `fcx` starts `fc-runner` beside it. On a
  Mac, `fcx` runs `fc-runner` in the release image instead, because a Mac
  cannot reach the app's containers by their addresses. See
  [Run on a Mac](run-on-a-mac.md).
- **Docker**, running, with the `compose` and `buildx` plugins. On a Mac,
  that is Docker Desktop, OrbStack or Colima. The app always runs in Linux
  containers, never on your machine.
- **git**. `fcx` reads your change from a local repository.
- **Go 1.26 or later**, only if you build from source.
- **ffmpeg** on your `PATH`, on Linux. It turns browser recordings into the
  videos in a report. Without it a run still works, but its report has no
  videos. On a Mac the release image carries its own.

## Install With Homebrew

On macOS, the Homebrew cask installs both binaries from the newest release,
side by side:

```bash
brew install --cask MattJColes/tap/feature-complete
```

It adds the `MattJColes/tap` tap if you do not have it yet. Every release
updates the cask, so `brew upgrade --cask feature-complete` moves you to the
newest one. Then carry on from step 4 below, and read
[Run on a Mac](run-on-a-mac.md). On Linux, use the release download.

## Steps

1. **Download a release.** Each
   [release](https://github.com/MattJColes/feature-complete/releases) has
   one archive per system, holding both binaries, and a `checksums.txt`.
   Pick yours: `linux` or `darwin`, then `amd64` or `arm64`. Windows gets a
   zip, but a run needs Linux or macOS.

    ```bash
    VERSION=0.25.0
    ARCHIVE=feature-complete_${VERSION}_linux_amd64.tar.gz
    BASE=https://github.com/MattJColes/feature-complete/releases/download/v${VERSION}
    curl -fsSLO "$BASE/$ARCHIVE"
    curl -fsSLO "$BASE/checksums.txt"
    ```

    Use the newest version on the releases page.

2. **Check the download.** `checksums.txt` holds the SHA-256 sum of every
   archive. This line checks yours and prints `OK`:

    ```bash
    grep " $ARCHIVE\$" checksums.txt | sha256sum -c -
    ```

    On macOS use `shasum -a 256 -c -` in place of `sha256sum -c -`. Stop
    if it does not print `OK`.

3. **Put both on your PATH, side by side.** `fcx` looks for `fc-runner` in
   its own folder first, then on `PATH`. Keeping them together means `fcx`
   never starts a runner from a different release.

    ```bash
    tar -xzf "$ARCHIVE" fcx fc-runner
    mkdir -p ~/.local/bin
    install -m 0755 fcx fc-runner ~/.local/bin/
    ```

    Use any folder on your `PATH`, such as `/usr/local/bin` with `sudo`.

4. **Check the versions.** Each binary prints its version, then the version
   of the contract the two use to talk to each other:

    ```bash
    fcx version
    fc-runner version
    ```

    A release prints its version:

    ```text
    fcx 0.25.0
    contract 4.5
    ```

5. **Pull the browser image.** `fc-runner` drives a browser that runs in a
   Playwright server container. The first run pulls the image if it is
   missing, which needs network access to `mcr.microsoft.com` and makes that
   run slow. To pull it now instead:

    ```bash
    docker pull mcr.microsoft.com/playwright:v1.64.1-noble@sha256:2f05f8a734509a7b3f26a912639488ee08f58a7b292d14d62271bcff9038768f
    ```

    The image is pinned by digest in each release, so a newer release may
    pin a different one. If the image is missing, `fcx doctor` warns and prints
    the exact `docker pull` command for your build. On a Mac, the first boot
    also pulls the release image `fc-runner` runs in.

6. **Run the tool checks.** From any folder, run:

    ```bash
    fcx doctor --no-boot
    ```

    It checks the [manifest](../reference/glossary.md#manifest), `fc-runner`,
    Docker, ffmpeg and the browser image. Outside a repository with a
    manifest, the first check fails with `fix: run fcx init to draft one`.
    That is expected here. Every other line should read `pass`:

    ```text
    fail  manifest           no .feature-complete.yml here
          fix: run fcx init to draft one
    pass  fc-runner          host mode: /home/you/.local/bin/fc-runner
    pass  container runtime  Docker 29.9.3
    pass  ffmpeg             /usr/bin/ffmpeg
    pass  browser image      mcr.microsoft.com/playwright:v1.64.1-noble@sha256:2f05f8a734509a7b3f26a912639488ee08f58a7b292d14d62271bcff9038768f
    skip  boot and login     --no-boot
    fcx doctor: 4 passed, 1 failed, 1 skipped
    fcx: doctor: 1 check failed
    ```

    On a Mac the `fc-runner` line reads `container mode` and names the
    image, and the `ffmpeg` line says it is in that image.

    Once your repository has a manifest, run `fcx doctor` there without
    `--no-boot`. It also boots your app. See
    [Check your setup with fcx doctor](check-your-setup-with-fcx-doctor.md).

## Build From Source

Build from source to try a change that is not released yet, or for a system
with no archive. You need Go 1.26 or later.

```bash
git clone https://github.com/MattJColes/feature-complete.git
cd feature-complete
CGO_ENABLED=0 go build -o bin/ ./cmd/fcx ./cmd/fc-runner
install -m 0755 bin/fcx bin/fc-runner ~/.local/bin/
```

`CGO_ENABLED=0` matters for `fc-runner`. It copies itself into helper
containers in the sandbox, so it must be a static binary. A dynamically
linked one fails every boot with `the helper binary is dynamically linked;
build fc-runner with CGO_ENABLED=0`.

`go.mod` names a Go toolchain, and the `go` command downloads it if yours is
older. Set `GOTOOLCHAIN=local` to stop that.

A build from source prints a pseudo version made from the commit, such as
`fcx 0.0.0-20261216002301-59283d7896e4`. `+dirty` on the end means the
clone had uncommitted edits when you built it. Then carry on from step 5.

## The Browser Driver

On Linux, `fc-runner` also needs Playwright's driver, a copy of Node and the
Playwright package. On a Mac the release image carries them. It downloads them on its first run into your user cache
folder, such as `~/.cache/ms-playwright-go/1.64.1`. To download them ahead
of time, run `fc-runner driver`. It prints where the driver is:

```text
playwright driver: /home/you/.cache/ms-playwright-go/1.64.1
```

On a machine with no internet access, copy a driver folder over and set
`PLAYWRIGHT_DRIVER_PATH` to it. `fcx` passes that variable, and
`PLAYWRIGHT_NODEJS_PATH`, through to `fc-runner`.

## Check It Worked

- `fcx version` and `fc-runner version` print the same version and the same
  contract version.
- `fcx doctor --no-boot` passes the `fc-runner`, `container runtime`,
  `ffmpeg` and `browser image` checks. A `warn` on `browser image`, or on
  `fc-runner` on a Mac, only means the first run will pull that image.

## Upgrade or Roll Back

Keep the original archive, checksums, image digest and Action commit.
Back up your run folders before upgrading. Use the download and checksum
steps above to install the new pair together. Pin both CI workflows to
the same release commit. Check both versions and run `fcx doctor`.
Start a fresh run on the new release.

If versions differ or proof is missing, pause the rollout. Restore the
previous checked pair, image and workflow pins. Use the original tools
to resume saved runs. Check a known change and open its report before
resuming wider use.

Only the latest minor release gets security fixes. For help, open an
[issue](https://github.com/MattJColes/feature-complete/issues/new)
with versions and a synthetic example. [Report suspected vulnerabilities
privately](https://github.com/MattJColes/feature-complete/security/advisories/new).
Keep logs, recordings and private code out of public reports.

## Related

- [Verify your first change](../tutorial/verify-your-first-change.md)
- [Run on a Mac](run-on-a-mac.md)
- [Check your setup with fcx doctor](check-your-setup-with-fcx-doctor.md)
- [Connect a model](connect-a-model.md)
- [CLI reference](../reference/cli.md)

See [Not Supported Yet](../explanation/what-it-works-with.md#not-supported-yet)
and [Out of Scope](../explanation/what-it-works-with.md#out-of-scope) for workarounds.
