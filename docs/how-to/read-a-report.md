---
description: Read a feature-complete report line by line, from the verdict and criteria table to the evidence, findings, test audit, security and runtime lines.
---

# Read a Report

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal:** you are reviewing a pull request and feature-complete has posted a
report. At the end you will know what each part says, which proof backs it,
and what to open before you approve. This page walks through the sample
report:
[`report.md`](https://github.com/MattJColes/feature-complete/blob/main/examples/report/report.md)
(the posted summary) and
[`report.html`](https://github.com/MattJColes/feature-complete/blob/main/examples/report/report.html)
(the full offline report). Its data is fake.

## Before You Start

- A report: a posted comment, or a run folder from `fcx verify` or a CI
  artifact. The folder holds `report.md`, `report.html` and `evidence/`.
- To view the sample HTML, download it with its `evidence/` folder and open
  it from disk. It loads nothing from the network.

## Steps

1. **Read the heading.** The heading
   `feature-complete: failed (3 of 5 criteria verified)` gives the run's
   [verdict](../reference/glossary.md#verdict) and how many
   [criteria](../reference/glossary.md#criterion) passed. The five
   verdicts are `verified`, `partially_verified`, `failed`, `not_runnable`
   and `not_applicable`. A `not_runnable` report always names its reason.
2. **Scan the criteria table.** Each row is one Given/When/Then criterion,
   its result and the kinds of evidence behind it. Row 2 is
   `failed - check failed`: a tool check found the date filter ignored.
   Row 5 is `unverified (assumed)`. An
   [assumed criterion](../reference/glossary.md#assumed-criterion) is one
   the pull request did not state; it counts like a stated one.
3. **Open the evidence for a criterion.** In `report.html`, each criterion
   card shows the quote it came from, what the model proposed, and the rule
   that decided. Card 5 says the model proposed `verified`, but rule C5 made
   it `unverified`: a `ui` criterion needs a photo and a video or trace.
   Photos and videos play inline; traces and network logs are linked files.
   See [Open a trace](open-a-trace.md).
4. **Read the findings.** The collapsed block lists each
   [finding](../reference/glossary.md#finding) with its severity, category,
   location and the evidence it cites. Here a `high` security finding and a
   failed criterion both make the run `failed`.
5. **Read the tests line.** It reports the
   [test audit](../reference/glossary.md#test-audit). First comes the test
   command and its counts: `npm test --` in the `app` service passed, 3
   passed. Then the
   [revert check](../reference/glossary.md#revert-check), which runs each
   new test without the change. Here 2 of 3 new tests fail without it, as
   they should. `test_export_headers` passes without it, so it does not
   test the change. Last, the line names any criterion no new test covers.
6. **Read the security line.** `Security (baseline): 1 high confirmed`
   names the [security probe](../reference/glossary.md#security-probe) level
   and counts what it confirmed on the changed routes, by severity. Then it
   names the worst hit and its route, here `GET /api/invoices/export`. TODO(phase-3): describe the line when
   the probe is off or at `standard`.
7. **Read the runtime line.** It sums the
   [baseline sweep](../reference/glossary.md#baseline-sweep): pages visited,
   console errors, failed requests, server log errors, accessibility
   violations and visual changes. After the
   criteria, the runner opens each page the change touches, at each
   viewport, and fetches each touched endpoint. Touched means a GET path the
   diff adds or a criterion's route. Paths with parameters are skipped,
   since the sweep never guesses an ID. Each problem is one finding,
   anchored to its route and citing its evidence:

    | Finding | Severity | Evidence |
    | --- | --- | --- |
    | `Console errors on GET /` | `medium` | `log` item, subkind `console` |
    | `GET /api/summary answered 500 while loading GET /` | `high` | `log` item, subkind `failed_requests` |
    | `GET /api/summary answered 500` | `high` | `network` exchange, plus the server log |
    | `Server log errors while loading GET /` | `medium` | `log` item, subkind `server` |
    | `Accessibility: button-name on GET /` | `medium` for critical or serious, else `low` | `metric` item, subkind `axe` |

    A request that answered 4xx is recorded but raises nothing, since a 401
    before sign-in is often expected. Server log lines count when they say
    error, panic, fatal, exception or traceback; that pattern is a default
    to tune. Accessibility checks run axe-core against WCAG 2.2 AA. The
    version is in each `axe.json`.

    The sweep also photographs each touched page at each viewport and
    compares it with the same page on the base branch. A page counts as
    changed when more than 0.5% of its pixels differ, a default to tune.
    Small colour shifts from font smoothing do not count. For each changed
    page, `report.html` shows three photos side by side: base, head, and a
    diff with the changed pixels in red. Base photos are cached per base
    commit, page, viewport and manifest. A second pull request on the same
    base reuses them and does not build base again.

    The model then looks at each changed page's three photos with the
    criteria. A change no criterion explains is a `low` `visual` finding,
    such as `Unexplained visual change on GET / at mobile`, citing the
    diff, base and head photos. The model can clear a change only by naming
    the criterion that explains it, so an intended new button that a
    criterion describes raises nothing.
8. **Read the footer.** It names the model and the rule that set the
   verdict (`Rules v1, rule V4`). It never shows a cost. A hidden `fc-run`
   marker holds the [run key](../reference/glossary.md#run-key). Markers let
   feature-complete find and update its own comment, never lgtmaybe's.
9. **Check the evidence is genuine.** The evidence index in `report.html`
   lists each file's size, SHA-256 and
   [redaction](../reference/glossary.md#redaction) status. To check a
   file, hash it and compare the result with the full SHA-256, shown when
   you hover the short one:

    ```bash
    sha256sum evidence/ac-2/a1/check-export-filter.json
    ```

    The first 16 characters must match the index row for `ev-0006`. On
    macOS, use `shasum -a 256` instead. A file that does not match was
    changed after the run, so do not trust it.

## Check It Worked

- You can say which rule set the verdict and which criterion or finding
  triggered it.
- For each `verified` criterion, you have opened at least one photo, video or
  request log that shows it.
- You know which tests the revert check flagged.

## Related

- [Verdict rules](../reference/verdict-rules.md)
- [Report format](../reference/report-format.md)
- [Evidence index](../reference/evidence-index.md)
- [Exit codes](../reference/exit-codes.md)
- [Evidence and verdicts](../explanation/evidence-and-verdicts.md)
- [Open a trace](open-a-trace.md)
