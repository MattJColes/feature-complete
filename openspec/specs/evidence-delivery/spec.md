# evidence-delivery Specification

## Purpose

How recorded evidence reaches a reader: the offline `report.html`, the
Markdown summary, the stores that host media for inline display, size caps,
redaction and retention. Decision: ADR 0008. Reference:
`docs/reference/report-format.md`.

## Requirements

### Requirement: report.html is one offline file rendered by fcx

`fcx` SHALL render `report.html` from the validated result and evidence index
as one self-contained HTML file with inline CSS and script, a
Content-Security-Policy that allows only `'self'` media, and relative links
into `evidence/`. It MUST load nothing from the network, and MUST escape every
string from the result. In CI only the post job's render is published.

<!-- anchor: evidence-delivery.html -->

#### Scenario: open from disk
- **WHEN** a reviewer unzips the artifact and opens `report.html` with no network
- **THEN** every photo, video and link to a trace or HAR works

#### Scenario: hostile reasoning text
- **WHEN** a criterion's `reasoning` contains `<script>`
- **THEN** it renders as text

### Requirement: The Markdown summary follows a fixed shape

`report.md` SHALL start with `## feature-complete: <verdict> (<n> of <m>
criteria verified)`, then a reason or partial guidance when relevant, the criteria table, inline
evidence if any, tests, security if supplied, runtime,
the warnings, the findings collapsed, where to find `report.html`, the model
and rule IDs, and a hidden `fc-run` marker. It MUST NOT show a cost, and MUST
fit the host's comment limit, dropping the least severe findings first.

<!-- anchor: evidence-delivery.markdown -->

#### Scenario: GitLab's note limit
- **WHEN** the rendered summary would exceed the host's limit
- **THEN** the findings block is cut and ends with a link to the full report

#### Scenario: a run that never booted
- **WHEN** the verdict is `not_runnable` with reason `boot_failed`
- **THEN** the summary names the reason and has no criteria table or findings block

#### Scenario: a security summary
- **WHEN** the result includes a security summary
- **THEN** Markdown, HTML and terminal reports show the route count if known, exclusions and skipped checks with reasons and any route
- **AND** only confirmed findings count as hits
- **AND** level `off` says the probe was disabled instead of reporting hits

#### Scenario: a local run with no probe
- **WHEN** `fcx verify` renders a local result with no security summary
- **THEN** the evidence line names `report.html` in the run folder, not the run's artifact, and there is no security line

#### Scenario: a store with URLs
- **WHEN** the evidence store returns URLs for criterion 2's preview and photo
- **THEN** the inline evidence shows both, each with its alt text, linked only to those URLs

#### Scenario: the artifact store
- **WHEN** a pull request's evidence store is `artifact`
- **THEN** the summary has no inline evidence and no image, and links to the bundle in text

### Requirement: Evidence stores are adapters behind one port

`fcx` SHALL upload media through `SupportsEvidenceUpload` (GitLab uploads) or
an `EvidenceStore` adapter (`branch`, `s3`, `r2`, `gcs`, `azure_blob`), or
skip upload (`artifact`, the default for private GitHub repos). Bucket
objects SHALL be stored at `<prefix>/<256-bit random token>/<sha256>.<ext>`
with no listing allowed, and linked by that capability URL. Signed URLs
MUST NOT be used.

<!-- anchor: evidence-delivery.stores -->

#### Scenario: a private repo with an S3 store and no acknowledgement
- **WHEN** `evidence.store.kind` is `s3` on a private repo without `private_repo_ack: capability_urls`
- **THEN** the post job uploads nothing, falls back to `artifact`, and warns

#### Scenario: the branch store on a private repo
- **WHEN** `kind: branch` is set on a private repo
- **THEN** it is refused, because raw file links there need a token

### Requirement: Size caps drop media, never fail the run

The runner SHALL enforce tunable defaults of 500 MB per bundle and per-file
caps of 50 MB for MP4 and trace, 25 MB for HAR and 5 MB for preview, PNG
and log. It SHALL list over-cap items in `dropped`, name them in an
`evidence_dropped` warning and omit them from comments. The run, tool
calls, `ui` recording, baseline sweep and test audit SHALL continue.
Findings left without evidence are unconfirmed.

<!-- anchor: evidence-delivery.caps -->

#### Scenario: a huge trace
- **WHEN** a trace is 80 MB
- **THEN** it is dropped, listed with its size and cap, the result warns `evidence_dropped` naming it, and the verdict is computed without it

#### Scenario: a huge photo after the last action
- **WHEN** a `ui` attempt's photo after the last action is 6 MB
- **THEN** it is dropped and listed, the attempt keeps the rest of its recording, and the criterion cannot be verified

#### Scenario: a huge test log
- **WHEN** the test suite prints 6 MB and produces no report
- **THEN** its log is dropped, the test audit carries on, and its `suite-failed` finding is unconfirmed

### Requirement: Text evidence is redacted twice

`fc-runner` SHALL redact HAR files, exchanges, logs and transcripts with the
ported redaction patterns and the test users' passwords before indexing.
The post job SHALL run redaction again before upload. An item whose
redaction failed SHALL be marked `failed`, have its file removed from the
evidence folder, raise a `redaction_failed` warning, and never be uploaded.

<!-- anchor: evidence-delivery.redaction -->

#### Scenario: a key in a response body
- **WHEN** a response body holds `AKIA` followed by 16 characters
- **THEN** the stored HAR shows `[REDACTED]` in its place

#### Scenario: a transcript that is not UTF-8
- **WHEN** a shell transcript holds bytes that are not UTF-8
- **THEN** its item is indexed as `failed`, no file is kept at its path, and the result warns `redaction_failed`

### Requirement: Evidence expires

Bucket stores SHALL rely on a lifecycle rule of `evidence.store.ttl_days`
(default 30) that `fcx doctor` checks. The `branch` store SHALL prune run
folders older than the TTL in the same push. Workflow artifacts SHALL use
`retention-days` 14 by default.

#### Scenario: no lifecycle rule
- **WHEN** `fc doctor` finds the bucket has no expiry rule for the prefix
- **THEN** the check fails with the command to add one
