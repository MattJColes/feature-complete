---
description: The evidence/evidence.json index - every recorded file with its kind, hash, size, redaction status and the criterion it proves.
---

# Evidence Index

Every run writes `evidence/evidence.json` next to `run-result.json`. It lists
every file the run recorded. Only items listed here count toward a
[verdict](glossary.md#verdict) under the [verdict rules](verdict-rules.md).
The post job checks every listed file before it trusts it. The schema is
[`evidence.schema.json`](https://github.com/MattJColes/feature-complete/blob/main/schemas/evidence.schema.json).

## Layout

Evidence for a [criterion](glossary.md#criterion) sits under its ID and
attempt. Run-wide evidence sits under its stage.

```text
evidence/
  evidence.json
  ac-1/a1/video.mp4
  ac-1/a1/preview.gif
  ac-1/a1/after-export.png
  ac-1/a1/trace.zip
  ac-1/a1/network.har.zip
  ac-2/a1/check-export-filter.json
  sweep/invoices-desktop-base.png
  sweep/invoices-desktop-head.png
  sweep/axe-invoices.json
  test_audit/revert-check.json
  probe/idor-export.json
```

This is part of the
[sample report's evidence](https://github.com/MattJColes/feature-complete/tree/main/examples/report/evidence).

## Top-Level Fields

| Field | Meaning |
|---|---|
| `schema_version` | `1.0` |
| `run_key` | The [run key](glossary.md#run-key) this evidence belongs to |
| `created_at` | When the index was written |
| `items` | One entry per file, described below |
| `dropped` | Files left out because they were over a [size cap](report-format.md#size-caps), each with its path, size and cap |

## Item Fields

Every item has these:

| Field | Meaning |
|---|---|
| `id` | `ev-0001` and up. Reports and findings refer to items by ID |
| `kind` | What the file is (see the next table) |
| `path` | Relative to `evidence/`. No `..`, no leading slash, no backslash |
| `media_type` | Such as `video/mp4`, `image/png` or `application/zip` |
| `sha256`, `size` | The file's hash and size in bytes. The post job checks both |
| `stage` | `intent`, `boot`, `exercise`, `sweep`, `test_audit` or `probe` |
| `captured_at` | When the tool recorded it |
| `source` | `tool` or `model`. Only `tool` items can verify a criterion |
| `redaction` | `applied`, `not_needed` or `failed` |
| `alt` | Alt text, shown wherever the item is shown |

Some items also have:

| Field | Meaning |
|---|---|
| `criterion_id`, `attempt` | The criterion and attempt it belongs to. Absent for run-wide items |
| `tool` | The tool that wrote it, such as `browser.video` |
| `subkind` | A finer type, such as `transcript`, `console`, `server`, `har`, `axe`, `visual_diff` or `junit` |
| `viewport` | The viewport name, width and height |
| `variant` | For visual comparison: `base`, `head` or `diff` |
| `actions` | For a video or trace: how many user actions it records |
| `after_last_action` | For a photo: taken after the attempt's last action |
| `requests_completed` | For a network item: completed requests to the sandbox origin |
| `outcome` | For a check: `pass` or `fail`. Required on a check |
| `preview_of` | For a preview: the video it shows |
| `duration_ms` | For a video or trace |

## Kinds

| Kind | File | What it shows |
|---|---|---|
| `video` | MP4 (H.264) | The browser during one attempt |
| `preview` | GIF, or WebP when the GIF is too big | A short loop of a video for inline display |
| `photo` | PNG | One screen at one moment and viewport |
| `trace` | Playwright `trace.zip` | Every action, DOM snapshot and request. Open it with the [trace viewer](../how-to/open-a-trace.md) |
| `network` | Zipped HAR, or request JSON | HTTP requests and responses |
| `log` | Text or NDJSON | Console output, server logs, or a shell transcript |
| `test_result` | JUnit XML or JSON | Test runs, including the [revert check](glossary.md#revert-check) |
| `metric` | CSV or JSON | Timings and counts |
| `check` | JSON | A tool's pass or fail assertion, such as "the export honours the date filter" |

## How Files Are Written

`fc-runner` writes each file once and never overwrites it. A text kind is
[redacted](glossary.md#redaction) first, then the file is hashed and sized,
so `sha256` is the hash of what ships. A file over its
[size cap](report-format.md#size-caps) is deleted and listed under
`dropped`. Every file operation is confined to the `evidence/` folder, so a
symlink cannot lead a write out of it. When the run ends, any file the index
does not list, such as a half-written video from an interrupted attempt, is
removed. Nothing unindexed ships.

Browser recordings arrive as WebM and are transcoded with ffmpeg:

| Output | Settings |
|---|---|
| `video` | H.264, `yuv420p`, `+faststart`, no audio, so it plays inline on GitHub and GitLab |
| `preview` | GIF at 10 fps and 640 px wide with a two-pass palette. A WebP at the same size when the GIF is 5 MB or more |

`fc-runner` needs `ffmpeg` on its `PATH`. The runner image has it.

## Redaction

HAR files, logs, transcripts and response bodies pass through
[redaction](glossary.md#redaction) before they leave `fc-runner`, and again in
the post job before upload. `not_needed` is for formats that cannot hold text
secrets, such as a PNG of a page with seeded data. An item whose redaction
`failed` stays in the index so the gap is visible, but it can never verify a
criterion.
