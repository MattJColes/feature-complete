---
description: Write feature-complete findings as a SARIF 2.1.0 log and upload them to GitHub code scanning from a job that runs no pull request code.
---

# Upload Findings as SARIF

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This page is for a team that tracks alerts in GitHub code scanning
or a SARIF viewer. At the end feature-complete's findings sit there next to
your other alerts. `fcx verify --sarif <path>` writes them as a
[SARIF](../reference/glossary.md#sarif) 2.1.0 log. The SARIF renderer is a
port of lgtmaybe's.

## Before You Start

- `fcx` and `fc-runner` installed. See [Install the CLI](install-the-cli.md).
- For upload: code scanning turned on for the repo.

## Steps

1. **Write the log locally.** Add `--sarif` to any verify run:

    ```bash
    fcx verify --sarif fc.sarif
    ```

    The log holds findings, such as a failed
    [revert check](../reference/glossary.md#revert-check), a console error
    or a confirmed security probe hit. A failed
    [criterion](../reference/glossary.md#criterion) is not a result of its
    own: it has no place in the code. When a tool check found the problem,
    the finding it raised is in the log, and `report.md` lists the
    criterion. The sample log is
    [`report.sarif`](https://github.com/MattJColes/feature-complete/blob/main/examples/report/report.sarif).

2. **Know what each field holds.** The log has one run. Each
   [finding](../reference/glossary.md#finding) is one result:

    | SARIF field | Holds |
    | --- | --- |
    | `tool.driver.version` | The version of `fc-runner` that found the findings, from the result's `runner_version` |
    | `tool.driver.rules` | One rule per finding category, such as `security` or `tests`, sorted |
    | `ruleId` | The finding's category |
    | `level` | `error` for `critical` and `high`, `warning` for `medium`, `note` for `low` and `info`. An unconfirmed finding is always `note` |
    | `message.text` | The title, a blank line, then the body |
    | `locations` | Where it points, as in step 3 |
    | `partialFingerprints` | Two hashes, as in step 4 |
    | `properties` | The finding id, severity, category, source stage, whether it is confirmed, and any route, criterion, suggestion and evidence paths |
    | `invocations` | `executionSuccessful` is `false` for a `not_runnable` run, with a note naming the reason |
    | run `properties` | The verdict, the rule that decided it and the run key |

    Text outside ASCII is written as `\u` escapes, so the file reads the
    same on any console.

3. **Know how runtime findings are placed.** A finding with a source line
   points at its file and line. A runtime finding with no source line
   anchors to a route or a criterion instead
   ([finding reference](../reference/run-contract.md#finding)).
   A finding with a file gets a `physicalLocation`. It gets a line only
   when the line is real in the head commit: a line on the old side of the
   diff, or one whose anchor matched nothing, is left out. A finding with
   only a route gets a `logicalLocations` entry of kind `resource`, named
   like `GET /invoices`. One with only a criterion gets kind `object`, named
   like `criterion ac-2`. GitHub code scanning shows only results with a
   file, so route findings stay in the log for other viewers.

4. **Rely on stable fingerprints.** Each result carries
   `partialFingerprints` with versioned keys, as lgtmaybe's do. A re-run
   that finds the same problem updates the same alert instead of adding one.
   `featureCompleteFingerprint/v1` hashes the file and the title.
   `featureCompleteIdentity/v1` hashes the file, category, diff side and
   anchored source line, so it survives a reworded title. Both are
   lgtmaybe's hashes. A finding with no file uses its route or criterion in
   the file's place.

5. **Upload from the post side, not the verify side.** Uploading SARIF
   needs a write permission. The verify job runs pull request code and must
   hold `contents: read` only
   ([ADR 0003](../decisions/0003-fork-safety-inverts-lgtmaybe.md)). So the
   upload belongs in a job that runs no pull request code and uses data it
   has checked. TODO(phase-2): the post job step that renders the log and
   uploads it, with its permissions.

6. **Check it validates.** Every log feature-complete writes is tested
   against the OASIS SARIF 2.1.0 schema, kept in the repository at
   `testdata/sarif/`. To check a log yourself, validate it with any JSON
   Schema tool, such as `check-jsonschema`:

    ```bash
    uvx check-jsonschema --schemafile testdata/sarif/sarif-schema-2.1.0.json fc.sarif
    ```

## Check It Worked

- `fc.sarif` opens in a SARIF viewer with one result per finding.
- After upload, the alerts show under the repo's code scanning tab.
- A second run with the same findings adds no new alerts.

## Related

- [Run alongside lgtmaybe](run-alongside-lgtmaybe.md)
- [Read a report](read-a-report.md)
- [Report format](../reference/report-format.md)
- [Tune the security probe](tune-the-security-probe.md)
