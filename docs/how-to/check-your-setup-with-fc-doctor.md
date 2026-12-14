---
description: Run fc doctor to prove your manifest boots the app and logs in as every role, and fix each check that fails.
---

# Check Your Setup with fc doctor

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This page is for anyone setting up feature-complete on a repo or a
machine. `fc doctor` boots the app in the
[sandbox](../reference/glossary.md#sandbox) and logs in as each test user,
but verifies nothing. At the end every check passes, so a real run fails
only because of the change under test, not the setup.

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

    Logs and photos go to `.fc/doctor/`, or to the folder you pass with
    `--output`.

2. **Read the checks in order.** Each check prints pass or fail, with a fix
   when it fails. TODO(task-21): sample output for a passing run and for a
   failing one. The checks are:

    - the manifest validates against the schema;
    - the container runtime answers;
    - ffmpeg and the browser image are present;
    - `app.build`, `app.start`, `app.health` and each `setup` command pass,
      in that order;
    - each role in `auth.users` logs in, and one photo of `app.base_url` is
      taken per role;
    - the [evidence store](../reference/glossary.md#evidence-store)'s
      lifecycle rule exists, when one is configured.

3. **Fix a container runtime failure.** If the Docker socket is unreachable,
   the check fails with the fix "start Docker" and the command exits 2.

4. **Fix a boot failure.** The output names the failing step, such as
   `setup[1]`, its exit code and the last 200 lines of its output. A build
   that tries to reach a host not in `egress.build` is refused, and the
   refused host is named. Add the host, or stub the call inside the sandbox.
   TODO(task-21): a worked example of a refused host.

5. **Fix a login failure.** The output names the role that could not log in.
   It never prints the password. Check that `password_env` names a variable
   set inside the app container, and that `setup` seeds that user.

6. **Look at the photos.** Open the photo for each role in the output folder.
   Each should show the app's start page as that user sees it.

7. **Run it again after setup changes.** Run it whenever you change the
   manifest, the compose file or the seed scripts. TODO(task-21): say
   whether to run `fc doctor` in CI, with a job snippet if so.

## Check It Worked

- Every check prints pass.
- The output folder holds one photo per role.
- TODO(task-21): the exit code and summary line of a clean run.

## Related

- [Write a manifest](write-a-manifest.md)
- [Manifest reference](../reference/manifest.md)
- [Exit codes](../reference/exit-codes.md)
- [Security model](../explanation/security-model.md)
