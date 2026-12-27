---
description: Verify a change to a small sample app from start to finish, read the failed verdict and its evidence, then fix the bug and verify again.
---

# Verify Your First Change

**Goal.** In this tutorial you run feature-complete on a small invoices app.
A branch adds a CSV export, and its commit message promises a date filter
that the code ignores. You run `fcx verify` and get a
[verdict](../reference/glossary.md#verdict) of `failed`, with the HTTP
exchange and the check that prove why. Then you fix the bug and verify
again.

You use three commands: `fcx doctor`, `fcx verify` and `fcx report`.

## Before You Start

- A Linux machine with Docker running.
- `fcx` and `fc-runner` installed, and the browser image pulled. Follow
  [Install the CLI](../how-to/install-the-cli.md).
- git.
- An Anthropic API key. feature-complete sends the change and what it sees
  in the app to a model, which writes the checks and drives the app. This
  tutorial uses Anthropic. For OpenAI, Bedrock, Vertex, Azure, ollama and
  others, see [Connect a model](../how-to/connect-a-model.md).

## Steps

### 1. Set Up the Sample App

The invoices app is a small Go web app with a login form, a JSON API and
seeded test users. In an empty folder, get the sample and its matching
change. Ignore local reports before you commit anything.

```bash
git clone --depth 1 --branch v0.25.0 https://github.com/MattJColes/feature-complete.git
cp -R feature-complete/testdata/apps/invoices invoices
cd invoices
git init -b main
echo '.fc/' >> .gitignore
```

### 2. Read the Manifest

Open `.feature-complete.yml`. It is the app's
[manifest](../reference/glossary.md#manifest): it tells feature-complete how
to build, start, seed and log in to the app. These are its main parts:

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
    - role: admin
      email: admin@fc.test
      password_env: FC_ADMIN_PW
    - role: member
      email: member@fc.test
      password_env: FC_MEMBER_PW
tests:
  command: docker compose -f compose.fc.yml run --rm --no-deps tests go test -json ./...
```

Every command is a `docker compose` call. The app runs only in the
[sandbox](../reference/glossary.md#sandbox): containers with no secrets and,
once built, no route to the internet. The passwords are not in the file.
`password_env` names a variable that `compose.fc.yml` sets inside the app's
container.

### 3. Name a Model and Commit

The manifest names no model yet. Add one, then commit everything as the
`main` branch:

```bash
cat >> .feature-complete.yml <<'EOF'
model:
  provider: anthropic
  model: claude-sonnet-5-5
EOF
git add -A
git commit -m "The invoices app"
```

Commit the model before you branch. `fcx verify` reads the manifest from the
base branch, not from the change, so a change cannot alter how it is
checked.

### 4. Set Your Model Key

Verification makes billable calls. [Set a budget](../how-to/set-a-budget.md)
and [check what leaves your machine](../explanation/data-and-privacy.md).
In Bash, read the key without saving it in shell history:

```bash
read -rs -p 'Anthropic API key: ' ANTHROPIC_API_KEY
echo
export ANTHROPIC_API_KEY
```

`fcx` hands model credentials to `fc-runner` and nothing else. The app's
containers get no credentials at all.

### 5. Check the Setup

Run `fcx doctor` on `main`. It builds and boots the app in the sandbox,
logs in as each test user and takes a photo for each. It verifies nothing
and needs no model.

```bash
fcx doctor
```

The first run downloads the base images, so it is the slowest. It ends:

```text
pass  login              admin, member logged in
pass  outside calls      no outside calls during boot
pass  photo admin        http://app:8080/ answered 200, photos/admin.png
pass  photo member       http://app:8080/ answered 200, photos/member.png
fcx doctor: 14 passed, 0 failed, 0 skipped
```

Open `.fc/doctor/photos/member.png` to see the app as the member sees it.
If a check fails, its `fix:` line says what to do. See
[Check your setup with fcx doctor](../how-to/check-your-setup-with-fcx-doctor.md).

### 6. Make the Change

Create a branch, apply the change that adds the export, and commit it. The
commit message is the change's description. feature-complete reads it to
learn what the change claims to do:

```bash
git switch -c export-csv
git apply ../feature-complete/testdata/apps/invoices-changes/export/change.diff
git add -A
git commit -m "Export invoices as CSV" -m "Members can export their invoices as CSV from GET /api/invoices/export. Pass from and to, as YYYY-MM-DD, to export only the invoices dated in that range."
```

The change adds `GET /api/invoices/export` and one test. Look at
`exportCSV` in `export.go`: it takes `from` and `to`, but never uses them.

### 7. Verify the Change

```bash
fcx verify --base main
```

`fcx` prints its progress on stderr. Your commit hashes and run key will
differ, and so will the criteria's wording, because a model writes them:

```text
fcx: base main at eb7087794bff
fcx: head export-csv at 338884913aa9, 4 files changed
fcx: run key fc/1/local/7e5e275c0e65a03e/338884913aa98e49c08a07cccc411d6dd754713b/e3b0c44298fc1c14
fcx: fc-runner 0.0.0-20261216002301-59283d7896e4, model claude-sonnet-5-5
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

Each line is a stage of the run:

- **intent** reads the commit message and the diff, and writes numbered
  Given/When/Then [criteria](../reference/glossary.md#criterion). Each one
  is a claim the change makes.
- **boot** builds and starts the app in the sandbox, as `fcx doctor` did.
- **sweep** visits the pages the change touches and records console
  errors, failed requests, server errors and accessibility problems.
- **exercise** gives each criterion to an agent, which drives the app
  through a browser or HTTP and records evidence.
- **test_audit** runs the app's tests on the change.
- **verdict** applies fixed rules to the evidence. The model proposes a
  result for each criterion, and the rules decide.

### 8. Read the Summary

The summary on stdout gives the verdict, each criterion's result and the
report's path:

```text
feature-complete: failed (1 of 2 criteria verified)

Criteria
  1  verified    The reply is CSV with a row for the invoice
  2  failed      The CSV lists only the March invoice - check failed

Tests     docker compose -f compose.fc.yml run --rm --no-deps tests go test -json ./... passed: 2 passed, 0 failed, 0 skipped. The revert check did not run: the tree without the change does not build: invoices.
Runtime   1 page, 0 console errors, 0 failed requests, 0 server log errors, 0 axe violations.

Model claude-sonnet-5-5. Rules v2, rule V4. Exit 1.
Report: .fc/runs/338884913aa9-e3b0c44298fc1c14/report.html
```

Check the exit code:

```bash
echo $?
```

This example exits 1. A partial result also exits 1 by default.
Read the verdict before deciding whether the change failed. See
[Exit codes](../reference/exit-codes.md).

The sample app comes with a
[Feature Map](../reference/glossary.md#feature-map) at
`.feature-complete/feature-map.md`. It is an optional guide to your app for
the agent: its routes, test users and traps. Without one, the summary warns
`feature_map_missing`. See [Write a Feature Map](../how-to/write-a-feature-map.md).

### 9. Find Out Why Criterion 2 Failed

Open the report in a browser:

```bash
xdg-open .fc/runs/*/report.html
```

It is one file that loads nothing from the network. Find criterion 2. Its
result is `failed`, decided by rule C2: a check the agent ran failed, and no
model claim can overrule a failed check.

Criterion 2 is an API criterion, so its evidence is HTTP exchanges, not a
video. The agent's exact steps vary between runs. Typically it creates a
January invoice and a March invoice, then exports with
`from=2026-03-01&to=2026-03-31`. Open the last exchange: the CSV still
holds the January row. Open the check below it. It asserted that the
January date was absent, and it was not.

Each evidence file is also in the run folder, under `evidence/ac-2/`. Files
ending `-http.json` hold a request and its response, and files ending
`-check.json` hold a check and its outcome. See
[Read a report](../how-to/read-a-report.md).

### 10. Look Past the Criteria

The three lines below the criteria cover more than the change's claims:

- **Tests** is the [test audit](../reference/glossary.md#test-audit). The
  suite passed on the change. The
  [revert check](../reference/glossary.md#revert-check) then tries the
  change's new tests without the change, to see whether they would catch
  its removal. Here the new test cannot compile without the change, so the
  check could not judge it.
- The warning `probe_tool_missing` reports a passive count of responses
  with [redaction](../reference/glossary.md#redaction) matches. No active check ran.
- **Runtime** is the [baseline sweep](../reference/glossary.md#baseline-sweep).
  It found no errors.

### 11. Fix the Bug and Verify Again

In `export.go`, make `exportCSV` skip invoices outside the range. Add these
lines as the first thing inside its `for` loop:

```go
if (from != "" && inv.Date < from) || (to != "" && inv.Date > to) {
    continue
}
```

Commit and verify again:

```bash
git commit -am "Apply the export's date filter"
fcx verify --base main
```

The new commit gives a new [run key](../reference/glossary.md#run-key), so
this is a fresh run. This time the run should end `verified` and exit 0.
The criteria come from a model, so if one is not verified, read what it
says and what its evidence shows.

Running `fcx verify` again without a new commit does not start over. It
prints the finished run's result and the folder to delete to run again.
`fcx report .fc/runs/<run id>` prints a finished run's summary at any time.

## Check It Worked

- The first run exits 1 with the verdict `failed`, and criterion 2 shows
  `check failed`.
- `report.html` opens from disk, and criterion 2's evidence shows the
  January row in the March export.
- The run after the fix ends `verified` and exits 0.

## If Something Goes Wrong

- **`not_runnable` with `Reason: no model credentials.`** The key was not
  set when the run started. Set it and run again. `fcx` never reuses a
  `not_runnable` run, so the next run starts afresh.
- **`Reason: no manifest.`** The manifest is not committed on `main`. Go
  back to step 3.
- Anything else: see [Troubleshoot a run](../how-to/troubleshoot-a-run.md).

## Verify the Same Change on GitHub

Once your repository has the
[GitHub workflows](../how-to/verify-pull-requests-in-github-actions.md),
push the change and open a pull request. Put the behaviour you expect
in its description. Add the `verify` label.

Open the `feature-complete` check. In the summary comment, follow the
report link and open the evidence for the date range. Check which rows
the download contains. The comparison is the same one you made locally.

## Next Steps

- [Write a manifest](../how-to/write-a-manifest.md) for your own app.
- [Verify before you push](../how-to/verify-before-you-push.md): the
  everyday loop.
- [How a run works](../explanation/how-a-run-works.md) and
  [Evidence and verdicts](../explanation/evidence-and-verdicts.md).
