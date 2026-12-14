---
description: Open the Playwright trace and zipped HAR behind a criterion, to replay each browser action and inspect every request the attempt made.
---

# Open a Trace

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal:** a report says a criterion passed or failed, and you want to see
exactly what the browser did. At the end you will have stepped through the
attempt's Playwright trace action by action, and read its network log.

## Before You Start

- A run folder from `fc verify`, or the `fc-result` artifact from CI,
  unzipped. Each attempt's files sit under
  `evidence/<criterion>/<attempt>/`, such as `evidence/ac-1/a1/`.
- Node.js, if you want to open traces from the command line.
- The criterion's evidence IDs, from the report. See
  [Read a report](read-a-report.md).

## Steps

1. **Find the files.** A `ui` attempt records `trace.zip` (the Playwright
   trace) and `network.har.zip` (the [HAR](../reference/glossary.md#har)),
   beside `video.mp4` and the photos. In `report.html`, each
   [criterion](../reference/glossary.md#criterion) card links them by
   evidence ID. An `api` attempt records request and response exchanges
   instead, such as `requests.json`.
2. **Open the trace from the command line.** Run Playwright's trace viewer on
   the file:

    ```bash
    npx playwright show-trace evidence/ac-1/a1/trace.zip
    ```

    The trace was recorded by Playwright driver 1.64.1, the version
    playwright-go pins. Use that version or a later one.
    TODO(task-11): confirm which viewer versions open the runner's traces.

3. **Or open it in the browser.** Go to
   [trace.playwright.dev](https://trace.playwright.dev/) and drop the file
   on the page. Playwright's docs say the viewer loads the trace in your
   browser and does not upload it.
4. **Step through the actions.** The timeline lists each action the agent
   took, with a screenshot and a page snapshot before and after it. The
   network and console tabs show what happened in between. Source code is
   never included, because the runner records with sources off.
5. **Treat what you see as untrusted.** The pages came from pull request
   code. Open traces as you would any untrusted file.
6. **Open the HAR.** `network.har.zip` packs the HAR and its response bodies
   into one file. Unzip it to read the HAR. A viewer that expects bodies
   inside the HAR may show headers and timings only. TODO(task-11): name a
   viewer that reads the zipped HAR with its bodies.
7. **Expect redacted values.** HAR files and bodies are
   [redacted](../reference/glossary.md#redaction) before they leave the
   runner, so secrets show as `[REDACTED]`. The evidence index lists each
   item's redaction status.

## Check It Worked

- The trace viewer shows at least one action for a `ui` attempt. A `ui`
  criterion cannot be `verified` without a trace or video that records one.
- The HAR lists requests to the sandbox origin only. The
  [target lock](../reference/glossary.md#target-lock) refuses every other
  origin.
- If a trace is missing, check the evidence index's `dropped` list. A trace
  over its cap (50 MB, a default to tune) is left out. A trace from an
  interrupted attempt is lost, and the attempt runs again.

## Related

- [Read a report](read-a-report.md)
- [Evidence index](../reference/evidence-index.md)
- [Report format: size caps](../reference/report-format.md#size-caps)
- [ADR 0012: browser automation](../decisions/0012-browser-automation.md)
- [Security model](../explanation/security-model.md)
