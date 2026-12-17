---
description: Why fcx runs fc-runner inside the release image on a Mac, and how that container reaches the sandbox without opening a port.
---

# 0015: The Runner in a Container on macOS

- **Status:** accepted; closes open question 10
- **Date:** 2026-12-17

## Context

`fc-runner` drives the app, the browser and the helper containers at their
addresses on the run network. A Linux host can reach those addresses. Docker
Desktop, OrbStack and Colima run containers inside a virtual machine, so a
Mac cannot. The Homebrew `fc-runner` is also built for macOS, and the helper
containers need a static Linux binary.

So until now a Mac could run only `fcx doctor --no-boot`. A developer had to
push to CI to see a run.

## Decision

**On macOS, `fcx` runs `fc-runner` in the release image.** The image is
built for `linux/arm64` and `linux/amd64`, so Apple silicon runs it natively.
`fcx` starts the image of its own version. Only a release version maps to
an image, so a development build needs `FC_RUNNER_IMAGE` to name one.

The container gets:

- the Docker socket. On macOS the mount source is `/var/run/docker.sock`,
  because bind sources resolve inside the virtual machine. On Linux it is
  the current context's socket path. A `tcp` or `ssh` context is refused;
- the run folder, any tool output folders and any CA bundle the host
  names, mounted at the same absolute paths, so every path `fc-runner`
  hands Docker is valid inside the virtual machine. The repository root is
  not mounted;
- only the allowlisted environment `fcx` already builds
  ([0001](0001-split-along-the-trust-boundary.md)), less the variables that
  only mean something on the host (`PATH`, `HOME`, the `DOCKER_*` ones) and
  any variable that points at a credential file;
- its own name in `FC_SELF_CONTAINER`, `--init` and `no-new-privileges`.

**Who it runs as.** On Linux the runner runs as the host user, with the
socket's group and every capability dropped. On macOS it runs as root
inside the container, because Docker Desktop's shared folders need that to
read and write the run folder. The container is still the only thing with
the socket, and it runs no pull request code.

**The runner joins each run network.** After it creates a run network,
`fc-runner` connects its own container to it. It then reaches the app, the
browser and the gateway as it does on Linux. It leaves the network before
removing it. Its container opens no port.

**Events and cancelling are unchanged.** NDJSON events come over standard
output. Cancelling stops the container with the usual grace period, so the
runner's own cleanup runs.

**Model credentials pass as environment values.** Keys pass as today. For
an AWS profile or SSO login, `fcx` resolves short-lived credentials on the
host and passes them in. No credential file is mounted. Vertex AI, which
reads a credential file, does not work on a Mac yet.

**The switch.** `FC_RUNNER=container` or `FC_RUNNER=host` sets the mode.
Runs that boot the app default to `container` on macOS and `host` elsewhere.
The maintainer chose native defaults for `fcx criteria` and the runner check
in `fcx doctor --no-boot`. Neither needs the run network. The latter still
checks the Docker engine and browser image to diagnose setup problems.
An explicit `FC_RUNNER` takes precedence for both commands.

**Mac check.** On Apple silicon with OrbStack, a root process in the image
reached the engine through the VM's `/var/run/docker.sock`. A file it wrote
with mode 0600 under the shared home folder was readable by the Mac user.
The invoices app passed all 13 doctor checks. A scripted model drove one
Notes archive API check. The first run missed the base photos because
Notes sent its redirect before committing the session. After the fix,
both logins and all four visual comparisons ran. The API check verified
and the sandbox left no containers or networks for that run.
These checks did not cover Docker Desktop or Colima.

Linux CI runs the
container mode too, because GitHub's macOS runners have no Docker. This is
also phase 2 task 35, done early: CI uses the same image.

## Consequences

- The runner's container holds the Docker socket. As a host process it
  could already use Docker, so it gains nothing. Sandbox containers still
  never get the socket.
- A repository outside the folders Docker shares (`/Users` on Docker
  Desktop) cannot be mounted. `fcx` names the path and the setting to change.
- Windows is not covered. WSL2 users run the Linux path inside WSL.
- A Mac pulls an image of several hundred megabytes on first use.

## Sources

- Docker Desktop file sharing:
  <https://docs.docker.com/desktop/settings-and-maintenance/settings/#file-sharing>
- `docker network connect`:
  <https://docs.docker.com/reference/cli/docker/network/connect/>
- Open question 10 in [open questions](open-questions.md).
