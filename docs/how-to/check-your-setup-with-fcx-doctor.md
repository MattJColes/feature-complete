---
description: Run fcx doctor to check your tools, boot your app in the sandbox and log in as each test user, and fix each check that fails.
---

# Check Your Setup with fcx doctor

**Goal.** `fcx doctor` checks your machine and your
[manifest](../reference/glossary.md#manifest), then boots your app in the
[sandbox](../reference/glossary.md#sandbox) and logs in as each test user.
It verifies nothing and needs no model. When every check passes, a later
`fcx verify` fails only because of the change under test, not your setup.

Run it after you write or change the manifest, the compose file or your seed
scripts.

## Before You Start

- `fcx` and `fc-runner` installed. See [Install the CLI](install-the-cli.md).
- Docker running.
- A git repository with at least one commit and a `.feature-complete.yml`
  at its root. See [Write a manifest](write-a-manifest.md).

## Steps

1. **Run it from the repository root.**

    ```bash
    fcx doctor
    ```

    It boots the repository as it is on disk, so uncommitted edits to the
    manifest or the compose file count. Your app runs only inside the
    sandbox, never on your machine.

2. **Read the result.** Each check prints `pass`, `fail` or `skip`. A
   failed check prints a `fix:` line under it. This is the sample invoices
   app passing:

    ```text
    pass  manifest           .feature-complete.yml is valid
    pass  fc-runner          host mode: /home/you/.local/bin/fc-runner
    pass  container runtime  Docker 29.9.3
    pass  ffmpeg             /usr/bin/ffmpeg
    pass  browser image      mcr.microsoft.com/playwright:v1.64.1-noble@sha256:2f05f8a734509a7b3f26a912639488ee08f58a7b292d14d62271bcff9038768f
    pass  build              docker compose -f compose.fc.yml build
    pass  start              docker compose -f compose.fc.yml up -d app
    pass  health             http://app:8080/health answered
    pass  setup[0]           docker compose -f compose.fc.yml exec -T app /invoices migrate
    pass  setup[1]           docker compose -f compose.fc.yml exec -T app /invoices seed
    pass  login              admin, member logged in
    pass  outside calls      no outside calls during boot
    pass  photo admin        http://app:8080/ answered 200, photos/admin.png
    pass  photo member       http://app:8080/ answered 200, photos/member.png
    fcx doctor: 14 passed, 0 failed, 0 skipped
    ```

    It exits 0 when nothing failed and 2 when any check failed.

    On a Mac, `fc-runner` runs in the release image, so two lines differ:

    ```text
    pass  fc-runner          container mode: ghcr.io/mattjcoles/feature-complete:0.3.0
    pass  ffmpeg             container mode: in fc-runner's image
    ```

    See [Run on a Mac](run-on-a-mac.md).

3. **Look at the photos.** `fcx doctor` writes its output to `.fc/doctor/`,
   or to the folder you pass with `--output`. The `.fc` folder has its own
   `.gitignore`, so git ignores it. The folder holds:

    - `doctor.log`: the same lines it printed.
    - `runner.log`: the full output of every boot step.
    - `photos/`: one photo of `app.base_url` per role, such as
      `photos/admin.png`. With no test users it takes one logged-out photo,
      `photos/logged-out.png`.

    Open each photo. It should show your app's start page as that user sees
    it.

4. **Fix anything that failed.** Work from the top. A later check waits for
   the ones it needs, and is skipped while they fail. The next section
   lists each check and its fix.

5. **Run it again** until the last line reads `0 failed`.

## What Each Check Means

The first five checks look at your machine and the manifest. They run
nothing from your repository.

| Check | Passes when | When it fails |
|---|---|---|
| `manifest` | `.feature-complete.yml` exists and matches the schema | With no file, run `fcx init`. Otherwise the detail lists each problem with its place in the file, such as `at /app: missing property 'health'`. Fix those fields. |
| `fc-runner` | In host mode, `fc-runner` is next to `fcx` or on `PATH`. With `--no-boot`, the default is host mode. In container mode, the default for a full boot on a Mac, its image is in Docker's image list. | Install `fc-runner` beside `fcx`. In container mode it warns `not pulled yet`, and the boot pulls the image. A bad `FC_RUNNER` fails, naming the value. |
| `container runtime` | `docker version` answers | `install Docker` when there is no `docker` command. `start Docker` when the daemon does not answer. |
| `ffmpeg` | `ffmpeg` is on `PATH`, or in container mode always | Install ffmpeg. Without it, a run still goes on, but browser recordings do not become videos. |
| `browser image` | The Playwright server image is in Docker's image list or its build cache | It never fails. It warns `not pulled yet` when the image is in neither. The first run pulls it, which needs network access to `mcr.microsoft.com`. To pull it now, run the `docker pull` command the fix line gives. |

A `warn` line does not fail `fcx doctor`. The last line counts warnings
only when there are some, such as `1 warned`.

Then come the boot checks. They run in the sandbox, in the same order as a
real run. They wait until the `manifest`, `fc-runner` and
`container runtime` checks pass. They do not wait for the browser image,
since the boot pulls it if it is missing.

| Check | What it runs | When it fails |
|---|---|---|
| `sandbox` | Only shown when the sandbox could not start | See [The sandbox did not start](#the-sandbox-did-not-start). |
| `build` | `app.build` | See [A build reached a host it may not](#a-build-reached-a-host-it-may-not). Otherwise fix `app.build` or the Dockerfile. |
| `start` | `app.start` | Fix `app.start` or the compose file. |
| `health` | Polls `app.health` | Check `app.health` answers 2xx once the app is up, and that `app.boot_timeout` is long enough. |
| `setup[0]`, `setup[1]`, ... | Each `setup` command, numbered from 0 | Fix that command, or the script it runs. |
| `login` | Logs in as each role in `auth.users` | Check `password_env` names a variable set inside the app container, and that `setup` seeds that user. |
| `photo <role>` | Opens `app.base_url` as that role | Check `app.base_url` opens in a browser for that role. |

When a boot step fails, the steps before it show `pass`, the failed one
shows its exit code and the last line of its output, and the steps after it
show `skip` with `not reached`. `runner.log` holds the full output.

## Common Failures

### Docker Is Not Running

```text
fail  container runtime  Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
      fix: start Docker
pass  ffmpeg             /usr/bin/ffmpeg
skip  browser image      needs the container runtime
skip  boot and login     needs the container runtime
```

Start Docker and run `fcx doctor` again.

### The Sandbox Did Not Start

```text
fail  sandbox            sandbox unavailable: the helper binary is dynamically linked; build fc-runner with CGO_ENABLED=0
      fix: check Docker is running and that fc-runner can reach it; the full log is in runner.log
skip  build              the sandbox did not start
```

This one means `fc-runner` was built without `CGO_ENABLED=0`. Rebuild it as
[Install the CLI](install-the-cli.md) shows. For any other detail, read
`runner.log`.

### A Build Reached a Host It May Not

The build can reach only the hosts listed under `egress.build` in the
manifest. Here the Dockerfile fetches `http://example.com/`:

```text
fail  build              exit code 1: failed to solve: process "/bin/sh -c wget -T 5 -O /dev/null http://example.com/" did not complete successfully: exit code: 1
      fix: the build reached example.com, which egress.build does not allow: add it there, or stub the call inside the sandbox
skip  start              not reached
```

Add the host to `egress.build`, or change the build so it does not need it.

### A TLS Error While Pulling Base Images

Behind a network proxy that re-signs TLS, the build fails with
`tls: failed to verify certificate: x509: certificate signed by unknown
authority` while it pulls an image. Point `FC_REGISTRY_CA` at your proxy's
CA bundle, a PEM file, and run again:

```bash
FC_REGISTRY_CA=/etc/ssl/certs/corporate-ca.pem fcx doctor
```

The build trusts that bundle for Docker Hub and any registry mirror. To
try mirrors before Docker Hub, set `FC_REGISTRY_MIRRORS` to a
comma-separated list of mirror hosts. The build may always reach them.

### Not a Git Repository

The boot copies your repository, so `fcx doctor` must run inside a git
repository that has at least one commit. Otherwise `boot and login` fails
with `not a git repository (run fcx from inside one)`. Run `git init` and
make a first commit, or move to the repository root.

## Check Only the Tools

`--no-boot` runs the first five checks and skips the boot. It needs no git
repository, so it suits a fresh install:

```bash
fcx doctor --no-boot
```

```text
skip  boot and login     --no-boot
fcx doctor: 5 passed, 0 failed, 1 skipped
```

## Check It Worked

- The last line reads `0 failed`, and `fcx doctor` exits 0.
- `.fc/doctor/photos/` holds one photo per role, each showing your app.

## Outside Calls

Check the outside hosts the app contacted during boot. For a refused host,
[add a fake file](fake-outside-calls.md) and repeat the check.

## Related

- [Write a manifest](write-a-manifest.md)
- [Verify your first change](../tutorial/verify-your-first-change.md)
- [Troubleshoot a run](troubleshoot-a-run.md)
- [Manifest reference](../reference/manifest.md)

See [Not Supported Yet](../explanation/what-it-works-with.md#not-supported-yet)
and [Out of Scope](../explanation/what-it-works-with.md#out-of-scope) for workarounds.

## Check Bucket Expiry

Run `fcx doctor --no-boot` with permission to read the bucket lifecycle
rules. For S3, R2, Google Cloud Storage and Azure Blob, an enabled rule must cover every object under
the configured prefix and expire it after `ttl_days` (default 30).
A rule that covers only some tags or sizes fails the check.

If a rule is missing, merge the new rule into the existing configuration
before applying it. The S3 command replaces the whole rule set.
See [where to keep evidence](choose-an-evidence-store.md).
