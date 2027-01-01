---
description: Open the Playwright trace, HAR, video and photos a run recorded, to see exactly what the browser did for each criterion.
---

# Open a Trace

**Goal.** A report says a [criterion](../reference/glossary.md#criterion)
passed or failed, and you want to see what the browser did. At the end you
will have stepped through the attempt's Playwright trace action by action,
read its network log, and found its video and photos.

## Before You Start

- A finished run folder from `fcx verify`, such as
  `.fc/runs/b2ffb04db1f5-e3b0c44298fc1c14/`. See
  [Read a report](read-a-report.md).
- Node.js, to open a trace from the command line. Or a web browser, to
  open it at [trace.playwright.dev](https://trace.playwright.dev/).

## Steps

1. **Find the attempt's folder.** Each attempt at a criterion has its own
   folder under `evidence/`, named by criterion ID and attempt number. A
   criterion usually has one attempt, `a1`. A browser (`ui`) attempt looks
   like this:

    ```text
    evidence/ac-1/a1/
      t02-c1-snapshot.txt
      t03-c1-photo.png
      t04-c1-check.json
      final-photo.png
      video.mp4
      preview.gif
      trace.zip
      network.har.zip
    ```

    | File | What it is |
    |---|---|
    | `tNN-cN-*` | What one tool call recorded. `t03-c1` is the first call in the model's third turn |
    | `*-snapshot.txt` | The page's accessibility tree, as the model read it |
    | `*-photo.png` | A photo the model asked for |
    | `*-check.json` | A check over another item: what was asserted, `pass` or `fail`, and why |
    | `final-photo.png` | The page after the attempt's last action |
    | `video.mp4` | The whole attempt, as H.264 video |
    | `preview.gif` | A short loop of the video, 640 px wide. A `preview.webp` when the GIF is 5 MB or more |
    | `trace.zip` | The Playwright trace |
    | `network.har.zip` | Every request the browser made, as a zipped [HAR](../reference/glossary.md#har) |

    An `api` attempt has no browser, so it has no video or trace. It records
    each request and response as `tNN-cN-http.json` instead. A `cli`
    attempt records a terminal transcript as `tNN-cN-shell.txt`.

    In `report.html`, each criterion's card links these files by evidence
    ID, such as `ev-0004`. `evidence/evidence.json` maps each ID to its
    path.

2. **Watch the video.** `report.html` plays `video.mp4` inline in the
   criterion's card. Any video player opens it too. Photos open in any
   image viewer.

3. **Open the trace from the command line.** Run Playwright's trace viewer
   on the file:

    ```bash
    npx playwright@1.64.1 show-trace .fc/runs/<run id>/evidence/ac-1/a1/trace.zip
    ```

    The trace comes from Playwright 1.64.1. Open it with that version or a
    newer one.

4. **Or open it in your browser.** Go to
   [trace.playwright.dev](https://trace.playwright.dev/) and drop
   `trace.zip` on the page. Playwright's docs say the viewer reads the
   trace in your browser and does not upload it.

5. **Step through the actions.** The timeline lists each action the agent
   took, with a screenshot and a page snapshot before and after it. The
   Network and Console tabs show what happened in between. The trace holds
   no source code, because the runner records it with sources off.

6. **Open the HAR.** `network.har.zip` packs the HAR and its response
   bodies into one file. Unzip it:

    ```bash
    unzip .fc/runs/<run id>/evidence/ac-1/a1/network.har.zip -d har
    ```

    `har/har.har` is the log. Each response body sits beside it in its own
    file, named by the entry's `_file` field. Chrome DevTools can import
    `har.har` in its Network panel, but it shows headers and timings only,
    because it does not read `_file`. To see a body, open its file, or use
    the trace's Network tab.

7. **Expect redacted values.** Text in traces, HARs, logs and transcripts
   is [redacted](../reference/glossary.md#redaction) before the runner
   writes it, so a secret shows as `[REDACTED]`. That includes the test
   users' passwords. Photos, videos and the screenshots inside a trace are
   images, so they are not redacted. The Evidence Index in `report.html`
   gives each file's redaction status.

8. **Treat what you see as untrusted.** The pages came from your branch's
   code, running in the [sandbox](../reference/glossary.md#sandbox). Open
   traces and HARs as you would any file you did not write.

## Run-Wide Evidence

Evidence that belongs to no single criterion sits under its stage:

| Folder | What is in it |
|---|---|
| `evidence/sweep/<page>-<hash>/` | What the [baseline sweep](../reference/glossary.md#baseline-sweep) recorded for one page. `<page>` is the route as a slug and `<hash>` is a short hash of the route. So `/invoices` is `sweep/invoices-<hash>/` and `/` is `sweep/root-<hash>/`. Routes that differ only in punctuation never share a folder. It holds `console.txt`, `failed-requests.json`, `server.log`, `axe.json` or `exchange.json`, when the sweep saw something |
| `evidence/sweep/<page>-<hash>/<viewport>-base.png` | For a page that changed: the base branch's photo. `-head.png` is your branch's, and `-diff.png` marks the changed pixels in red |
| `evidence/test_audit/` | `suite.log` is the output of your tests. `revert-check.log` is the output of the [revert check](../reference/glossary.md#revert-check). Each has a `.xml` or `.ndjson` report beside it when the test runner wrote one |

## Check It Worked

- The trace viewer shows at least one action for a `ui` attempt. A `ui`
  criterion cannot be `verified` without a video or trace that records
  one.
- Only requests to the sandbox app got an answer. The
  [target lock](../reference/glossary.md#target-lock) refuses every other
  origin, so a request elsewhere shows no response.
- If a file is missing, look under "Left out for size" at the foot of the
  Evidence Index. A trace or video over 50 MB is left out, and so is
  anything once the run's evidence passes 500 MB. Both caps are defaults to
  tune. A run that crashed mid-attempt loses that attempt's video, HAR and
  trace, because they are saved only when the attempt ends. The next
  attempt, `a2`, records its own.

## Related

- [Read a report](read-a-report.md)
- [Evidence index](../reference/evidence-index.md)
- [Report format](../reference/report-format.md)
- [Security model](../explanation/security-model.md)
