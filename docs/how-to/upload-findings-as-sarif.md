---
description: Write feature-complete findings as a SARIF 2.1.0 log and upload them to GitHub code scanning from a job that runs no pull request code.
---

# Upload Findings as SARIF

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This page is for a team that tracks alerts in GitHub code scanning
or a SARIF viewer. At the end feature-complete's findings sit there next to
your other alerts. `fc verify --sarif <path>` writes them as a
[SARIF](../reference/glossary.md#sarif) 2.1.0 log. The SARIF renderer is a
port of lgtmaybe's.

## Before You Start

- `fc` and `fc-runner` installed. See [Install the CLI](install-the-cli.md).
- For upload: code scanning turned on for the repo.

## Steps

1. **Write the log locally.** Add `--sarif` to any verify run:

    ```bash
    fc verify --sarif fc.sarif
    ```

    The log holds findings, such as a failed
    [revert check](../reference/glossary.md#revert-check), a console error
    or a confirmed security probe hit. TODO(task-19): whether a failed
    [criterion](../reference/glossary.md#criterion) also appears in the
    log.

2. **Know what each field holds.** TODO(task-19): a table of the SARIF
   fields and where each comes from, including severity to `level`.

3. **Know how runtime findings are placed.** A finding with a source line
   points at its file and line. A runtime finding with no source line
   anchors to a route or a criterion instead
   ([finding reference](../reference/run-contract.md#finding)).
   TODO(task-19): how a route-anchored finding is written in SARIF.

4. **Rely on stable fingerprints.** Each result carries
   `partialFingerprints` with versioned keys, as lgtmaybe's do. A re-run
   that finds the same problem updates the same alert instead of adding one.
   TODO(task-19): the key names.

5. **Upload from the post side, not the verify side.** Uploading SARIF
   needs a write permission. The verify job runs pull request code and must
   hold `contents: read` only
   ([ADR 0003](../decisions/0003-fork-safety-inverts-lgtmaybe.md)). So the
   upload belongs in a job that runs no pull request code and uses data it
   has checked. TODO(phase-2): the post job step that renders the log and
   uploads it, with its permissions.

6. **Check it validates.** The log should validate against the SARIF 2.1.0
   schema before upload. TODO(task-19): the command or tool to check it.

## Check It Worked

- `fc.sarif` opens in a SARIF viewer with one result per finding.
- After upload, the alerts show under the repo's code scanning tab.
- A second run with the same findings adds no new alerts.

## Related

- [Run alongside lgtmaybe](run-alongside-lgtmaybe.md)
- [Read a report](read-a-report.md)
- [Report format](../reference/report-format.md)
- [Tune the security probe](tune-the-security-probe.md)
