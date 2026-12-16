---
description: Build fcx and fc-runner from source, put them on your PATH, and check them with fcx version and fcx doctor.
---

# Install the CLI

**Goal.** At the end you have `fcx` and `fc-runner` on your `PATH`, built
from the same commit, and `fcx doctor` passes its tool checks. There is no
release yet, so you build both from source.

You use `fcx` for every command. It starts `fc-runner`, which boots your app
in the [sandbox](../reference/glossary.md#sandbox) and drives it. `fcx
verify` needs both. The name is `fcx`, not `fc`, because bash and zsh have
an `fc` builtin that runs before anything on your `PATH`.

## Before You Start

- **Linux** to verify a change. `fc-runner` reaches the app's containers by
  their addresses on a Docker network, and Docker Desktop on macOS does not
  route to them. On macOS you can still build both binaries and run `fcx
  init`, `fcx map lint`, `fcx criteria` and `fcx doctor --no-boot`.
- **Docker**, running, with the `compose` and `buildx` plugins. The app
  always runs in Linux containers, never on your machine.
- **git**. `fcx` reads your change from a local repository.
- **Go 1.26 or later.**
- **ffmpeg** on your `PATH`. It turns browser recordings into the videos in
  a report. Without it a run still works, but its report has no videos.

## Steps

1. **Clone and build.** Build both binaries with `CGO_ENABLED=0`:

    ```bash
    git clone https://github.com/MattJColes/feature-complete.git
    cd feature-complete
    CGO_ENABLED=0 go build -o bin/ ./cmd/fcx ./cmd/fc-runner
    ```

    `CGO_ENABLED=0` matters for `fc-runner`. It copies itself into helper
    containers in the sandbox, so it must be a static binary. A dynamically
    linked one fails every boot with `the helper binary is dynamically
    linked; build fc-runner with CGO_ENABLED=0`.

    `go.mod` names a Go toolchain, and the `go` command downloads it if
    yours is older. Set `GOTOOLCHAIN=local` to stop that.

2. **Put both on your PATH, side by side.** `fcx` looks for `fc-runner` in
   its own folder first, then on `PATH`. Keeping them together means `fcx`
   never starts a runner from a different build.

    ```bash
    mkdir -p ~/.local/bin
    install -m 0755 bin/fcx bin/fc-runner ~/.local/bin/
    ```

    Use any folder on your `PATH`, such as `/usr/local/bin` with `sudo`.

3. **Check the versions.** Each binary prints its version, then the version
   of the contract the two use to talk to each other:

    ```bash
    fcx version
    fc-runner version
    ```

    A build from source prints a pseudo version made from the commit:

    ```text
    fcx 0.0.0-20261216002301-59283d7896e4
    contract 2.0
    ```

    `+dirty` on the end means the clone had uncommitted edits when you built
    it.

4. **Pull the browser image.** `fc-runner` drives a browser that runs in a
   Playwright server container. The first run pulls the image if it is
   missing, which needs network access to `mcr.microsoft.com` and makes that
   run slow. To pull it now instead:

    ```bash
    docker pull mcr.microsoft.com/playwright:v1.64.1-noble@sha256:2f05f8a734509a7b3f26a912639488ee08f58a7b292d14d62271bcff9038768f
    ```

    The image is pinned by digest in the source, so a newer build may pin a
    different one. If the image is missing, `fcx doctor` warns and prints
    the exact `docker pull` command for your build.

5. **Run the tool checks.** From any folder, run:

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
    pass  fc-runner          /home/you/.local/bin/fc-runner
    pass  container runtime  Docker 29.9.3
    pass  ffmpeg             /usr/bin/ffmpeg
    pass  browser image      mcr.microsoft.com/playwright:v1.64.1-noble@sha256:2f05f8a734509a7b3f26a912639488ee08f58a7b292d14d62271bcff9038768f
    skip  boot and login     --no-boot
    fcx doctor: 4 passed, 1 failed, 1 skipped
    fcx: doctor: 1 check failed
    ```

    Once your repository has a manifest, run `fcx doctor` there without
    `--no-boot`. It also boots your app. See
    [Check your setup with fcx doctor](check-your-setup-with-fcx-doctor.md).

## The Browser Driver

`fc-runner` also needs Playwright's driver, a copy of Node and the
Playwright package. It downloads them on its first run into your user cache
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
  `ffmpeg` and `browser image` checks. A `warn` on `browser image` only
  means the first run will pull it.

## Related

- [Verify your first change](../tutorial/verify-your-first-change.md)
- [Check your setup with fcx doctor](check-your-setup-with-fcx-doctor.md)
- [Connect a model](connect-a-model.md)
- [CLI reference](../reference/cli.md)
