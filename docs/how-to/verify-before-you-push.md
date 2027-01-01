---
description: The everyday loop - commit, run fcx verify on your branch or uncommitted edits, read the result, and run again after a fix.
---

# Verify Before You Push

**Goal.** You want proof a change works before you open a pull request.
This page is the everyday loop: commit, run `fcx verify`, read the result,
fix and run again. By default, `fcx` posts nothing
anywhere and writes its report to disk.

## Before You Start

- `fcx` and `fc-runner` installed, and Docker running. See
  [Install the CLI](install-the-cli.md).
- A [manifest](../reference/glossary.md#manifest) on your main branch, and
  `fcx doctor` passing. See
  [Check your setup with fcx doctor](check-your-setup-with-fcx-doctor.md).
- A model named in the manifest and its key in your environment. See
  [Connect a model](connect-a-model.md).

## Steps

1. **Commit your change on a branch.** `fcx` reads what the change does
   from your commit messages and the diff. Write a commit message that says
   what a user can now do. The model turns it into numbered
   [criteria](../reference/glossary.md#criterion), so a vague message gives
   vague criteria.

    ```bash
    git switch -c export-csv
    # edit, then:
    git commit -am "Export invoices as CSV" -m "Members can export their invoices as CSV from GET /api/invoices/export."
    ```

    With one commit, its subject is the change's title. With several, the
    branch name is the title, and every commit message joins the
    description.

2. **Preview the criteria (optional).** `fcx criteria` runs only the first
   step. It asks the model what the change claims and boots nothing, so it
   is a cheap first look:

    ```bash
    fcx criteria
    ```

    ```text
    1. Given a member with an invoice, when they call GET /api/invoices/export, then the reply is CSV with a row for the invoice.
       [api, risk medium, stated, /api/invoices/export, as member]
    ```

    If a criterion is wrong, reword your commit message and look again.

3. **Run the verification.**

    ```bash
    fcx verify
    ```

    `fcx` first prints what it compares and the change's
    [run key](../reference/glossary.md#run-key):

    ```text
    fcx: base main at eb7087794bff
    fcx: head export-csv at 338884913aa9, 4 files changed
    fcx: run key fc/1/local/7e5e275c0e65a03e/338884913aa98e49c08a07cccc411d6dd754713b/e3b0c44298fc1c14
    ```

    The base is `origin/HEAD` if it is set, else the first of
    `origin/main`, `origin/master`, `main` and `master` that exists. Pass
    `--base <ref>` to choose another. The change is everything since your
    branch left the base, so commits that landed on the base later are not
    counted as yours.

    Progress goes to stderr, one line as each stage starts and ends. Add
    the global `--quiet` flag to keep only the result and errors.

4. **Read the result.** The summary on stdout gives the
   [verdict](../reference/glossary.md#verdict), each criterion's result and
   the path to the full report:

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

    Open `report.html` in a browser. It is one file that loads nothing from
    the network, and it links each criterion to its evidence: videos,
    photos, HTTP exchanges and checks. See [Read a report](read-a-report.md).

5. **Check the exit code.** `fcx verify` exits with a code you can script
   against:

    | Code | Meaning |
    |---|---|
    | 0 | `verified` or `not_applicable` |
    | 1 | `failed`, or `partially_verified` unless the manifest sets `gate.partial: pass` |
    | 2 | `not_runnable`: the change could not be run, and the summary's `Reason:` line says why |
    | 3 | `fcx` itself failed, or a flag was wrong. stderr says what happened |

    See [Exit codes](../reference/exit-codes.md).

6. **Fix and run again.** Commit the fix and run `fcx verify` again. A new
   commit gives a new run key, so it is a fresh run.

## Include Uncommitted Edits

`--working` verifies your worktree as it is now. It includes edited files
and new files that git does not ignore:

```bash
fcx verify --working
```

The run key's last part becomes a digest of your uncommitted files. Each
new edit or new file changes it, so the next `fcx verify --working` is a
fresh run. Staging a file changes nothing, because `fcx` reads your files,
not git's index.

## Running Again on the Same Change

A finished run is not run twice. If the run key matches a finished run,
`fcx` prints its result again and says so:

```text
fcx: reusing the finished run in .fc/runs/338884913aa9-e3b0c44298fc1c14; delete that folder to run again
```

Delete the folder it names, or make a new commit, to run again.

A run that ended `not_runnable` is the exception. Its cause, such as a
model key you had not set yet, is usually fixed without a new commit. So
`fcx` does not reuse it. It says so and runs again from scratch.

A run against another base is not reused either. The run key names your
head commit, not the base, so `--base` with a branch that gives another
base commit uses the same folder. `fcx` notices, says so, and runs again
from scratch. The same goes for another model, from `--model` or
`fcx config set`, another budget, and for switching `--use-head-manifest`
on or off.

A run that stopped part way is different. Press Ctrl-C once and `fcx`
asks `fc-runner` to remove the [sandbox](../reference/glossary.md#sandbox)
before it exits; a second Ctrl-C quits at once. Either way `fcx` writes
no result and exits 3. Run the same command again and the run picks up
from the steps that finished.

## Where Things Are

Each run has a folder under `.fc/runs/`, named from the head commit and the
worktree digest. `--output <folder>` puts it somewhere else. The `.fc`
folder holds its own `.gitignore`, so git never sees it.

| File | What it holds |
|---|---|
| `report.html` | The full report, with evidence links. |
| `report.md` | The same report as Markdown. |
| `run-result.json` | The result, as data. |
| `evidence/` | Every piece of evidence, and `evidence.json`, its index. |
| `runner.log` | `fc-runner`'s log. Start here when a run breaks. |

`fcx report .fc/runs/<run id>` prints a finished run's summary again and
exits with its code. It takes the same `--format` values as `fcx verify`.

## Choose What Gets Printed

`--format` picks what goes to stdout. `report.html` is always written.

- `human`, the default: the summary above. It is coloured only on a
  terminal. `--no-color` or `NO_COLOR` turns colour off.
- `json`: the run result.
- `markdown`: the report body.
- `agent`: one line per criterion and finding, with evidence paths, for a
  coding agent to act on.

`--sarif <path>` also writes the findings as a SARIF file, for tools that
read that format.

## Try a Manifest Edit

`fcx verify` reads the manifest and the
[Feature Map](../reference/glossary.md#feature-map) from the base branch,
not your branch. If your head commit edits either one, the run warns and
names the files it means:

```text
fcx: warning config_changed: your change edits .feature-complete.yml; this run uses the base branch's copy. Try the edit with --use-head-manifest.
```

Add `--use-head-manifest` to read both from your head commit instead. Use it
to try an edit before you merge it. Commit the edit first, or add `--working`
to read both from your working tree.

## Other Flags

- `--model <name>` overrides `model.model` for one run, to compare models.
- `--base <ref>` picks the base, such as `--base origin/release`.

The full list is in the [CLI reference](../reference/cli.md).

## Check It Worked

- The summary's verdict matches the exit code.
- `report.html` opens from disk and its evidence links work.
- After an edit, `fcx verify --working` starts a fresh run rather than
  reusing the last one.

## Related

- [Verify your first change](../tutorial/verify-your-first-change.md)
- [Read a report](read-a-report.md)
- [Troubleshoot a run](troubleshoot-a-run.md)
- [Set a budget](set-a-budget.md)
- [Exit codes](../reference/exit-codes.md)

## Verify a Teammate's Pull Request

Set `GH_TOKEN` or `GITHUB_TOKEN` in your shell. Use a token that can read the
repository and its pull requests. If you use the GitHub CLI, try this from
a clone with a GitHub `origin`:

```sh
GH_TOKEN="$(gh auth token)" fcx verify --pr 482
```

You can also give the full GitHub pull request URL. The host fetches the
merge base and head into a temporary folder. It uses the base manifest and
leaves your working tree alone. The runner never receives the GitHub token.
The report stays local.
For a custom model endpoint, set the same `model.api_base` and
`model.provider` in your user config. A remote manifest cannot redirect
your API key to a different endpoint.
A remote manifest's `model.provider` picks which provider credential from
your environment is used when your user config names no provider. Set
`model.provider` in your user config to pin it.

Add `--post` to share the criteria as soon as the runner proposes them.
The host checks the evidence before it posts the summary and check run.
Use a token with write access to pull request comments and checks.
A repeat run updates the same comments. A new head gets a new check.

## Check a Review Finding

Save lgtmaybe's `--format agent` output to a file and pass it to verify:

```sh
fcx verify --leads review.txt
```

The agent format omits categories. The runner considers the issues as
possible runtime problems and treats criteria it infers as assumed.
A lead alone cannot fail the gate.
