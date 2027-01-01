---
description: The files in a run folder, the shape of report.md, report.html, the terminal, agent, JSON and SARIF outputs, the warnings a run can raise and the size caps on evidence.
---

# Report Format

`fcx verify` writes one run's result in several forms. All of them are
rendered by `fcx` from `run-result.json` and the
[evidence index](evidence-index.md), after both pass their schemas.
`fcx report <run folder>` renders them again from the same files.
[Read a report](../how-to/read-a-report.md) walks through one.

## The Run Folder

Each run gets its own folder, `.fc/runs/<run id>/` by default, or the folder
you pass with `--output`. The run ID is the first 12 characters of your head
commit, a dash, and a digest of the uncommitted files `--working` adds. `fcx` writes a
`.gitignore` into `.fc/`, so nothing in it is committed.

| File | What it holds |
|---|---|
| `run-result.json` | The result: [verdict](glossary.md#verdict), criteria, findings, tests, sweep counts and warnings |
| `report.md` | A Markdown summary, safe to paste into a pull request description |
| `report.html` | The full report, with every photo, video and file linked. Open it in a browser |
| `evidence/` | Every file the run recorded, and `evidence/evidence.json`, the [evidence index](evidence-index.md) |
| `runner.log` | What `fc-runner` printed. Read it when a run ends `not_runnable` |
| `run-request.json` | What `fcx` asked `fc-runner` to do: the change, the manifest and the model |
| `change.diff` | The diff of your change against its base |
| `feature-map.md` | The [Feature Map](glossary.md#feature-map) the run used, when there is one |

`fcx` removes the base and head checkouts it made when the run ends. The
folder also holds `.fc/state/`, where `fc-runner` keeps what it needs to
resume an interrupted run. A run folder stays until you delete it. A finished
run is reused for the same [run key](glossary.md#run-key), so delete its
folder to run the same commit again. A `not_runnable` run is never reused:
`fcx` clears its result, evidence and `.fc/state/` and runs again.

## Outputs

| Output | Where | Use it for |
|---|---|---|
| `--format human` | stdout. The default | Reading the result in a terminal |
| `--format markdown` | stdout. The same text as `report.md` | Pasting into a pull request |
| `--format json` | stdout. The same as `run-result.json` | Scripts |
| `--format agent` | stdout | A coding agent that will fix what failed |
| `--sarif <path>` | A file | Editors and tools that read SARIF |
| `report.md`, `report.html` | The run folder, always | Reviewing the evidence |

Progress lines, warnings and errors go to stderr, each starting `fcx:`.
`--quiet` drops the progress lines.

## report.md

The summary has a fixed shape, in this order:

1. A heading: `## feature-complete: <verdict> (<n> of <m> criteria verified)`.
2. For a `not_runnable` or `not_applicable` run, a `**Reason:**` line, such as `boot failed`.
3. A table of [criteria](glossary.md#criterion), with four columns. `#` is the criterion's number. `Criterion` is its Then clause. `Result` is its status, `(stated)` or [`(assumed)`](glossary.md#assumed-criterion), and the reason code unless it is `ok`. If `edited_by_author` is true, the table and both CLI views add `edited by author` after the source. `Evidence` lists the kinds of valid evidence behind it.
4. A `**Tests:**` line from the [test audit](glossary.md#test-audit): the test command, its outcome and counts, the [revert check](glossary.md#revert-check), the [forward check](glossary.md#forward-check) when the change edited or deleted tests, and any criterion no new test covers. It also gives the [mutation check](glossary.md#mutation-check) score, or the reason the check was skipped. It reads `not run.` when there was no test audit.
5. A Security line when the result has a `security` summary. It shows the
   [security probe](glossary.md#security-probe) level, confirmed hits and
   the route count if known. It lists excluded path patterns and names
   each skipped check, its reason and its route if given. At level `off`
   it says `Probe disabled.` instead.
6. A `**Runtime:**` line with the [baseline sweep](glossary.md#baseline-sweep) counts: pages, console errors, failed requests, server log errors, axe violations and visual changes. Visual changes are left out when no page could be compared with base.
7. One `**Warning (<code>):**` line per [warning](#warnings).
8. The [findings](glossary.md#finding), worst first, in a collapsed `<details>` block. Each reads `[SEVERITY · category] Title (location). Body`, with `· unconfirmed` added to the tag of an unconfirmed finding.
9. A line naming the model, the rules version and the rule that decided the verdict.
10. A hidden HTML comment, `<!-- fc-run:<run key> -->`, that names the run.

In the `Evidence` column, the kinds are `video`, `photo`, `trace`,
`request log`, `log`, `test result`, `metric` and `check`. A check that
failed shows as `failed check`. A criterion with no valid evidence shows
`none`.

The evidence line says where the full report is. For a run on your machine,
it names `report.html` in the run folder, such as
"open `.fc/runs/9f3c2a71d4e8-e3b0c44298fc1c14/report.html`". The path is
relative to the folder you ran `fcx` in. A report posted from CI reads
"open `report.html` from the run's artifact", or links the full report when
an [evidence store](glossary.md#evidence-store) hosts it.

Text from your change, the model or your app is escaped, so it shows as plain
text. A link, image, HTML tag or `@` mention in a criterion or finding cannot
take effect. The report never shows a cost.

## report.html

One self-contained HTML file. It loads nothing from the network, and every
link into `evidence/` is relative. Open it from disk, or copy the whole run
folder elsewhere, and every photo, video and file link still works. Every
string from the result is escaped, so a criterion that holds `<script>`
shows as text.

The page has these parts, in order:

1. A header with the [verdict](glossary.md#verdict), how many criteria were
   verified, your change's title, the head commit, the model, the rule that
   decided and the exit code. A `not_runnable` or `not_applicable` report
   names its reason here.
2. Any [warnings](#warnings).
3. One row per [criterion](glossary.md#criterion), with its Given, When and
   Then, its [surface](glossary.md#surface), its risk and whether it was
   stated or assumed. Select a row to open its card. The card shows the words
   your change used, what the model proposed and why. For an `unverified`
   criterion, it says why the rules did not accept the proof. Photos and
   videos play inline. Traces, request logs and checks are linked files.
4. Findings, worst first. Each card names its severity, category, the stage
   that found it, whether it is confirmed, where it is, and the evidence it
   cites.
5. The [baseline sweep](glossary.md#baseline-sweep) counts, then base, head
   and diff photos of each page that looks different on your branch.
6. The test audit, then a Security section if the result has a security
   summary. It also lists the tools and versions when supplied.
7. The [evidence index](evidence-index.md): every file with its kind, stage,
   criterion, size, the start of its SHA-256 and its
   [redaction](glossary.md#redaction) status. Hover over the short hash to
   see the full one. An item whose redaction failed has no link, as its
   file was removed. Files left out for size are listed below the table.
8. A footer with the [run key](glossary.md#run-key) and the start and finish
   times.

## Human Format

`--format human` is the terminal summary:

```text
feature-complete: failed (1 of 5 criteria verified)
Warning (dependency_refused): The gateway refused metrics.test.

Outside calls
  payments.test - fake file fc/fakes/payments.test.yml (HTTP 200) [ev-0035]
  metrics.test - refused (HTTP 502) [ev-0035]
  Fake file changed in this PR: fc/fakes/payments.test.yml

Criteria
  1  unverified  A CSV of every invoice they can see downloads (stated) - missing outcome check
  2  failed      The CSV holds only March 2026 invoices (stated) - check failed
  3  unverified  Invoices from every account are returned (stated) - missing outcome check
  4  unverified  The response is 403 (stated) - model unverified
  5  verified    An empty state reads 'No invoices yet' (assumed)

Findings
  MEDIUM  accessibility  Accessibility: button-name on GET /invoices
                         GET /invoices
  MEDIUM  tests          An equality operator mutant on line 15 survives the tests
                         src/app/api/invoices/export/route.ts:15
  LOW     tests          answers the export request only checks that the code ran (unconfirmed)
                         tests/export.test.ts:34

Tests     docker compose -f compose.fc.yml exec -T app npm test -- passed: 9 passed, 0 failed, 0 skipped. 3 of 3 new tests fail without the change. Mutation check on the changed lines: mutants 5/6 killed (1 by timing out), 1 survived. No new test covers criterion 3, criterion 4, criterion 5.
Runtime   3 pages, 0 console errors, 0 failed requests, 0 server log errors, 1 axe violation, 1 visual change.

Model claude-sonnet-5-5. Rules v3, rule V4. Exit 1.
Report: .fc/runs/sample/report.html
```

When present, the Security line follows Tests and shows the same details
as in `report.md`.

A `Reason:` line follows the heading for a `not_runnable` or
`not_applicable` run, and a `Warning (<code>):` line follows for each
warning. Colour is on only when stdout is a terminal. `--no-color` or a
non-empty `NO_COLOR` turns it off. Every string from the result is put on one
line with its control characters removed, so a hostile title cannot move
the cursor or rewrite your screen.

## Agent Format

`--format agent` is built for a coding agent to read and act on. It opens
with the verdict and an instruction to fix what is not verified. Then it
prints one line per [criterion](glossary.md#criterion) and one per
[finding](glossary.md#finding). Each line ends with its evidence paths,
relative to the run folder. It never writes colour, and every string is put
on one line with its control characters removed. This excerpt shows one
criterion and one finding:

```text
feature-complete ran this change: failed, 1 of 5 criteria verified (rules v3, rule V4, exit 1).
Act as the developer: fix each criterion that is not verified and each confirmed finding below, then re-run `fcx verify` to confirm. Evidence paths are relative to the run folder.

criterion 2: failed (C2 check failed), stated. Given a member has filtered Invoices to March 2026, when they choose Export CSV, then the CSV holds only March 2026 invoices. Model: Filtered to March 2026 the list held 4 invoices, but Export CSV still reported 'Exported 24 invoices'. The check for 'Exported 4 invoices' failed, so the export ignores the filter. Evidence: evidence/ac-2/a1/t02-c1-snapshot.txt, evidence/ac-2/a1/t05-c1-snapshot.txt, evidence/ac-2/a1/t05-c2-photo.png, evidence/ac-2/a1/t06-c1-check.json, evidence/ac-2/a1/final-photo.png, evidence/ac-2/a1/video.mp4, evidence/ac-2/a1/trace.zip, evidence/ac-2/a1/network.har.zip
finding f-1: medium accessibility, confirmed, at GET /invoices. Accessibility: button-name on GET /invoices. Buttons must have discernible text. Elements: - .icon See https://dequeuniversity.com/rules/axe/4.14/button-name?application=axeAPI Evidence: evidence/sweep/invoices-1a2b3c4d/axe.json

2 criteria not verified, 2 findings.
```

## JSON Format

`--format json` prints `run-result.json`. Its schema is
[`run-result.schema.json`](https://github.com/MattJColes/feature-complete/blob/main/schemas/run-result.schema.json).
The fields a run fills in are:

| Field | Meaning |
|---|---|
| `contract_version`, `rules_version` | The versions of the result format and the [verdict rules](verdict-rules.md) |
| `run_key` | The [run key](glossary.md#run-key) |
| `runner_version` | The `fc-runner` that ran it. `fcx` and its version when `fcx` stopped the run before `fc-runner` started. `unknown` when `fc-runner` failed without a result |
| `started_at`, `finished_at` | When the run started and finished |
| `resumed` | How many times the run was resumed after a crash |
| `verdict`, `verdict_rule` | The verdict and the run rule, V1 to V6, that decided it |
| `reason` | Why the run is `not_runnable` or `not_applicable`. See [Reasons](verdict-rules.md#reasons) |
| `gate.exit_code` | The exit code: 0, 1 or 2. `gate` also holds `check_conclusion` and `commit_status`, which a run on your machine does not use |
| `model` | The `provider`, `model` and `triage_model` that answered |
| `criteria` | One entry per criterion: the criterion, `proposed_status`, `status`, `rule`, `reason_code`, the model's `reasoning`, how many `attempts` started, and the valid `evidence_ids` |
| `findings` | Every [finding](glossary.md#finding). See [Findings](#findings) |
| `tests` | The test audit: `command`, `outcome`, counts, `revert_check`, `forward_check`, `mutation` and `untested_criteria` |
| `sweep` | The baseline sweep counts |
| `usage` | Minutes, model calls, tokens and the estimated spend, for [budgets](../how-to/set-a-budget.md). Never shown in a report |
| `warnings` | Each [warning](#warnings), with its `code` and `message` |
| `evidence_index` | Always `evidence/evidence.json` |

### Findings

Each finding has an `id` (`f-1` and up), a `severity` (`info`, `low`,
`medium`, `high` or `critical`), a `title`, a `body`, a `category` and the
`source` stage that found it. It points at a file and `line`, or at a
`route`. `confirmed` is true when a tool recorded evidence of the problem,
listed in `evidence_ids`. Only a confirmed finding can fail the run, and
only at or above `gate.fail_on`. When the evidence was over its
[size cap](#size-caps), the finding stays but is unconfirmed, and its body
says the evidence was left out.

| Source | Category | Rule | Severity |
|---|---|---|---|
| `sweep` | `runtime` | | `high` for a 5xx from a page or from a request it made. `medium` for console errors or server log errors |
| `sweep` | `runtime` | `pre-existing` | `low` and unconfirmed, for a 5xx the base branch gives too. Its title starts `Pre-existing:` |
| `sweep` | `accessibility` | `axe:<rule id>` | `medium` when any violation is serious or critical, else `low` |
| `sweep` | `visual` | `visual` | `low`, for a page that changed and no criterion explains |
| `test_audit` | `tests` | `revert-check-pass` | `medium`, for a new test that passes without the change |
| `test_audit` | `tests` | `test-edited-to-pass` | `medium`, for an edited test whose base version fails on your change when no criterion asks for the new behaviour |
| `test_audit` | `tests` | `test-edited-as-described` | `info`, for an edited test whose base version fails on your change because a criterion asks for the new behaviour |
| `test_audit` | `tests` | `deleted-test-fails` | `medium`, for a deleted test that fails on your change. It points at the base side of the diff |
| `test_audit` | `tests` | `suite-failed` | `medium`, when the test suite fails or does not build on your branch |
| `test_audit` | `tests` | `mutant-survived` | `medium`, for a [mutant](glossary.md#mutation-check) on a changed line that the tests mapped to the criteria do not kill. It points at the mutated line and cites the mutation test result. When that result is over its size cap, the check reports no score and raises no such finding, because nothing could confirm them |
| `test_audit` | `tests` | `weak-test` | `low` and unconfirmed, for a test that checks too little |
| `test_audit` | `tests` | `mapping-failed` | `info` and unconfirmed, when the model's answer about which criteria the new tests cover did not fit its schema. The suite and the revert check still count |

## SARIF

`--sarif <path>` writes the findings as a SARIF 2.1.0 log with one run.
Editors with a SARIF viewer, and code scanning tools, can read it.

- `tool.driver.name` is `feature-complete`, and `version` is the runner version.
- There is one rule per finding category, and each result's `ruleId` is its category.
- `level` is `error` for a confirmed `critical` or `high` finding, `warning` for a confirmed `medium` one, and `note` otherwise. An unconfirmed finding is always a `note`.
- `message.text` is the title, a blank line, then the body.
- A finding with a file gets a physical location. It gets a start line only when the line is on your side of the diff and is not a guess.
- A finding with no file gets a logical location: its route, such as `GET /invoices`, or `criterion ac-2`.
- `partialFingerprints` holds `featureCompleteFingerprint/v1` and `featureCompleteIdentity/v1`, so a tool can match the same finding across runs.
- Each result's `properties` hold the finding's ID, severity, category, source, whether it is confirmed and its evidence paths.
- The run's `properties` hold the verdict, the verdict rule, the rules version and the run key.

A `not_runnable` run sets `executionSuccessful` to false, with a notification
that names the reason. Criteria are not SARIF results, since they have no
place in the code.

## Warnings

A warning does not change the verdict. It tells you something the run could
not do, or did differently.

| Code | What it means | What to do |
|---|---|---|
| `dependency_refused` | A call had no matching response or TLS failed | [Check the fake file](../how-to/fake-outside-calls.md) |
| `dependency_synthesised` | Reserved for a model response | Review the network evidence |
| `probe_tool_missing` | The security probe did not run. The sweep reports how many responses it checked and how many had a redaction match | [Check which paths count](../how-to/write-a-manifest.md#configure-the-redaction-count). Zero matches cannot establish that the app is secure |
| `config_changed` | Your change edits the manifest or the Feature Map. The run used the base branch's copies | Pass `--use-head-manifest` to try your edits |
| `feature_map_missing` | There is no Feature Map, so the agent had no routes, roles or gotchas to go on | Run `fcx map init` to draft one. See [Write a Feature Map](../how-to/write-a-feature-map.md) |
| `feature_map_invalid` | An entry in the Feature Map breaks its format. The run still used the map | Run `fcx map lint` and fix each problem it prints |
| `criterion_dropped` | A criterion was dropped because its surface is turned off in the manifest | Turn the surface on under `surfaces` in the [manifest](manifest.md), or ignore it |
| `intent_schema_failed` | The intent reply failed its schema twice | Check the model and retry verification |
| `infra_not_verified` | Infrastructure files got no criteria, because the [sandbox](glossary.md#sandbox) cannot deploy them | Review those files yourself |
| `base_photos_missing` | The base build did not boot, or could not show a page or answer a request. So the sweep skipped the checks that needed it. The message says how many and why. A 5xx it could not check stays a confirmed finding, and a page it could not compare finds no change | See [The base build did not boot](../how-to/troubleshoot-a-run.md#the-base-build-did-not-boot) |
| `budget_exhausted` | The run hit its time, spend or turn budget and started no more work. The message names the criteria it skipped | See [Set a budget](../how-to/set-a-budget.md) |
| `evidence_dropped` | ffmpeg is not installed, so the named criteria's `ui` attempts have no MP4 video or preview. Their photos, trace and HAR still count | Install ffmpeg and run again. See [Troubleshoot a run](../how-to/troubleshoot-a-run.md#videos-are-not-recorded) |
| `interrupted_tool` | A crash cut off a tool call that is not [replay-safe](glossary.md#replay-safe), so it was not repeated | Rerun to check the criterion again |
| `evidence_dropped` | One or more files were over their [size cap](#size-caps), so they were left out. The message names each file, its size and the cap it broke | See [Evidence was left out](../how-to/troubleshoot-a-run.md#evidence-was-left-out) |
| `redaction_failed` | An item could not be scanned for secrets, so its file was removed and it counts for nothing. The message names each item | See [Evidence was left out](../how-to/troubleshoot-a-run.md#evidence-was-left-out) |

`fc-runner` also sends `evidence_dropped` and `redaction_failed` as
progress events, one per file, as the stage that wrote it ends. So
`fcx verify` prints them while the run goes on.

## Size Caps

Caps keep a run folder small enough to open and share. These are defaults to
tune, not measured limits.

| Item | Cap |
|---|---|
| MP4 video | 50 MB |
| GIF or WebP preview | 5 MB |
| PNG photo | 5 MB |
| `trace.zip` | 50 MB |
| Network item, such as a HAR | 25 MB |
| One log file | 5 MB |
| Any other item | 5 MB |
| All evidence in one run | 500 MB |

`fc-runner` checks each file as it records it. A file over its cap, or one
that would take the run past 500 MB, is not kept. It is listed under
`dropped` in the [evidence index](evidence-index.md), with its size and the
cap it broke, and the result warns `evidence_dropped`. A preview is tried as a GIF first, then as a WebP. If both are
over 5 MB, the preview is dropped and the video stays. A run never fails
because of a cap, and the [verdict rules](verdict-rules.md) work from what
is left.

- A tool call whose file is left out carries on. The agent is told the
  file was not recorded and cannot be cited. It sees at most 64 KB of the
  output, a default to tune.
- A `ui` attempt whose photo after the last action is left out carries
  on. The rest of its recording is kept, but the criterion cannot end
  `verified`.
- A check whose record is left out does not count. If that check failed,
  the attempt cannot end `verified`.
- The baseline sweep and the test audit carry on too. A finding whose
  evidence was left out stays, but unconfirmed, so it cannot fail the run.
- A visual change whose photos were left out is not shown to the model. It
  is an unconfirmed `low` finding instead.
