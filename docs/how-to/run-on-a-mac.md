---
description: Run fcx verify and fcx doctor on a Mac with Docker Desktop, OrbStack or Colima, where fc-runner runs in the release image.
---

# Run on a Mac

**Goal.** At the end `fcx doctor` boots your app on a Mac, and `fcx verify`
runs there as it does on Linux. You need one Docker engine and the `fcx`
cask. `fcx` runs `fc-runner` inside the release image for you.

## Before You Start

- `fcx` installed with Homebrew. See [Install fcx](install-the-cli.md).
- One of these, running:
    - [Docker Desktop](https://docs.docker.com/desktop/setup/install/mac-install/);
    - [OrbStack](https://orbstack.dev/);
    - [Colima](https://github.com/abiosoft/colima), with the `docker` CLI
      and its `compose` and `buildx` plugins.
- Your repository in your home folder, under `/Users`. See
  [Paths Outside /Users](#paths-outside-users).
- A repository with a [manifest](../reference/glossary.md#manifest). See
  [Write a manifest](write-a-manifest.md).

## Steps

1. **Check Docker answers.**

    ```bash
    docker version --format '{{.Server.Version}}'
    ```

    It prints the engine's version. An error here means the engine is not
    running, or the `docker` CLI points at another one. `docker context ls`
    shows which one it uses.

2. **Run fcx doctor in your repository.**

    ```bash
    fcx doctor
    ```

    The `fc-runner` line says where `fc-runner` runs:

    ```text
    pass  fc-runner          container mode: ghcr.io/mattjcoles/feature-complete:0.3.0
    ```

    The first boot pulls that image, so the line is a `warn` until then.
    The rest of the output is the same as on Linux. See
    [Check your setup with fcx doctor](check-your-setup-with-fcx-doctor.md).

3. **Verify a change.**

    ```bash
    fcx verify
    ```

    The report, videos and photos land in `.fc/runs/` in your repository,
    as on Linux.

## How It Works

Docker Desktop, OrbStack and Colima run the Docker engine in a Linux VM.
`fc-runner` reaches the app and the browser at their addresses on the
[sandbox](../reference/glossary.md#sandbox)'s internal network, and a Mac
cannot route to that network. So on a Mac, `fcx` runs `fc-runner` in a
container. That container joins each run network the sandbox makes, and
leaves it before the network is removed.

The container is a `docker run` of `ghcr.io/mattjcoles/feature-complete`,
tagged with `fcx`'s own version, so the two always agree. It gets:

- the engine's socket, so `fc-runner` can start the sandbox;
- the run folder, at the same path as on your Mac, so every path it hands
  Docker means the same thing to the engine;
- the same allowlisted environment `fcx` gives `fc-runner` on Linux, and
  nothing else.

It publishes no port. `fcx` reads its events from its output, as it does
from a runner on the host. Ctrl-C stops the container with `docker stop`,
which gives `fc-runner` two minutes to remove the sandbox.

See [How a run works](../explanation/how-a-run-works.md) and the
[security model](../explanation/security-model.md).

## Choose Where fc-runner Runs

For `fcx criteria`, install the native `fc-runner` next to `fcx` or on
`PATH`. The command needs no Docker engine or release image by default.
`fcx doctor --no-boot` checks the same binary. It still reports Docker
and browser image problems so you can fix them before a full run.

To use the image for either command, prefix it with `FC_RUNNER=container`.
For example, run `FC_RUNNER=container fcx criteria`.

Two variables change the defaults:

| Variable | Default | What it does |
|---|---|---|
| `FC_RUNNER` | `container` for sandbox runs on a Mac, `host` otherwise | `host` runs `fc-runner` as a process beside `fcx`. `container` runs it in the image, on Linux too. `remote` uses a trusted Linux engine over SSH. |
| `FC_RUNNER_IMAGE` | `ghcr.io/mattjcoles/feature-complete:<fcx version>` | The image to run `fc-runner` from. |

A build from source has no release image of its own version. Build the
image from the same tree and point `FC_RUNNER_IMAGE` at it. The
`Dockerfile` explains the build context it expects.

## Model Credentials

An API key such as `ANTHROPIC_API_KEY` passes into the container by name, as
on Linux. Its value never appears on the `docker run` command line.

Credentials kept in files work differently, because `fcx` mounts no
credential file into the container:

- **Bedrock.** `fcx` resolves the AWS credential chain on your Mac, so a
  profile or an `aws sso login` works. It passes the short-lived keys and
  the region it found. A run that outlasts the keys fails its model calls,
  so log in again before a long run.
- **Vertex.** Not supported on a Mac yet. Google's credentials come from a
  file, such as the one `gcloud auth application-default login` writes,
  and the container cannot read it.
- **Azure.** Use a key, or a service principal with `AZURE_CLIENT_ID`,
  `AZURE_TENANT_ID` and `AZURE_CLIENT_SECRET`. An `az login` session is a
  file, so it does not reach the container.
- **ollama.** `localhost` inside the container is the container itself.
  Set `model.api_base` to `http://host.docker.internal:11434`.

A proxy on your Mac's loopback, such as `HTTPS_PROXY=http://127.0.0.1:3128`,
becomes `host.docker.internal` inside the container. See
[Connect a model](connect-a-model.md).

## Troubleshooting

### Docker Is Not Running

A run ends `not_runnable` with reason `sandbox_unavailable`, and the
detail reads:

```text
Docker is not running, or fcx cannot reach it (...): start Docker Desktop, OrbStack or Colima, then try again
```

Start your engine and check `docker version` prints a server version.

### The Docker Socket Is Not Found

The detail names the Docker endpoint, such as `tcp://...` or `ssh://...`.
Container mode needs an engine on a local socket. Run `docker context ls`
and switch to your local engine with `docker context use`, such as
`docker context use desktop-linux`, `orbstack` or `colima`.

`fcx` mounts `/var/run/docker.sock` from inside the engine's VM, not the
socket your context names on your Mac. Docker Desktop, OrbStack and Colima
use that path. On Apple silicon with OrbStack, a file written as root in
the shared run folder was readable from the Mac account that started the run.

### The Image Cannot Be Pulled

```text
could not pull fc-runner's image ghcr.io/mattjcoles/feature-complete:0.3.0 (...): check this machine can reach its registry, or set FC_RUNNER_IMAGE to an image you have
```

Check you can reach `ghcr.io`, then pull it yourself:

```bash
docker pull ghcr.io/mattjcoles/feature-complete:0.3.0
```

A build from source prints `fcx dev is not a release` instead. Set
`FC_RUNNER_IMAGE` as in [Choose Where fc-runner Runs](#choose-where-fc-runner-runs).

### Paths Outside /Users

The engine's VM sees only the folders it shares with your Mac. Docker
Desktop shares `/Users`, `/Volumes`, `/private`, `/tmp` and `/var/folders`
by default, and Colima shares your home folder. A repository anywhere else
fails with `mounts denied` or a missing path in
`.fc/runs/<run>/runner.log`. Move the repository under `/Users`, or add its
folder to the engine's file sharing settings.

`SSL_CERT_FILE` and `FC_REGISTRY_CA` are mounted read-only at their own
paths, so they must be in a shared folder too.

## Related

- [Install fcx](install-the-cli.md)
- [Check your setup with fcx doctor](check-your-setup-with-fcx-doctor.md)
- [Troubleshoot a run](troubleshoot-a-run.md)
- [Security model](../explanation/security-model.md)

See [Not Supported Yet](../explanation/what-it-works-with.md#not-supported-yet)
and [Out of Scope](../explanation/what-it-works-with.md#out-of-scope) for workarounds.

## Use a Remote Docker Engine

On Linux or macOS, you can run the release image on a trusted Linux host.
That host can read the code, evidence and model credentials. Only use a
machine you trust with all three. Keep [forge](../reference/glossary.md#forge) and [evidence store](../reference/glossary.md#evidence-store) credentials
on the machine running `fcx`.

1. Configure an SSH alias, such as `builder`, for non-interactive Docker
   access. Verify its host key. Use an alias without a user, port or path
   in the URL. Set those options in your SSH config.
2. Share the workspace at the same absolute path on both machines. Use
   matching user IDs and a writable filesystem that supports SQLite locking.
   Any separate mounts, including CA files, need matching paths too.
3. Set the group ID of the remote `/var/run/docker.sock`. Replace the
   example value with the actual non-root group ID.

    ```bash
    unset DOCKER_CONTEXT
    export DOCKER_HOST=ssh://builder
    export FC_REMOTE_DOCKER_GID=987
    export FC_RUNNER=remote
    fcx verify
    ```

Before it passes model credentials to the runner, `fcx` checks the
remote user can remove a fresh marker in the run folder. The check runs
without network access or the Docker socket.
It stops if the check fails. It does not copy your workspace.

If SSH drops, the runner may still need the shared files to stop the app.
Keep the whole run folder in place. Reconnect and use `docker ps` on the
remote host to check that the old runner has stopped. Then run `fcx verify`
again with the same settings. It reuses a finished result or resumes the
run. To go
back to local runs, unset `FC_RUNNER`, `DOCKER_HOST` and
`FC_REMOTE_DOCKER_GID`.

## Open the Sandbox Browser

To try a committed change by hand, run this command from the repository
on a desktop machine. Replace `member` with a role from the base manifest,
or omit the flag to start logged out.

```bash
fcx drive --role member
```

Use a single-user machine. The local VNC listener accepts the first
connection without a password. Do not forward its port. The first run
installs the VNC server in the browser image and needs package access
at build time.

Connect your VNC viewer to the printed loopback address within two
minutes. Close the viewer or press Ctrl+C to stop the app. The session
ends after one hour. Both limits are defaults to tune.

The browser runs inside the [sandbox](../reference/glossary.md#sandbox).
It keeps the same site restrictions as a verification run. No model runs
and the session produces no [verdict](../reference/glossary.md#verdict).
