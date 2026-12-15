---
description: Run fcx doctor to prove your manifest boots the app and logs in as every role, and fix each check that fails.
---

# Check Your Setup with fcx doctor

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This page is for anyone setting up feature-complete on a repo or a
machine. `fcx doctor` checks the repo's manifest and the tools a run needs,
then boots the app in the [sandbox](../reference/glossary.md#sandbox) and
logs in as each test user. It verifies nothing. At the end every check
passes, so a real run fails only because of the change under test, not the
setup. Nothing from the repo runs outside the sandbox.

## Before You Start

- `fcx` and `fc-runner` installed. See [Install the CLI](install-the-cli.md).
- A [manifest](../reference/glossary.md#manifest) in the repo. See
  [Write a manifest](write-a-manifest.md).
- Docker running.

## Steps

1. **Run it from the repo root.**

    ```bash
    fcx doctor
    ```

    It boots the repo as it is on disk, so uncommitted edits to the manifest
    or the compose file count. The output also goes to `doctor.log` in
    `.fc/doctor/`, or in the folder you pass with `--output`. The same
    folder holds `runner.log`, the full boot log, and the photos.

2. **Read the checks in order.** Each check prints `pass`, `fail` or
   `skip`. A failed check prints a fix under it. A passing run looks like
   this:

    ```text
    pass  manifest           .feature-complete.yml is valid
    pass  fc-runner          /usr/local/bin/fc-runner
    pass  container runtime  Docker 29.9.3
    pass  ffmpeg             /usr/bin/ffmpeg
    pass  browser image      mcr.microsoft.com/playwright:v1.64.1-noble@sha256:2f05...
    pass  build              docker compose -f compose.fc.yml build
    pass  start              docker compose -f compose.fc.yml up -d app
    pass  health             http://app:8080/health answered
    pass  setup[0]           docker compose -f compose.fc.yml exec -T app /invoices migrate
    pass  setup[1]           docker compose -f compose.fc.yml exec -T app /invoices seed
    pass  login              admin, member logged in
    pass  photo admin        http://app:8080/ answered 200, photos/admin.png
    pass  photo member       http://app:8080/ answered 200, photos/member.png
    fcx doctor: 13 passed, 0 failed, 0 skipped
    ```

    The checks are:

    - the [manifest](../reference/glossary.md#manifest) validates against
      the schema;
    - `fc-runner` is next to `fcx` or on `PATH`;
    - the container runtime answers;
    - ffmpeg is on `PATH`, to record videos;
    - the browser image fc-runner builds on is present;
    - the [evidence store](../reference/glossary.md#evidence-store), when
      one is configured. TODO(phase-2): check its lifecycle rule.

    Then the boot, in the sandbox, as a run boots:

    - `app.build`, `app.start`, `app.health` and each `setup` command pass,
      in that order;
    - each role in `auth.users` logs in;
    - one photo of `app.base_url` is taken per role, or one logged out when
      there are no test users.

    The boot waits for the manifest, `fc-runner`, the container runtime
    and the browser image. While one of them fails, it is skipped and says
    what it needs.

3. **Fix a container runtime failure.** If the Docker socket is unreachable,
   the check fails with the fix "start Docker" and the command exits 2:

    ```text
    fail  container runtime  Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
          fix: start Docker
    skip  browser image      needs the container runtime
    skip  boot and login     needs the container runtime, the browser image
    fcx doctor: 3 passed, 1 failed, 2 skipped
    ```

    Start Docker and run `fcx doctor` again. With no `docker` command at all
    the fix is "install Docker". A missing browser image gives the
    `docker pull` command to run. A missing manifest gives "run fcx init".

4. **Fix a boot failure.** The output names the failing step, such as
   `setup[1]`, with its exit code and the last line of its output. The
   steps before it passed and the steps after it are skipped.
   `runner.log` in the output folder holds the whole output. A build that
   tries to reach a host not in `egress.build` is refused, and the fix
   names the refused host. Here the test app's Dockerfile fetches
   `http://example.com/`:

    ```text
    fail  build              exit code 1: failed to solve: process "/bin/sh -c wget -T 5 -O /dev/null http://example.com/" did not complete successfully: exit code: 1
          fix: the build reached example.com, which egress.build does not allow: add it there, or stub the call inside the sandbox
    skip  start              not reached
    skip  health             not reached
    skip  login              not reached
    ```

    Add the host to `egress.build`, or stub the call inside the sandbox.

5. **Fix a login failure.** The output names the role that could not log in.
   It never prints the password. Check that `password_env` names a variable
   set inside the app container, and that `setup` seeds that user.

6. **Look at the photos.** Open the photo for each role in `photos/` in the
   output folder, such as `photos/admin.png`. Each should show the app's
   start page as that user sees it.

7. **Run it again after setup changes.** Run it whenever you change the
   manifest, the compose file or the seed scripts. You do not need it in
   CI. A run there that cannot boot ends `not_runnable` and names the
   failing step, which tells you the same thing.

8. **Check only the tools with `--no-boot`.** Where the app cannot boot,
   `fcx doctor --no-boot` runs the manifest, `fc-runner`, runtime, ffmpeg
   and browser image checks and skips the rest. It does not start
   `fc-runner` and does not need a git repo. It exits 0 when every check
   it ran passed:

    ```text
    pass  browser image      mcr.microsoft.com/playwright:v1.64.1-noble@sha256:2f05...
    skip  boot and login     --no-boot
    fcx doctor: 5 passed, 0 failed, 1 skipped
    ```

    The release image is one such place. Its `fc-runner` would have to join
    the sandbox's run network to reach the app, and that is not built yet
    ([open question 10](../decisions/open-questions.md)). Run the full
    `fcx doctor` on the host to prove the boot.

## Check It Worked

- No check prints `fail`, and `fcx doctor` exits 0. The last line reads
  `0 failed`.
- The output folder's `photos/` holds one photo per role.

## Related

- [Write a manifest](write-a-manifest.md)
- [Manifest reference](../reference/manifest.md)
- [Exit codes](../reference/exit-codes.md)
- [Security model](../explanation/security-model.md)
