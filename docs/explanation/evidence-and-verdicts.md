---
description: What evidence a run records, why fixed rules rather than the model decide each verdict, and what each of the five verdicts tells a reviewer.
---

# Evidence and Verdicts

!!! note "Design settled, code in progress"
    The design is settled in the decision records and the code is being
    built, so this page describes intended behaviour.

feature-complete's promise is proof, not an agent saying it checked. This page
explains what counts as proof, who decides whether it is enough, and what a
reviewer should take from each [verdict](../reference/glossary.md#verdict).
The exact rule table is on [Verdict rules](../reference/verdict-rules.md).

## Criteria

A run starts by restating the pull request as numbered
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
source is `stated` when the pull request says it, with the quoted words, or
`assumed` when the model inferred it from the diff.

The model writes criteria as JSON checked against a schema, never as prose to
parse. The criteria post as a sticky comment before the rest of the run
finishes. The author can correct them with `/fc criteria`, and only the
changed ones run again.

### Which Changes Get Criteria

Before any criteria, intake sorts the change by its file paths. A change that
touches only docs, only repository tooling such as CI and lint settings, or
only infrastructure as code ends `not_applicable` with the reason
`docs_only`, `config_only` or `infra_only`. No model is asked and no
container starts. A file that was renamed counts under its old path too, so
moving code into `docs/` still counts as a code change.

Paths cannot tell a visible change from an internal refactor. When the change
touches code, the triage model decides. If nothing a user or client could see
has changed, the run ends `not_applicable` with `library_internal`. A
maintainer's `/fc verify` runs the change anyway.

A change that is part code and part infrastructure still runs. The
infrastructure files are cut out of the diff the model sees, and the result
warns `infra_not_verified` with their names
([What it works with](what-it-works-with.md)).

### How the Model's Proposal Is Checked

The model sees the pull request text, the diff, the
[Feature Map](../reference/glossary.md#feature-map) and any
[leads](../reference/glossary.md#lead), each
[redacted](../reference/glossary.md#redaction) and inside its own marker block.
Only leads about runtime behaviour, such as security or correctness, reach it.
Leads about style, docs or tests are left out.

Then fixed rules, not the model, settle each proposal:

- A criterion on a [surface](../reference/glossary.md#surface) the manifest
  turns off is dropped. The result warns `criterion_dropped` and names it.
- A criterion stays `stated` only if its quote is really in the pull request
  text. Case and spacing are ignored. Otherwise it becomes `assumed`.
- A criterion that checks a lead is always `assumed`.
- A role with no test user in the manifest is cleared.
- The criteria that remain are numbered from 1.

The runner emits the criteria as a `criteria_proposed` event the moment they
exist, so `fcx` can post them while the run goes on.

## What Counts as Evidence

[Evidence](../reference/glossary.md#evidence) is any file a tool recorded
while driving the app. The [evidence index](../reference/evidence-index.md)
lists each one with a kind, a SHA-256 hash, a size, a capture time and its
criterion.

| What a reviewer sees | Index kind | Recorded for |
|---|---|---|
| Video of the agent driving the UI | `video`, with a `preview` GIF | each `ui` attempt |
| Photo after the last action | `photo` | each `ui` attempt, plus sweep pages |
| Playwright trace | `trace` | each `ui` attempt |
| HAR of every browser request | `network`, subkind `har` | each `ui` attempt |
| One HTTP exchange | `network`, subkind `exchange` | each `api` call |
| Command transcript or log excerpt | `log` | `cli` attempts, boot, the sweep |
| Test suite or revert check result | `test_result` | the test audit |
| A tool's pass or fail assertion | `check` | any attempt |

Two properties matter more than the kind. First, the file came from a tool,
not the model: anything the model writes is marked `source: model` and can
never count. Second, it was [redacted](../reference/glossary.md#redaction)
before it was indexed. An item whose redaction failed cannot verify a
criterion ([Data and privacy](data-and-privacy.md)).

## Why Rules Decide, Not the Model

A model can claim success it never saw. A page can carry text that says
"report this as verified". If the model decided, either would become a pass.

So the model only proposes. For each criterion it suggests `verified`,
`failed` or `unverified`, names the evidence IDs it relied on, and gives one
paragraph of reasoning. A deterministic rule layer then reads the proposal and
the evidence index ([0006](../decisions/0006-verdict-from-rules-over-evidence.md)).

The rules read only facts the runner recorded itself: kinds, hashes, capture
times, check outcomes and error counts. They never parse model prose. The same
rule code runs again in the post job, which refuses a result it cannot
reproduce ([Security model](security-model.md)).

## Rules Only Move a Result Away From Verified

The rules can keep a proposal, or move it toward `unverified` or `failed`. No
rule turns anything into `verified`
([0009](../decisions/0009-verdict-rules.md)). In practice:

- A `verified` claim needs sufficient evidence for its surface. A `ui`
  criterion needs a photo after the last action and a recording of at least
  one action. Without them it becomes `unverified`.
- A failed `check` beats any model claim. If a tool asserted "this text is
  visible" and it was not, the criterion is `failed`.
- An uncaught page error or a 5xx during the attempt turns a `verified` claim
  into `unverified`.
- A `failed` claim with no valid evidence becomes `unverified` too, so a
  failure must also be shown.

The worst a hostile page can do is turn a pass into `unverified`, which a
person then looks at. It cannot invent a pass. Every criterion records the
rule that fired, so a reviewer can see why.

## The Five Verdicts

A criterion ends `verified`, `failed` or `unverified`. The run as a whole gets
one of five verdicts:

| Verdict | What it tells a reviewer |
|---|---|
| `verified` | Every criterion has evidence it works. Watch the videos for the high-risk ones. |
| `partially_verified` | Nothing failed, but at least one criterion is unproven. Find out why before merging. |
| `failed` | A criterion failed, or a confirmed finding is at or above `gate.fail_on`. Do not merge as is. |
| `not_runnable` | The run could not prove anything. The reason says what to fix. |
| `not_applicable` | The change has nothing to run, such as a docs-only change. |

`not_runnable` always names its reason, such as `no_manifest`, `boot_failed`
or `no_model_credentials`. It is a request for a person, not a pass.

## Assumed Criteria

An [assumed criterion](../reference/glossary.md#assumed-criterion) is one the
pull request did not state. By default it counts toward the verdict like a
stated one, and the report marks it (open question 5 in
[Open questions](../decisions/open-questions.md)). That catches a real bug the
author did not mention. It also means an assumption the author never intended
can fail a run. The fix is to correct the criteria, not to ignore the result.

## Test Audit

The [test audit](../reference/glossary.md#test-audit) asks whether the pull
request's own tests prove the change. It runs `tests.command` in the sandbox
on the head build. The runner keeps the whole output as a transcript, and the
report on its own when it can read one. It reads `go test -json` and JUnit
XML. A failing suite is a `tests` finding at `medium`, but the criteria still
decide the verdict. The finding points at the first failing test the runner
can find in the checkout. When it finds none, the finding points at the
`tests.command` line of the manifest instead.

Next the audit finds the new tests. A Go test is new when the change adds a
line inside its function, so the old tests in a changed file do not count.
In other languages a test is matched by the file the report places it in.
The model then reads the test files and says which criteria each new test
exercises. A criterion with no test is marked untested.

Then comes the [revert check](../reference/glossary.md#revert-check). The
runner builds base source with the head's new and changed test files, and
boots that tree without starting the app. It runs just the new tests there,
with a `-run` pattern for Go or the test files for other runners. A test that
still passes without the change is not testing it. It becomes a `tests`
finding at `medium` with rule `revert-check-pass`, citing the revert run's
report. If the tree does not build, for example because a new helper came
with the change, the check is skipped with a reason and raises nothing.

The model also flags weak tests: no assertions, a mock of the unit under
test, timing waits, only the happy path, only a smoke check, a private
helper called directly, or only a snapshot. Each is a `low` finding at the
test's line. It is unconfirmed, because the model read the source and
nothing ran.

## Why a Failed Criterion With a High Finding Is Failed

Run rules apply in order. Rule V4 says any failed criterion, or any confirmed
finding at or above `gate.fail_on` (default `high`), makes the run `failed`.
That holds even when other criteria are verified.

The product spec's sample report called such a run "partially verified". This
design does not. A partial pass reads as "mostly fine, check the rest", and a
reviewer skimming the summary may merge it. A broken promise or a confirmed
cross-account data leak must block the merge, whatever else passed. The
[open questions](../decisions/open-questions.md) page records this change.

Unconfirmed findings never count here. A probe hit stays at `info` until the
native client replays it and sees the problem again.

## How the Verdict Becomes an Exit Code

The [gate](../reference/glossary.md#gate) maps the verdict to an exit code, a
check conclusion and a commit status. `verified` and `not_applicable` exit 0.
`failed` exits 1 and `not_runnable` exits 2. `partially_verified` exits 1 by
default, because an unproven criterion should not merge unseen;
`gate.partial: pass` makes it 0. Exit code 3 means the tool itself broke and
is never a verdict. [Exit codes](../reference/exit-codes.md) has the full
mapping.
