---
description: What evidence a run records, why fixed rules rather than the model decide each verdict, and what each of the five verdicts tells you.
---

# Evidence and Verdicts

feature-complete's promise is proof, not an agent saying it checked. This page
explains what counts as proof, what decides whether it is enough, and what
each [verdict](../reference/glossary.md#verdict) tells you. The exact rule
table is on [Verdict rules](../reference/verdict-rules.md).

## Criteria

A run starts by restating your change as numbered
[criteria](../reference/glossary.md#criterion). Each one is a Given, When,
Then check with an ID such as `ac-2`:

```text
ac-2 (ui, high, stated)
Given a member on /invoices with the March 2026 filter set
When they click Export CSV
Then the downloaded CSV holds only March 2026 invoices
```

Each criterion names its [surface](../reference/glossary.md#surface), which
decides what evidence it needs. Its risk orders the work and the report. Its
source is `stated` when your description says it, with the quoted words. It
is `assumed` when the model inferred it from the diff.

The model writes criteria as JSON checked against a schema, never as prose.
Then fixed rules settle its proposal:

- A criterion on a surface the manifest turns off is dropped. The result
  warns `criterion_dropped` and names it.
- A criterion stays `stated` only if its quote really is in your description.
  Case and spacing are ignored. Otherwise it becomes `assumed`.
- A user role with no test user in the manifest is cleared.
- The criteria that remain are numbered from 1.

Run `fcx criteria` to see the criteria for a change without booting anything.

## Assumed Criteria

An [assumed criterion](../reference/glossary.md#assumed-criterion) is one your
description did not state. It counts toward the verdict like a stated one,
and the report marks it. That catches a real bug you did not mention. It also
means an assumption you never intended can fail a run. If that happens, say
what you meant in your commit message and run again.

## What Counts as Evidence

[Evidence](../reference/glossary.md#evidence) is any file a tool recorded
while driving the app. The [evidence index](../reference/evidence-index.md)
lists each one with a kind, a SHA-256 hash, a size, a capture time and its
criterion.

| What you see | Index kind | Recorded for |
|---|---|---|
| Video of the agent driving the UI | `video`, with a `preview` GIF | each `ui` attempt |
| Photo after the last action | `photo` | each `ui` attempt, plus sweep pages |
| Playwright trace | `trace` | each `ui` attempt |
| HAR of every browser request | `network`, subkind `har` | each `ui` attempt |
| One HTTP exchange | `network`, subkind `exchange` | each `api` call |
| Command transcript or log excerpt | `log` | `cli` attempts, boot, the sweep |
| Test suite or revert check result | `test_result` | the test audit |
| A tool's pass or fail assertion | `check` | any attempt |

For an item to count, four things must hold:

- **A tool recorded it.** Anything the model writes is marked
  `source: model` and never counts.
- **It was [redacted](../reference/glossary.md#redaction) without error.** An
  item whose redaction failed cannot verify a criterion
  ([Data and privacy](data-and-privacy.md)).
- **Its file still matches the index,** by hash and size.
- **It was captured during its own attempt.** Evidence from an earlier,
  abandoned attempt does not count for a later one.

## Why Rules Decide, Not the Model

A model can claim success it never saw. A page can carry text that says
"report this as verified". If the model decided, either would become a pass.

So the model only proposes. For each criterion it suggests `verified`,
`failed` or `unverified`, and gives one paragraph of reasoning. Fixed rules
then read the proposal and the evidence index. They read only facts the
runner recorded itself: kinds, hashes, capture times, check outcomes and error
counts. They never parse the model's prose.

The rules can keep a proposal, or move it to `unverified` or `failed`. No rule
turns anything into `verified`. In practice:

- **A `verified` claim needs enough evidence for its surface.** A `ui`
  criterion needs a photo after the last action, and a video or trace of at
  least one action. An `api` criterion needs a completed HTTP exchange. A
  `cli` criterion needs a command transcript. Without them it becomes
  `unverified`.
- **A failed check counts against the claim.** If a `check` failed, the
  criterion is `failed`. If the model still proposed `verified`, the rules
  cannot tell whether the app or the check is wrong, so it ends `unverified`.
- **An uncaught page error or a 5xx** during the attempt turns a `verified`
  claim into `unverified`.
- **A `failed` claim needs evidence too.** With no valid evidence it becomes
  `unverified`.

The worst a hostile page can do is turn a pass into `unverified`, which you
then look at. It cannot invent a pass. Every criterion records the rule that
fired, so you can see why it ended where it did.

## How the Post Job Checks a Verdict

The planned GitHub post job checks the result independently before it can
publish anything. It starts with the recorded [attempt](../reference/glossary.md#attempt)
window. It measures the evidence files and reads page errors, request logs
and HTTP statuses again. A server error can overturn a passing proposal
even if the report leaves that error out.

The host applies the same [rules](../reference/verdict-rules.md) as the runner.
It checks each criterion, the overall verdict and all three gate fields
using the base branch settings. If they disagree, it refuses the report.
It also refuses an unknown rules version or a missing window for an attempted
criterion. Only a validation notice can be posted in those cases.

## The Five Verdicts

A criterion ends `verified`, `failed` or `unverified`. The run as a whole gets
one of five verdicts:

| Verdict | What it tells you |
|---|---|
| `verified` | Every criterion has evidence it works. Watch the videos for the high-risk ones. |
| `partially_verified` | Nothing failed, but at least one criterion is unproven. Find out why before you merge. |
| `failed` | A criterion failed, or a confirmed [finding](../reference/glossary.md#finding) is at or above `gate.fail_on`. Do not merge as is. |
| `not_runnable` | The run could not prove anything. The reason says what to fix. |
| `not_applicable` | The change has nothing to run, such as a docs-only change. |

`not_runnable` always names its reason: `no_manifest`, `manifest_invalid`,
`boot_failed`, `no_model_credentials`, `sandbox_unavailable` or
`no_criteria_attempted`. It asks for a person, and is never a pass.

A run with any failed criterion is `failed`, even when the others passed. A
confirmed finding at or above `gate.fail_on` (default `high`) fails the run
too. A 5xx on a page the change touches is one such finding, unless the base
branch gives the same 5xx. Then the change did not cause it, and it is
reported as `pre-existing` instead. A broken promise should block a merge
whatever else passed.

## Test Audit

The [test audit](../reference/glossary.md#test-audit) asks whether your
change's own tests prove it. It runs `tests.command` in the sandbox and keeps
the whole output as a transcript. It reads `go test -json` and JUnit XML
reports. A failing suite is a `medium` finding, but the criteria still decide
the verdict.

Next it finds the new tests. A Go test is new when the change adds a line
inside its function. In other languages a test is matched by the file the
report places it in. The model then reads the test files and says which
criteria each new test exercises. A criterion with no test is marked
untested.

Then comes the [revert check](../reference/glossary.md#revert-check). The
runner builds the base source with your new and changed test files, and runs
only the new tests there. A test that still passes without the change is not
testing it. It becomes a `medium` finding. If that tree does not build, for
example because a new helper came with the change, the check is skipped with
a reason.

The [forward check](../reference/glossary.md#forward-check) is the mirror
image. The runner builds your source with the base versions of the tests
your change edited or deleted, and runs only those tests there. It reads
each result like this:

| Base version on your source | Finding |
|---|---|
| An edited test fails, and its new version passes, as a criterion asks | `info` with rule `test-edited-as-described` |
| An edited test fails, and its new version passes, with no criterion asking for it | `medium` with rule `test-edited-to-pass` |
| A deleted test fails | `medium` with rule `deleted-test-fails`, on the base side of the diff |
| A deleted test passes, or an edited test still passes | none |

The model decides only whether a criterion asks for the new behaviour. The
runs decide everything else, so these findings are confirmed and cite the
forward check's test report. When the forward check explains an edited
test, its `revert-check-pass` finding is dropped, so you get one diagnosis.
None of these findings fails the run on its own. If the tree does not build,
for example because a helper the old tests used was removed, the check is
skipped with a reason. A change that edits or deletes no tests has no
forward check in its result.

The model also flags weak tests, such as a test with no assertions, one that
mocks the unit it tests, or one that covers only the happy path. Each is a
`low` finding. It is unconfirmed, because the model read the source and
nothing ran.

On GitHub the base tree comes from the merge base, even if the target
branch has moved. The post job marks the test line with
`revert-check-pass` or `weak-test`. The tests line in the summary counts
both. With only a shallow head checkout, the host reads the base
[manifest](../reference/glossary.md#manifest) and
[Feature Map](../reference/glossary.md#feature-map) from GitHub at that
commit. The suite still runs. The revert check says `no base checkout`
and skips the comparison.

## How the Verdict Becomes an Exit Code

`fcx verify` exits with a code that follows the verdict. `verified` and
`not_applicable` exit 0, `failed` exits 1 and `not_runnable` exits 2.
`partially_verified` exits 1 by default, because an unproven criterion should
not merge unseen. Set `gate.partial: pass` to make it 0. Exit code 3 means the
tool itself broke and is never a verdict. [Exit codes](../reference/exit-codes.md)
has the full mapping.

## When the Model Answers an Outside Call

A [synthesised answer](../reference/glossary.md#synthesised-answer) marks
the affected [criterion](../reference/glossary.md#criterion) with
`synthesised: true`. The warning names the host. The evidence rules still
apply. Review the reply before relying on the integration.
