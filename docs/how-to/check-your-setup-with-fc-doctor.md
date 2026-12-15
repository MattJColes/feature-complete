---
description: Run fc doctor to prove your manifest boots the app and logs in as every role, and fix each check that fails.
---

# Check Your Setup with fc doctor

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This page is for anyone setting up feature-complete on a repo or a
machine. `fc doctor` checks the repo's manifest and the tools a run needs,
but verifies nothing. At the end every check passes, so a real run fails
only because of the change under test, not the setup. It runs nothing from
the repo. TODO(task-20): it also boots the app in the
[sandbox](../reference/glossary.md#sandbox) and logs in as each test user.

## Before You Start

- `fc` and `fc-runner` installed. See [Install the CLI](install-the-cli.md).
- A [manifest](../reference/glossary.md#manifest) in the repo. See
  [Write a manifest](write-a-manifest.md).
- Docker running.

## Steps

1. **Run it from the repo root.**

    ```bash
    fc doctor
    ```

    The output also goes to `doctor.log` in `.fc/doctor/`, or in the folder
    you pass with `--output`.

2. **Read the checks in order.** Each check prints `pass`, `fail` or
   `skip`. A failed check prints a fix under it. A passing run looks like
   this:

    ```text
    pass  manifest           .feature-complete.yml is valid
    pass  fc-runner          /usr/local/bin/fc-runner
    pass  container runtime  Docker 27.3.1
    pass  ffmpeg             /usr/bin/ffmpeg
    pass  browser image      mcr.microsoft.com/playwright:v1.64.1-noble@sha256:2f05...
    skip  boot and login     not checked yet: fc doctor does not boot the app or log in. Run fc verify to see the boot.
    fc doctor: 5 passed, 0 failed, 1 skipped
    ```

    The checks are:

    - the [manifest](../reference/glossary.md#manifest) validates against
      the schema;
    - `fc-runner` is next to `fc` or on `PATH`;
    - the container runtime answers;
    - ffmpeg is on `PATH`, to record videos;
    - the browser image fc-runner builds on is present;
    - the [evidence store](../reference/glossary.md#evidence-store), when
      one is configured. TODO(phase-2): check its lifecycle rule.

    TODO(task-20): `app.build`, `app.start`, `app.health` and each `setup`
    command pass, in that order. Then each role in `auth.users` logs in, and
    one photo of `app.base_url` is taken per role.

3. **Fix a container runtime failure.** If the Docker socket is unreachable,
   the check fails with the fix "start Docker" and the command exits 2:

    ```text
    fail  container runtime  Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
          fix: start Docker
    skip  browser image      needs the container runtime
    fc doctor: 3 passed, 1 failed, 2 skipped
    ```

    Start Docker and run `fc doctor` again. With no `docker` command at all
    the fix is "install Docker". A missing browser image gives the
    `docker pull` command to run. A missing manifest gives "run fc init".

4. **Fix a boot failure.** The output names the failing step, such as
   `setup[1]`, its exit code and the last 200 lines of its output. A build
   that tries to reach a host not in `egress.build` is refused, and the
   refused host is named. Add the host, or stub the call inside the sandbox.
   TODO(task-20): a worked example of a refused host.

5. **Fix a login failure.** The output names the role that could not log in.
   It never prints the password. Check that `password_env` names a variable
   set inside the app container, and that `setup` seeds that user.

6. **Look at the photos.** Open the photo for each role in the output folder.
   Each should show the app's start page as that user sees it.

7. **Run it again after setup changes.** Run it whenever you change the
   manifest, the compose file or the seed scripts. You do not need it in
   CI. A run there that cannot boot ends `not_runnable` and names the
   failing step, which tells you the same thing.

## Check It Worked

- No check prints `fail`, and `fc doctor` exits 0. The last line reads
  `fc doctor: 5 passed, 0 failed, 1 skipped`.
- TODO(task-20): the output folder holds one photo per role.

## Related

- [Write a manifest](write-a-manifest.md)
- [Manifest reference](../reference/manifest.md)
- [Exit codes](../reference/exit-codes.md)
- [Security model](../explanation/security-model.md)
