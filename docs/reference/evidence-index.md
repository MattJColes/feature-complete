---
description: The evidence/evidence.json index - every file a run recorded, with its kind, hash, size, redaction status and the criterion it proves.
---

# Evidence Index

Every run writes `evidence/evidence.json` in its run folder, next to
`run-result.json`. It lists every file the run recorded as
[evidence](glossary.md#evidence). Only items listed here count towards a
[verdict](glossary.md#verdict) under the [verdict rules](verdict-rules.md).
The schema is
[`evidence.schema.json`](https://github.com/MattJColes/feature-complete/blob/main/schemas/evidence.schema.json).

You rarely need to read the index by hand. `report.html` shows the same list
with links to each file. Read it when you script against a run, or when you
want to check a file's hash yourself.

## Layout

Evidence for a [criterion](glossary.md#criterion) sits under its ID and
attempt number. Evidence that serves the whole run sits under its stage.

```text
.fc/runs/<run id>/evidence/
  evidence.json
  ac-1/a1/t02-c1-photo.png
  ac-1/a1/t03-c1-snapshot.txt
  ac-1/a1/final-photo.png
  ac-1/a1/video.mp4
  ac-1/a1/preview.gif
  ac-1/a1/trace.zip
  ac-1/a1/network.har.zip
  ac-2/a1/t01-c1-http.json
  ac-2/a1/t02-c1-check.json
  ac-3/a1/t01-c1-shell.txt
  sweep/invoices-1a2b3c4d/console.txt
  sweep/invoices-1a2b3c4d/failed-requests.json
  sweep/invoices-1a2b3c4d/server.log
  sweep/invoices-1a2b3c4d/axe.json
  sweep/invoices-1a2b3c4d/desktop-base.png
  sweep/invoices-1a2b3c4d/desktop-head.png
  sweep/invoices-1a2b3c4d/desktop-diff.png
  test_audit/suite.log
  test_audit/suite.xml
  test_audit/revert-check.log
  test_audit/revert-check.xml
  test_audit/forward-check.log
  test_audit/forward-check.xml
```

A file the agent's tools write is named after the tool call:
`t<turn>-c<call>-<name>`. So `t02-c1-photo.png` is the first call in the
agent's second turn. A file in the sweep folder is named after the page's
path, such as `invoices` for `/invoices`, or `root` for `/`.

## Top-Level Fields

| Field | Meaning |
|---|---|
| `schema_version` | `1.0` |
| `run_key` | The [run key](glossary.md#run-key) this evidence belongs to |
| `created_at` | When the index was written |
| `items` | One entry per file, described below |
| `dropped` | Files left out because they were over a [size cap](report-format.md#size-caps), each with its `path`, `size` and `cap` in bytes. Absent when nothing was dropped |

## Item Fields

Every item has these:

| Field | Meaning |
|---|---|
| `id` | `ev-0001` and up. Results and findings refer to items by ID |
| `kind` | What the file is. See [Kinds](#kinds) |
| `path` | Relative to `evidence/`. Never holds `..`, a leading slash or a backslash |
| `media_type` | Such as `video/mp4`, `image/png`, `application/zip` or `text/plain` |
| `sha256`, `size` | The file's SHA-256 hash and its size in bytes, taken after [redaction](glossary.md#redaction). An item whose redaction failed has no file, so its `sha256` is the hash of zero bytes |
| `stage` | The stage that recorded it: `exercise`, `sweep` or `test_audit` |
| `captured_at` | When the tool recorded it |
| `source` | Who wrote it. Always `tool`: the model cannot add evidence |
| `redaction` | `applied`, `not_needed` or `failed`. See [Redaction](#redaction) |
| `alt` | A one-line description, used as alt text wherever the item is shown |

Some items also have:

| Field | Meaning |
|---|---|
| `criterion_id`, `attempt` | The criterion and attempt it belongs to. Absent for sweep and test audit items |
| `tool` | The tool that wrote it: `browser`, `http`, `shell`, `check`, `sweep` or `tests` |
| `subkind` | A finer type. See [Kinds](#kinds) |
| `viewport` | For a photo, video or preview: the viewport's `name`, `width` and `height`. A photo a tool call took has none |
| `variant` | For a visual comparison photo: `base`, `head` or `diff` |
| `actions` | For a video: how many browser actions the attempt took, such as a click or a fill. For a trace: how many browser calls it records, snapshots and photos included |
| `after_last_action` | For a photo: `true` when it was taken after the attempt's last action |
| `requests_completed` | For a network item: how many requests to the app completed |
| `outcome` | For a check: `pass` or `fail` |
| `preview_of` | For a preview: the ID of the video it shows |

The `<hash>` in a sweep folder name is a short hash of the route, so
routes that differ only in punctuation get separate folders.

## Kinds

| Kind | Subkind | File | What it shows |
|---|---|---|---|
| `video` | | `video.mp4` | The browser during one `ui` attempt |
| `preview` | | `preview.gif`, or `preview.webp` when the GIF is too big | A short loop of the video |
| `photo` | | `final-photo.png`, `*-photo.png` | One screen at one moment. `final-photo.png` is taken after the last action |
| `photo` | `visual_diff` for the diff | `sweep/<page>-<hash>/<viewport>-base.png`, `-head.png`, `-diff.png` | A page that looks different on your branch. The diff marks changed pixels in red |
| `trace` | | `trace.zip` | Every browser action, page snapshot and request. Open it with the [trace viewer](../how-to/open-a-trace.md) |
| `network` | `har` | `network.har.zip` | Every request and response the browser made, as a zipped [HAR](glossary.md#har) |
| `network` | `exchange` | `*-http.json`, `sweep/<page>-<hash>/exchange.json` | One HTTP request and its response |
| `log` | `aria_snapshot` | `*-snapshot.txt` | The page's accessibility tree, as the agent read it |
| `log` | `transcript` | `*-shell.txt`, `test_audit/*.log` | A command, its output and its exit code |
| `log` | `console` | `sweep/<page>-<hash>/console.txt` | Browser console errors while a page loaded |
| `log` | `failed_requests` | `sweep/<page>-<hash>/failed-requests.json` | Requests a page made that failed |
| `log` | `server` | `sweep/<page>-<hash>/server.log` | Error lines the app's server logged while a page loaded |
| `metric` | `axe` | `sweep/<page>-<hash>/axe.json` | Accessibility violations found by axe-core |
| `test_result` | `junit` or `go_test_json` | `test_audit/*.xml`, `test_audit/*.ndjson` | A test report from your test command, for the suite, the [revert check](glossary.md#revert-check) or the [forward check](glossary.md#forward-check) |
| `check` | | `*-check.json` | A pass or fail assertion over another item, such as "the response status is 403" |

A `check` names the item it checks in its `of` field. It records what it
asserted, the outcome and one line of detail per assertion. A failed check
decides a criterion under rule C2 of the [verdict rules](verdict-rules.md).

## How Files Are Written

`fc-runner` writes each file once and never overwrites one the index
lists. After a crash, a stage that had not finished, such as the sweep, runs
again and writes the same paths. It replaces the files the dead process left
there, as nothing indexed them. A text file is
[redacted](glossary.md#redaction) first, then hashed and sized, so `sha256`
is the hash of the file you have. Every write stays inside `evidence/`, so a
link planted in the folder cannot lead a write out of it.

A file over its [size cap](report-format.md#size-caps) is not kept. It is
listed under `dropped` instead, the result warns `evidence_dropped`, and the
run carries on. A drop is recorded the moment it happens, so a run that
resumes after a crash still lists it. A file in `evidence/`
that the index does not list, such as part of a video from an interrupted
attempt, counts for nothing. `fc-runner` removes it before it writes the
index, so it never ships.

Browser recordings are transcoded with `ffmpeg`, which must be on your
`PATH`. `fcx doctor` checks for it. Without ffmpeg, a `ui` attempt has no
`video` or `preview` item, and the result warns `evidence_dropped`.

| Output | Settings |
|---|---|
| `video` | H.264, `yuv420p`, `+faststart`, no audio, so it plays in a browser |
| `preview` | GIF at 10 fps and 640 px wide, with a two-pass palette. A WebP at the same size when the GIF is 5 MB or more. Dropped if both are 5 MB or more, and the video stays |

To check a file by hand, compare its hash with the index:

```bash
sha256sum .fc/runs/<run id>/evidence/ac-1/a1/final-photo.png
```

## Redaction

Every text kind is [redacted](glossary.md#redaction) before it is written:
logs, transcripts, request logs, HTTP exchanges, checks, test reports and
traces. In a zip such as `trace.zip` or `network.har.zip`, every text entry is
redacted. Redaction removes known secret shapes and the manifest's test user
passwords.

| Status | Meaning |
|---|---|
| `applied` | The file was scanned and any secrets replaced |
| `not_needed` | A video, preview or photo. These are not scanned |
| `failed` | The file could not be scanned, for example text that is not UTF-8. It may still hold a secret, so the file is removed from `evidence/` and the result carries a `redaction_failed` warning. The item stays in the index so the gap is visible, but it can never verify a criterion |

Photos and videos show the screen as it was. Seed your app with test data,
not real data, so a photo holds nothing you would not share.
