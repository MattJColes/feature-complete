---
description: Run fcx verify on a small sample app, from install to report, and learn to read the verdict and the evidence behind it.
---

# Verify Your First Change

**Goal.** This tutorial is for an engineer who has never used
feature-complete. You run `fcx verify` on a small invoices app. Its branch
adds a CSV export, but the export ignores the date filter. At the end you
have a report with a [verdict](../reference/glossary.md#verdict) of
`failed`, one failed [criterion](../reference/glossary.md#criterion), and
the recorded HTTP exchange and check that show why. You then fix the bug
and run it again.

## Before You Start

- A Linux or macOS machine with Docker running. The app always runs in
  containers, never on your machine. On macOS, `fcx` runs `fc-runner` inside
  the release image ([open question 10](../decisions/open-questions.md)).
- `fcx` and `fc-runner` installed. See [Install the CLI](../how-to/install-the-cli.md).
- git, and a clone you can switch branches in.
- A model API key. This tutorial uses Anthropic. Other models are in
  [Choose a model](../how-to/choose-a-model.md).

## Steps

1. **Get the sample app.** The sample is the invoices app the MVP tests
   use: a small web app with a form, a JSON API, seeded users and a
   compose file. It lives in the feature-complete repo. Copy it into a
   folder of its own and make that a git repo:

    ```bash
    git clone https://github.com/MattJColes/feature-complete.git
    cp -R feature-complete/testdata/apps/invoices invoices
    cd invoices
    git init -b main
    ```

2. **Look at the manifest.** The
   [manifest](../reference/glossary.md#manifest), `.feature-complete.yml`,
   tells feature-complete how to build, start, health-check and log in to
   the app. Open it. These are its main parts:

    ```yaml
    version: 1
    app:
      build: docker compose -f compose.fc.yml build
      start: docker compose -f compose.fc.yml up -d app
      health: http://app:8080/health
      base_url: http://app:8080
    setup:
      - docker compose -f compose.fc.yml exec -T app /invoices migrate
      - docker compose -f compose.fc.yml exec -T app /invoices seed
    auth:
      login: ui
      login_path: /login
      users:
        - role: member
          email: member@fc.test
          password_env: FC_MEMBER_PW
    tests:
      command: docker compose -f compose.fc.yml run --rm --no-deps tests go test -json ./...
    ```

    Note two things. The password is not in the file: `password_env` names
    a variable that exists only inside the app container. And the manifest
    is read from the base branch, so the branch under test cannot change it.

3. **Name a model and commit the base.** The sample's manifest names no
   model. Add one, then commit everything as the `main` branch:

    ```bash
    cat >> .feature-complete.yml <<'EOF'
    model:
      provider: anthropic
      model: claude-sonnet-5-5
      triage_model: claude-haiku-5-5
    EOF
    git add -A
    git commit -m "The invoices app"
    ```

4. **Set your model key.** Export it in the shell you will run `fcx` from.
   `fcx` passes model credentials to `fc-runner` and nothing else. The app's
   containers get no credentials at all.

    ```bash
    export ANTHROPIC_API_KEY=...
    ```

5. **Check the setup.** If your `fcx` has `fcx doctor`, run it on `main`.
   It boots the app, logs in as each test user and takes one photo per
   role, without verifying anything. Every check prints pass or fail with a
   fix. See
   [Check your setup with fcx doctor](../how-to/check-your-setup-with-fcx-doctor.md).
   You can skip this step.

6. **Make the change.** Create the branch and apply the change that adds
   the CSV export. The commit message is the change's description, which
   feature-complete reads for its intent:

    ```bash
    git switch -c export-csv
    git apply ../feature-complete/testdata/apps/invoices-changes/export/change.diff
    git add -A
    git commit -m "Export invoices as CSV" -m "Members can export their invoices as CSV from GET /api/invoices/export. Pass from and to, as YYYY-MM-DD, to export only the invoices dated in that range."
    ```

7. **Run the verification.** Compare the branch with `main`:

    ```bash
    fcx verify --base main
    ```

    Progress goes to stderr. `fcx` first prints what it compares and the
    [run key](../reference/glossary.md#run-key). Then each stage prints a
    line as it starts and ends. The intent stage lists the criteria the
    model wrote, so your wording will differ:

    ```text
    fcx: base main at 0745ce28e620
    fcx: head export-csv at 2e5a5b61d236, 2 files changed
    fcx: run key fc/1/local/e52c1011d531bec5/2e5a5b61d236f988f019c056ff8a63f5118c8b46/e3b0c44298fc1c14
    fcx: fc-runner 0.1.0, model claude-sonnet-5-5
    fcx: intent...
    fcx: 2 criteria
    fcx:   1. the reply is CSV with a row for the invoice
    fcx:   2. the CSV lists only the March invoice
    fcx: intent ok
    fcx: boot...
    fcx: boot ok
    fcx: sweep...
    fcx: sweep ok
    fcx: exercise...
    fcx: criterion ac-1, attempt 1
    fcx: criterion ac-1: the model proposed verified
    fcx: criterion ac-2, attempt 1
    fcx: criterion ac-2: the model proposed failed
    fcx: exercise ok
    fcx: test_audit...
    fcx: test_audit ok
    fcx: verdict...
    fcx: verdict ok
    fcx: failed
    ```

    The first run also builds the app's images, so it is the slowest.

8. **Read the terminal summary.** The summary on stdout lists the numbered
   criteria and the result of each, with the rule that decided it:

    ```text
    feature-complete: failed (1 of 2 criteria verified)
      1. verified   the reply is CSV with a row for the invoice [C7 ok]
      2. failed     the CSV lists only the March invoice [C2 check_failed]
    Findings: none
    Model: claude-sonnet-5-5. Rules v2, rule V4.
    Report: .fc/runs/2e5a5b61d236-e3b0c44298fc1c14/report.html
    ```

    Check the exit code:

    ```bash
    echo $?
    ```

    It prints `1`. Exit code 1 means the change failed, 2 means it could not
    run, and 3 means the tool itself broke. See
    [Exit codes](../reference/exit-codes.md).

9. **Open the report.** `fcx verify` writes `run-result.json`, `report.md`,
   `report.html` and `evidence/` under `.fc/runs/<run id>/`. The `.fc`
   folder ignores itself, so git does not see it. Open `report.html` in a
   browser. It is one offline file and loads nothing from the network.

10. **Find out why criterion 2 failed.** Criterion 2 says the CSV holds
    only the invoices in the date range. Its result is `failed`, decided by
    rule C2: a tool check failed, so no model claim could pass it. It is an
    `api` criterion, so its evidence is HTTP exchanges, not a video. Open
    the last exchange: the March export still holds the January row. Open
    the check below it: it asserted the January date was absent, and it was
    not. See [Read a report](../how-to/read-a-report.md).

11. **Look past the criteria.** Below the criteria the report has three
    lines. **Tests** is the test audit. It ran the suite on your change and
    it passed. Its [revert check](../reference/glossary.md#revert-check) ran
    the new test without the change, where it cannot compile, so the check
    could not judge it. **Security** says
    `not probed`, because the security probe is not built yet. **Runtime**
    is the sweep: the pages it visited and any console errors, failed
    requests or server errors it saw. This run found none.

12. **Fix the bug and run again.** In `exportCSV` in `export.go`, skip the
    invoices outside the range. Add these lines as the first thing in the
    `for` loop:

    ```go
    if (from != "" && inv.Date < from) || (to != "" && inv.Date > to) {
        continue
    }
    ```

    Then commit and verify again:

    ```bash
    git commit -am "Apply the export's date filter"
    fcx verify --base main
    ```

    The new commit gives a new run key, so this is a fresh run. Running
    again without a new commit returns the finished run instead.

## Check It Worked

- The first run exits 1 with the verdict `failed`.
- `report.html` opens from disk and its evidence links open with no
  network.
- Criterion 2 shows `failed`, reason `check_failed`, rule C2.
- The report names the model and shows no cost.
- The second run, after the fix, should end `verified` and exit 0. The
  criteria come from a model, so check what each one says if it does not.

## Related

- [How a run works](../explanation/how-a-run-works.md)
- [Evidence and verdicts](../explanation/evidence-and-verdicts.md)
- [Verdict rules](../reference/verdict-rules.md)
- [Write a manifest](../how-to/write-a-manifest.md)
- [Verify before you push](../how-to/verify-before-you-push.md)
