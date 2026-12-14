---
description: Run fc verify on a small sample app, from install to report, and learn to read the verdict and the evidence behind it.
---

# Verify Your First Change

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This tutorial is for an engineer who has never used
feature-complete. You run `fc verify` on a small invoices app. Its branch
adds a CSV export, but the export ignores the date filter. At the end you
have a report with a [verdict](../reference/glossary.md#verdict) of
`failed`, one failed [criterion](../reference/glossary.md#criterion), and
the video, photo and trace that show why. You then fix the bug and run it
again.

## Before You Start

- A Linux or macOS machine with Docker running. The app always runs in
  containers, never on your machine. On macOS, `fc` runs `fc-runner` inside
  the release image ([open question 10](../decisions/open-questions.md)).
- `fc` and `fc-runner` installed. See [Install the CLI](../how-to/install-the-cli.md).
- git, and a clone you can switch branches in.
- A model API key. This tutorial uses Anthropic. Other models are in
  [Choose a model](../how-to/choose-a-model.md).

## Steps

1. **Get the sample app.** The sample is the invoices app the MVP tests
   use: a small web app with a form, a JSON API, seeded users and a
   compose file. TODO(task-20): say where the sample app is published and
   give the clone command.

2. **Look at the manifest.** The
   [manifest](../reference/glossary.md#manifest), `.feature-complete.yml`,
   sits on the app's `main` branch. It tells feature-complete how to build,
   start, health-check and log in to the app. This sketch is trimmed from
   the
   [Next.js example](https://github.com/MattJColes/feature-complete/blob/main/examples/manifests/nextjs-postgres.feature-complete.yml),
   so the sample app's own values will differ:

    ```yaml
    version: 1
    app:
      build: docker compose -f compose.fc.yml build
      start: docker compose -f compose.fc.yml up -d
      health: http://app:3000/api/healthz
      base_url: http://app:3000
    setup:
      - docker compose -f compose.fc.yml exec -T app npm run db:seed:fc
    auth:
      login: ui
      login_path: /login
      users:
        - role: member
          email: member@fc.test
          password_env: FC_MEMBER_PW
    model:
      provider: anthropic
      model: claude-sonnet-5-5
    ```

    TODO(task-20): replace this sketch with the sample app's real manifest.
    Note two things. The password is not in the file: `password_env` names
    a variable that exists only inside the app container. And the manifest
    is read from the base branch, so the branch under test cannot change it.

3. **Set your model key.** Export it in the shell you will run `fc` from.
   `fc` passes model credentials to `fc-runner` and nothing else. The app's
   containers get no credentials at all.

    ```bash
    export ANTHROPIC_API_KEY=...
    ```

4. **Check the setup.** Run `fc doctor` on `main`. It boots the app, logs
   in as each test user and takes one photo per role, without verifying
   anything. Every check prints pass or fail with a fix. See
   [Check your setup with fc doctor](../how-to/check-your-setup-with-fc-doctor.md).

5. **Switch to the change.** Check out the branch that adds the CSV export.
   TODO(task-20): name the branch.

6. **Run the verification.** Compare the branch with `main`:

    ```bash
    fc verify --base main
    ```

    Progress goes to stderr. You see each stage in turn: intent, boot,
    exercise, test audit, security probe and verdict. TODO(task-20): paste
    the real progress output and say roughly what each stage prints.

7. **Read the terminal summary.** The summary lists the numbered criteria
   and the result of each. The run should end `failed`. Check the exit code:

    ```bash
    echo $?
    ```

    It prints `1`. Exit code 1 means the change failed, 2 means it could not
    run, and 3 means the tool itself broke. See
    [Exit codes](../reference/exit-codes.md).

8. **Open the report.** `fc verify` writes `run-result.json`, `report.md`,
   `report.html` and `evidence/` under `.fc/runs/<run id>/`. Open
   `report.html` in a browser. It is one offline file and loads nothing from
   the network. TODO(task-20): add a screenshot of the sample report.

9. **Find out why criterion 2 failed.** Criterion 2 says the CSV holds only
   the filtered invoices. Its result is `failed`, decided by rule C2: a tool
   check failed, so no model claim could pass it. Open its video to watch
   the attempt. Open its trace to step through each action. See
   [Read a report](../how-to/read-a-report.md) and
   [Open a trace](../how-to/open-a-trace.md).

10. **Look past the criteria.** The report also has a test audit line, a
    security line and a runtime line, with findings below them.
    TODO(task-20): list the findings the sample run produces and what each
    one means.

11. **Fix the bug and run again.** Make the export button pass the date
    range, commit, and run `fc verify --base main` again. The new commit
    gives a new [run key](../reference/glossary.md#run-key), so this is a
    fresh run. TODO(task-20): give the one-line fix and the expected
    verdict and exit code after it.

## Check It Worked

- The first run exits 1 with the verdict `failed`.
- `report.html` opens from disk and its videos and photos play with no
  network.
- Criterion 2 shows `failed`, reason `check_failed`, rule C2.
- The report names the model and shows no cost.
- TODO(task-20): the result of the second run, after the fix.

## Related

- [How a run works](../explanation/how-a-run-works.md)
- [Evidence and verdicts](../explanation/evidence-and-verdicts.md)
- [Verdict rules](../reference/verdict-rules.md)
- [Write a manifest](../how-to/write-a-manifest.md)
- [Verify before you push](../how-to/verify-before-you-push.md)
