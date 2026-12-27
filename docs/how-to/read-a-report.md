---
description: Read what fcx verify prints, report.md and report.html - the verdict, each criterion and its evidence, the findings, the test audit and warnings - and decide what to do next.
---

# Read a Report

**Goal.** You ran `fcx verify` on a branch and want to know what the result
means. At the end you can say which [criteria](../reference/glossary.md#criterion)
were proven, what proves them, why the run got its
[verdict](../reference/glossary.md#verdict), and what to fix before you
push.

## Before You Start

- A finished run. `fcx verify` writes it to `.fc/runs/<run id>/` in your
  repository, or to the folder you gave `--output`. See
  [Verify before you push](verify-before-you-push.md).
- A web browser, to open `report.html`. The page loads nothing from the
  network.

The examples on this page come from a sample run with made-up data.

## Steps

1. **Find the run folder.** The last line `fcx verify` prints names the HTML
   report, such as `Report: .fc/runs/b2ffb04db1f5-e3b0c44298fc1c14/report.html`.
   The folder holds:

    | File | What it is |
    |---|---|
    | `report.html` | The full report, with photos and videos inline. Open this one |
    | `report.md` | A short Markdown summary. Its evidence line names this folder's `report.html` |
    | `run-result.json` | The result as data: verdict, criteria, findings, usage |
    | `evidence/` | Every file the run recorded, listed in `evidence/evidence.json` |
    | `runner.log` | `fc-runner`'s log, for when something went wrong |
    | `change.diff`, `run-request.json` | What the run was asked to check |

2. **Read the headline.** The terminal summary, `report.md` and
   `report.html` all start the same way:

    ```text
    feature-complete: failed (3 of 5 criteria verified)
    ```

    The first word after the colon is the run's verdict. It is one of
    `verified`, `partially_verified`, `failed`, `not_runnable` or
    `not_applicable`. A `not_runnable` or `not_applicable` run adds a
    `Reason:` line under it. The section
    [What to do about each verdict](#what-to-do-about-each-verdict) says how
    to act on each one.

3. **Read the criteria.** Each criterion is one Given/When/Then statement
   that fcx drew from your commit messages and diff. The terminal shows
   them like this:

    ```text
    Criteria
      1  verified    A CSV of every invoice they can see downloads (stated)
      2  failed      The CSV holds only March 2026 invoices (stated) - check failed
      3  verified    Invoices from every account are returned (stated)
      4  unverified  The response is 403 (stated) - model unverified
      5  verified    An empty state reads 'No invoices yet' (assumed)
    ```

    Each row is a number, a status and the criterion's Then clause. The
    status is `verified`, `failed` or `unverified`. A `(stated)` criterion
    quotes the pull request or a commit. An
    [assumed criterion](../reference/glossary.md#assumed-criterion) comes
    from the diff or a review lead. Both count. Check that each assumption
    follows from your change. The words after the dash are the reason code:

    | Reason code | Status | What it means |
    |---|---|---|
    | (none) | `verified` | The evidence the criterion needs was recorded, and the model proposed `verified` |
    | `check failed` | `failed` | A check the run recorded failed. Open it to see what was expected |
    | `model failed` | `failed` | The model saw the Then clause not hold, and evidence backs it |
    | `no evidence` | `unverified` | The attempt did not record the kinds of evidence this criterion needs |
    | `runtime errors` | `unverified` | The page threw an uncaught error, or the app answered 5xx, during the attempt |
    | `check disputed` | `unverified` | The model proposed `verified`, but one of its own checks failed |
    | `model unverified` | `unverified` | The model could not tell, or the attempt ran out of turns, time or money |
    | `not attempted` | `unverified` | The run never tried it, for example because the budget ran out |

    `report.md` shows the same rows as a table, with the kinds of
    evidence behind each one, such as `video, photo, trace, request log`.

4. **Open the evidence in `report.html`.** Each criterion is a card. Click
   it, or press Enter on it, to open its detail:

    - the words from your commit messages it came from;
    - what the model proposed, and its reasoning;
    - for an `unverified` criterion, why the rules did not accept it, such
      as "a ui criterion needs a photo after the last action and a video or
      trace with at least one action";
    - its photos and videos, which play inline;
    - a table of its other evidence, such as checks, request logs and
      traces, with links to the files.

    The card's corner shows the rule that decided it, such as `C2 ·
    check_failed`. The [verdict rules](../reference/verdict-rules.md) list
    every rule. To step through a browser attempt, see
    [Open a trace](open-a-trace.md).

5. **Read the findings.** A
   [finding](../reference/glossary.md#finding) is a problem the run saw
   outside the criteria. They are sorted worst first:

    ```text
    Findings
      MEDIUM  accessibility  Accessibility: button-name on GET /invoices
                             GET /invoices
      LOW     tests          answers the export request only checks that the code ran (unconfirmed)
                             tests/export.test.ts:34
    ```

    Each finding has a severity (`critical`, `high`, `medium`, `low` or
    `info`), a category and where it points: a file and line, a route, or
    both. The categories you will see are:

    - `runtime`: a console error, a failed request, a 5xx answer or a
      server log error from the [baseline sweep](../reference/glossary.md#baseline-sweep);
    - `accessibility`: an axe-core violation on a page the sweep visited;
    - `visual`: a visual change on a page that no criterion explains;
    - `tests`: a problem the test audit found, such as a test that passes
      without your change.

    A finding marked `(unconfirmed)` is a possible problem the run could
    not prove. It never fails the run. A finding whose evidence was over its
    [size cap](../reference/report-format.md#size-caps) is unconfirmed too,
    and its text says the evidence was left out. A confirmed finding at `high` or above fails the
    run, even when every criterion is verified. The manifest's
    `gate.fail_on` sets that level. In `report.html` each finding links to
    the evidence it cites.

    When you see **Suggested fix**, open the cited evidence first. A test
    that passes on both versions may need a different input or assertion.
    Check the advice against the requirement. It cannot edit your files or
    change the verdict.

6. **Read the Tests line.** It reports the
   [test audit](../reference/glossary.md#test-audit):

    ```text
    Tests     docker compose -f compose.fc.yml exec -T app npm test -- passed: 9 passed, 0 failed, 0 skipped. 3 of 3 new tests fail without the change. Mutation check on the changed lines: mutants 5/6 killed (1 by timing out), 1 survived. No new test covers criterion 3, criterion 4, criterion 5.
    ```

    It reads in up to six parts:

    - Your manifest's `tests.command`, run in the
      [sandbox](../reference/glossary.md#sandbox) on your branch, and its
      counts.
    - The [revert check](../reference/glossary.md#revert-check). It runs
      your new and changed tests against the base branch's code. A test
      that still passes there does not test your change.
    - The tests that passed without the change, by file and name. This
      sample has none, so the part is missing.
    - The [forward check](../reference/glossary.md#forward-check), when
      your change edited or deleted tests. It runs their base versions
      against your code, and names any test edited to pass and any deleted
      test that now fails. This sample only adds tests, so the part is
      missing.
    - The [mutation check](../reference/glossary.md#mutation-check), when
      it ran. It makes small changes to the lines your change adds, such
      as `>=` for `>`, and runs the tests mapped to the criteria against
      each one. A mutant is killed when a test fails. One that survives is
      a `medium` finding that shows the change, because no selected test
      notices that line changing. A mutant whose tests time out counts as
      killed. If the budget stopped the check, the line says so and counts
      the mutants that did not run. A language the check could not run is
      named after `Not checked:`.
    - The criteria that no new test covers.

    `not run.` means the manifest has no `tests.command`, the budget ran
    out first, or the run stopped before it. `The revert check did not
    run:`, `The forward check did not run:` and `The mutation check did not
    run:` give the reason each was skipped. By default the mutation check
    runs only when lgtmaybe rated the change high or critical
    ([Relation to lgtmaybe](../explanation/relation-to-lgtmaybe.md#lgtmaybes-risk-rating)).

7. **Read the Runtime line.** It counts what the baseline sweep saw:

    ```text
    Runtime   3 pages, 0 console errors, 0 failed requests, 0 server log errors, 1 axe violation, 1 visual change.
    ```

    Before it tries the criteria, the run fetches each GET route your
    change touches. That means each criterion's route and each quoted path
    on a line your diff adds. It skips paths with parameters, since it never
    guesses an ID. It opens each HTML page at each viewport, runs axe-core
    and photographs it. Then it compares each photo with the same page on
    the base branch. A page counts as changed when more than 0.5% of its pixels
    differ, a default to tune. `report.html` shows each changed page as
    three photos: base, head, and a diff with the changed pixels in red.

    `no sweep.` means the sweep did not run, usually because the run
    stopped before it.

8. **Check what the [security probe](../reference/glossary.md#security-probe) covered.**
   The current runner only counts responses with redaction matches.
   Read `probe_tool_missing` below. Zero matches cannot establish that the app is secure.
   If a result supplies a Security line, read the route count and the list of
   excluded paths. Each skipped check gives a reason and, where known, a
   route. A check that did not run tells you nothing about that route.
   Only confirmed findings count as hits. With the probe off, the line
   says `Probe disabled.` If the result has no security summary, the report
   omits the line.

9. **Read the warnings.** A warning does not change the verdict. It tells
   you the run had less to go on than it should. Each one starts with its
   code:

    | Code | What to do |
    |---|---|
    | `feature_map_missing` | Write a [Feature Map](../reference/glossary.md#feature-map) so the run knows your routes and roles. See [Write a Feature Map](write-a-feature-map.md) |
    | `feature_map_invalid` | Fix the Feature Map entry it names |
    | `probe_tool_missing` | Read the counts. For example, `Responses checked: 2. Redaction matches: 1.` means one of two responses contained text to hide. The security probe did not run. [Check which paths count](write-a-manifest.md#configure-the-redaction-count) |
    | `config_changed` | Your branch edits the manifest or Feature Map, and the run used the base branch's copy. Add `--use-head-manifest` to try your edit |
    | `budget_exhausted` | The run hit a limit and skipped the criteria it names. See [Set a budget](set-a-budget.md) |
    | `criterion_dropped` | Check the warning for a disabled surface or missing support for a criterion. Name the expected behaviour in the pull request |
    | `intent_schema_failed` | The model returned an invalid intent reply twice. Check the model and retry verification |
    | `infra_not_verified` | The listed infrastructure files got no criteria, because the sandbox cannot deploy them |
    | `interrupted_tool` | A crash cut off a tool call that is not safe to repeat, so it was not run again |
    | `evidence_dropped` | The files it names were over their size cap, so they were left out. See [Evidence was left out](troubleshoot-a-run.md#evidence-was-left-out) |
    | `redaction_failed` | The items it names could not be scanned for secrets, so their files were removed. See [Evidence was left out](troubleshoot-a-run.md#evidence-was-left-out) |

10. **Read the last lines.** The terminal ends with the model, the rule
    that set the verdict and the exit code:

    ```text
    Model claude-sonnet-5-5. Rules v2, rule V4. Exit 1.
    ```

    `V4` means a criterion failed or a confirmed finding reached
    `gate.fail_on`. No report shows a cost. To see model usage, read the
    `usage` block in `run-result.json`. `report.md` ends with a hidden
    `fc-run` comment that holds the [run key](../reference/glossary.md#run-key).

11. **Check the evidence was not changed.** The Evidence Index at the
    bottom of `report.html` lists every file with its kind, size, SHA-256
    and [redaction](../reference/glossary.md#redaction) status. Hover the
    short hash to see the full one. An item marked `failed` has no link:
    its file was removed. For the rest, hash the file and compare:

    ```bash
    sha256sum .fc/runs/<run id>/evidence/ac-2/a1/final-photo.png
    ```

    On macOS, use `shasum -a 256` instead. A file whose hash does not match
    was changed after the run, so do not trust it.

## What to Do About Each Verdict

| Verdict | Exit code | What it means | What to do |
|---|---|---|---|
| `verified` | 0 | Every criterion is verified, and no confirmed finding reached `gate.fail_on` | Open at least one photo, video or request log per criterion. Check the criteria say what you meant |
| `partially_verified` | 1 (0 with `gate.partial: pass`) | Nothing failed, but at least one criterion is `unverified` | Read each unverified criterion's reason code. Add the missing route or role to the Feature Map, fix the runtime errors, or raise the budget, then run again |
| `failed` | 1 | A criterion failed, or a confirmed finding is at or above `gate.fail_on` (default `high`) | Open the failed check or the video. Fix the code, commit, and run again |
| `not_runnable` | 2 | The run could not prove anything. `Reason:` says why | Fix the cause. See [Troubleshoot a run](troubleshoot-a-run.md) |
| `not_applicable` | 0 | The change has nothing to run: `docs_only`, `config_only`, `infra_only` or `library_internal` | Nothing. The run spent no time on the sandbox |

A new commit gets a new run key and a new run folder. If you run
`fcx verify` again on the same commit, fcx prints
`reusing the finished run in .fc/runs/<run id>; delete that folder to run again`
and shows the old result. Delete the folder to run it again. A
`not_runnable` run is the exception: fcx runs it again from scratch.

## Re-Render a Report

`fcx report` rebuilds `report.md` and `report.html` from a run folder,
without running anything. Use it to print another format, or after you
upgrade fcx:

```bash
fcx report .fc/runs/<run id> --format markdown
```

It checks `run-result.json` and `evidence/evidence.json` against their
schemas, and that both belong to the same run. Then it rewrites both
reports and prints the format you chose:

- `human`, the default: the terminal summary shown on this page.
- `markdown`: `report.md`.
- `json`: `run-result.json`.
- `agent`: one line per criterion and per finding, with the paths of their
  evidence, for a coding agent to act on.

`fcx verify` takes the same `--format` flag. Both exit with the same code
as the run.

## Write Findings as SARIF

Add `--sarif <path>` to `fcx verify` or `fcx report` to write the findings
as a [SARIF](../reference/glossary.md#sarif) 2.1.0 file as well:

```bash
fcx report .fc/runs/<run id> --sarif findings.sarif
```

Each finding becomes one result. A confirmed `critical` or `high` finding is
an `error`, `medium` is a `warning`, and everything else is a `note`. An
unconfirmed finding is always a `note`. Failed criteria are not in the
file, because they do not point at a line of code. A `not_runnable` run
writes a file that marks the run as unsuccessful and names the reason.

## Check It Worked

- You can name the rule that set the verdict, and the criterion or finding
  that triggered it.
- For each `verified` criterion, you have opened a photo, video or request
  log that shows it.
- You know which tests, if any, pass without your change.

## Outside Calls

Match the evidence ID beside each host to its network log. Check any
[fake file](fake-outside-calls.md) the change added or edited. Its answer
may explain why the check passed.

## Related

- [Open a trace](open-a-trace.md)
- [Troubleshoot a run](troubleshoot-a-run.md)
- [Verdict rules](../reference/verdict-rules.md)
- [Report format](../reference/report-format.md)
- [Evidence index](../reference/evidence-index.md)
- [Exit codes](../reference/exit-codes.md)
- [Evidence and verdicts](../explanation/evidence-and-verdicts.md)

## On a GitHub Pull Request

Read the `feature-complete` check and the summary comment. Follow the
report link to the post job. Download `fc-report`, unpack it and open
`report.html` next to its evidence folder. Repeat runs update the summary
in place. A new commit gets a new check.
