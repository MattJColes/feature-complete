---
description: Run fcx verify on your local branch or uncommitted edits before you push, and read the result without posting anything.
---

# Verify Before You Push

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This page is for a developer who wants proof a change works before
opening a pull request. At the end you have run `fcx verify` on your branch,
or on edits you have not committed, and you have a local report with a
[verdict](../reference/glossary.md#verdict). Nothing is posted anywhere.

## Before You Start

- `fcx` and `fc-runner` installed. See [Install the CLI](install-the-cli.md).
- Docker running.
- A [manifest](../reference/glossary.md#manifest) on the base branch, and
  `fcx doctor` passing. See
  [Check your setup with fcx doctor](check-your-setup-with-fcx-doctor.md).
- A model credential in your environment. See
  [Choose a model](choose-a-model.md).

## Steps

1. **Check which base you compare against.** By default `fcx verify`
   compares your committed changes with `origin/HEAD`. If that is missing it
   tries `origin/main`, `origin/master`, `main`, then `master`. Pass
   `--base` to choose. The change is measured from the merge base, the
   commit where your branch left the base. A commit that landed on the base
   after you branched does not show up as a change of yours. `fcx` prints
   what it resolved before it starts:

    ```text
    fcx: base origin/main at 4b1d7e2c9a0f
    fcx: head feat/export-csv at 9f3c2a71d4e8, 4 files changed
    fcx: run key fc/1/local/2958cd35b45e63fe/9f3c2a71d4e8b60c5a1f2e3d4c5b6a7980716253/e3b0c44298fc1c14
    ```

2. **Verify your commits.**

    ```bash
    fcx verify
    ```

    Progress goes to stderr, one line as each stage starts and ends. The
    result, `report.md`, `report.html` and `evidence/` land in
    `.fc/runs/<run id>/`, or in `--output`. The `.fc` folder holds its own
    `.gitignore`, so git never sees it. The summary on stdout ends with the
    report's path:

    ```text
    feature-complete: failed (1 of 2 criteria verified)
      1. verified   the reply is CSV with a row for the invoice [C7 ok]
      2. failed     the CSV lists only the March invoice [C2 check_failed]
    Findings: none
    Model: claude-sonnet-5-5. Rules v2, rule V4.
    Report: .fc/runs/2e5a5b61d236-e3b0c44298fc1c14/report.html
    ```

    Add `--quiet` to drop the progress lines and keep only the summary and
    errors.

3. **Include uncommitted edits.** Add `--working` to verify what is in your
   worktree now, including new files that git does not ignore.

    ```bash
    fcx verify --working
    ```

4. **Know when a run is new.** Each run has a
   [run key](../reference/glossary.md#run-key). Locally it is built from a
   repo ID, the head commit and a digest of your uncommitted files. Running
   again with the same key resumes or returns the earlier run; it does not
   start over: `fcx` prints that it is reusing the finished run, and you
   delete its folder to run again. With `--working`, any new edit or new file changes the
   digest, so it starts a fresh run. Staging a file does not, because the
   run reads your files, not the index. Without `--working` the run reads
   only commits, so the digest is always `e3b0c44298fc1c14`, the digest of
   no changes. The key is the last of the lines `fcx` prints at the start,
   shown in step 1.

5. **Test a manifest change.** The manifest comes from the base branch, even
   locally. `--use-head-manifest` reads it from your head instead, so you
   can try an edit before pushing ([CLI reference](../reference/cli.md)). CI
   refuses that flag. The run says which copy it used:

    ```text
    fcx: warning: using the manifest from your head (--use-head-manifest); CI always reads the base branch's
    ```

    Without the flag, a change that edits the manifest gets a
    `config_changed` warning, and the run still uses the base branch's copy.

6. **Pick an output format.** `--format human` is the default.
   `--format json` prints the run result, `--format markdown` prints the
   report body, and `--format agent` prints one line per
   [criterion](../reference/glossary.md#criterion) and finding for a coding
   agent. `--sarif <path>` also writes findings as SARIF, which
   [Upload findings as SARIF](upload-findings-as-sarif.md) explains. The
   HTML report is always written. Human output is coloured only on a
   terminal, and `--no-color` or `NO_COLOR` turns colour off.

7. **Use the exit code.** 0 means `verified` or `not_applicable`. 1 means
   `failed`, or `partially_verified` when `gate.partial` is `fail`. 2 means
   the change could not run, and 3 means the tool itself broke. See
   [Exit codes](../reference/exit-codes.md).

8. **Verify a teammate's pull request.** `--pr` takes a pull request URL or
   number. `fcx` fetches it through its [forge](../reference/glossary.md#forge)
   with your own token and runs it locally. It posts nothing unless you add
   `--post`. TODO(phase-2): which token variable each forge reads.

## Check It Worked

- `.fc/runs/<run id>/report.html` opens from disk.
- The exit code matches the verdict in the summary.
- A second `fcx verify --working` after an edit starts a new run.
- A clean run prints `feature-complete: verified` with every criterion
  `verified`, and exits 0.

## Related

- [Verify your first change](../tutorial/verify-your-first-change.md)
- [Read a report](read-a-report.md)
- [CLI reference](../reference/cli.md)
- [Use from a coding agent over MCP](use-from-a-coding-agent-over-mcp.md)
