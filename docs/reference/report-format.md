---
description: The shape of report.md, report.html, the agent and SARIF outputs, the size caps on evidence, and how long evidence is kept.
---

# Report Format

A run produces the same result in several forms. All of them are rendered by
`fcx` from the validated `run-result.json` and the
[evidence index](evidence-index.md). In CI only the post job renders what is
published, so nothing the verify job built reaches a reader. The
[sample report](https://github.com/MattJColes/feature-complete/tree/main/examples/report)
shows every form. [Read a report](../how-to/read-a-report.md) walks through
one.

| Output | Where | Who reads it |
|---|---|---|
| `report.md` | The run folder, and the sticky comment on the pull request | Reviewers on the [forge](glossary.md#forge) |
| `report.html` | The run folder and the CI artifact | Anyone who wants the full evidence offline |
| `--format human` | The terminal | A developer running `fcx verify` |
| `--format json` | stdout | Scripts. It is `run-result.json` |
| `--format agent` | stdout | Coding agents |
| `--sarif <path>` | A file | GitHub code scanning |

## report.md

The summary has a fixed shape, in this order:

1. A heading: `## feature-complete: <verdict> (<n> of <m> criteria verified)`.
2. A table of [criteria](glossary.md#criterion): number, criterion, result and the evidence kinds behind it. An [assumed criterion](glossary.md#assumed-criterion) is marked `(assumed)`.
3. One line for tests, from the test audit and [revert check](glossary.md#revert-check).
4. One line for security, naming the probe level and the worst confirmed hit.
5. One line for runtime, from the [baseline sweep](glossary.md#baseline-sweep): console errors, 5xx responses, accessibility violations and visual changes.
6. Findings in a collapsed `<details>` block.
7. A line naming the model, the rules version and the rule that decided the [verdict](glossary.md#verdict).
8. A hidden `fc-run` marker holding the [run key](glossary.md#run-key), so later runs update the same comment.

It never shows a cost. It must fit the host's comment limit. When it would
not, the findings block is cut first and ends with a link to the full report.
The post job defangs Markdown from the result, so text from the pull request
or the app cannot inject links, images or mentions. Each string is put on one
line and its Markdown characters are escaped. Mentions, issue references and
bare URLs get a zero-width space, so the [forge](glossary.md#forge) does not
link them. Paths and the model name go in code spans. A hidden marker in the
text is removed, so it cannot pose as one feature-complete wrote.

Where the [evidence store](glossary.md#evidence-store) allows, the comment
shows photos and preview loops inline. Every image has alt text that names
the criterion and the shot. The table is plain text, so the verdict reads
correctly with no media at all. The comment always ends with a link to the
full bundle.

## report.html

One self-contained HTML file with inline CSS and script. It loads nothing
from the network. Its Content-Security-Policy allows media only from
`'self'`, and every link into `evidence/` is relative. Unzip the artifact,
open the file from disk, and every photo, video, trace and HAR link works.

Every string from the result is escaped. A criterion's reasoning that holds
`<script>` shows as text.

The page has these parts, in order:

1. A header with the [verdict](glossary.md#verdict), how many criteria were
   verified, the pull request, the head commit, the model, the rule that
   decided and the exit code. A `not_runnable` or `not_applicable` report
   names its reason here.
2. Any warnings, such as `config_changed`.
3. One row per [criterion](glossary.md#criterion). Select a row to open its
   card: the quote it came from, what the model proposed, and for an
   `unverified` criterion, why the rule did not accept the proof. Photos and
   videos play inline. Traces, request logs and checks are linked files. A
   preview loop is left out, since its video is shown. The first failed
   criterion opens on load.
4. Findings, worst first. Each card links the evidence it cites.
5. The [baseline sweep](glossary.md#baseline-sweep) counts, then base and
   head photos of each changed page side by side, with the diff when there
   is one.
6. The test audit and the security probe.
7. The [evidence index](evidence-index.md): every file with its kind, stage,
   criterion, size, the start of its SHA-256 and its
   [redaction](glossary.md#redaction) status. Hover the short hash to see
   the full one.
8. A footer with the [run key](glossary.md#run-key) and the start and finish
   times.

## Agent Format

`--format agent` is built for a coding agent to read and act on, as
lgtmaybe's agent format is. It opens with the verdict and an instruction to
fix what is not verified. Then it prints exactly one line per
[criterion](glossary.md#criterion) and one per
[finding](glossary.md#finding), each ending with its evidence paths,
relative to the run folder. It never writes colour codes. Every string from
the result is put on one line with its control characters removed. See the
sample
[`report.agent.txt`](https://github.com/MattJColes/feature-complete/blob/main/examples/report/report.agent.txt).

## Human Format

`--format human` is the terminal summary: the verdict, the criteria, the
findings worst first, then the tests, security and runtime lines. It uses
colour only when the caller asks for it, which `fcx` does when stdout is a
terminal. Like the agent format, it strips control characters from the
result, so a hostile title cannot move the cursor or rewrite the screen.
See the sample
[`report.human.txt`](https://github.com/MattJColes/feature-complete/blob/main/examples/report/report.human.txt).

## SARIF

`--sarif <path>` writes findings as SARIF 2.1.0, ported from lgtmaybe's
renderer. Findings anchored to a file and line show in GitHub code
scanning. Each result keeps versioned `partialFingerprints` keys,
`featureCompleteFingerprint/v1` and `featureCompleteIdentity/v1`, built as
lgtmaybe's are, so the same finding is matched across runs. Failed criteria
are not results, since they have no place in the code. See
[Upload findings as SARIF](../how-to/upload-findings-as-sarif.md) for every
field.

## Size Caps

Caps keep a bundle small enough to upload and open. These are defaults to
tune, not measured limits.

| Item | Cap |
|---|---|
| MP4, per criterion | 50 MB |
| GIF or WebP preview | 5 MB |
| PNG | 5 MB |
| `trace.zip` | 50 MB |
| HAR | 25 MB |
| One log file | 5 MB, trimmed to the run window |
| Any other item | 5 MB |
| Whole bundle | 500 MB |
| Inline media in one GitHub comment | 10 MB per file, the host's image limit |

`fc-runner` checks each file as it records it. A file over its kind's cap, or
one that would take the bundle past 500 MB, is deleted and listed under
`dropped` in the [evidence index](evidence-index.md), with its size and the
cap it broke. A preview is tried as a GIF first, then as a WebP. If both are
over 5 MB, the preview is dropped and the MP4 stays. A run never fails
because of a cap, and the [verdict rules](verdict-rules.md) work from what
is left.

A file under its cap but over the host's inline limit stays in the bundle.
It is left out of the comment with a note and a link.

## Retention

Bucket stores keep evidence for 30 days by default
(`evidence.store.ttl_days`), set as a lifecycle rule on the bucket. CI
artifacts keep it for 14 days by default (`retention-days` in the workflow),
within what the host allows. Both are defaults to tune. The reasons are in
[ADR 0008](../decisions/0008-evidence-stores.md).
