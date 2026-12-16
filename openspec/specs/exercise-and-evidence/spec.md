# exercise-and-evidence Specification

## Purpose

How `fc-runner` drives the app for each criterion, sweeps touched pages, and
records evidence. Every evidence kind in the index is defined here. Decisions:
ADR 0005 (target lock), ADR 0012 (browser and media). Schema:
`schemas/evidence.schema.json`.

## Requirements

### Requirement: The agent gets a fixed tool set locked to the sandbox

The exercise loop SHALL offer only these tools: `browser` (navigate, click,
fill, select, press, upload a fixture, read ARIA snapshot, screenshot),
`http` (one request to an allowed origin), `shell` (a command in a fresh
container of a named sandbox service, never in a running one) and `check` (assert a condition over recorded data). Each
tool MUST refuse any origin other than `app.base_url` and
`app.extra_origins`, and each tool SHALL declare its replay class. `check`
SHALL assert an exchange's status and response headers, matched by name in
any case, and text that a body, transcript or page snapshot contains or
lacks. Its text conditions SHALL NOT read headers.

#### Scenario: the page links out
- **WHEN** the agent clicks a link to `https://example.com`
- **THEN** the browser route handler aborts the request and the tool returns `blocked_origin`

#### Scenario: the page opens a WebSocket out
- **WHEN** a page from the app opens a WebSocket to `wss://example.com`
- **THEN** the WebSocket route closes it, the action returns `blocked_origin`, and a WebSocket to the app's own origin still connects

#### Scenario: the agent runs the app's command line
- **WHEN** the agent runs `/invoices seed` with the shell tool twice
- **THEN** each command runs in its own new container of the named service, made from the frozen compose model and removed when it exits, and neither runs inside the app's running container

#### Scenario: the agent checks a response header
- **WHEN** the agent checks that the `Content-Type` header of an exchange answered with `content-type: text/csv` contains `text/csv`
- **THEN** the check passes, and a `contains` of `Content-Type: text/csv` on the same exchange fails, because it reads the body

### Requirement: Each criterion runs as its own attempt

For each criterion, the runner SHALL start a fresh browser context logged in
as the criterion's role, with video, HAR and tracing on, run the agent loop
until it proposes `verified`, `failed` or `unverified` or reaches
`budget.max_turns`, then stop recording. The attempt's window is from context
start to recording stop.

<!-- anchor: exercise-and-evidence.attempt -->

#### Scenario: the agent runs out of turns
- **WHEN** an attempt reaches `max_turns` without a proposal
- **THEN** the proposal is `unverified`, the recorded evidence is kept, and the reasoning counts the attempt's calls per tool, tool errors, rejected proposals and turns with no tool call

#### Scenario: the runner is killed mid-attempt
- **WHEN** the runner dies before the attempt's context closes
- **THEN** that attempt's video, HAR and trace are treated as lost, any file no finished step recorded is removed, and the attempt is run again

### Requirement: UI evidence is a photo after the last action and a recording

A `ui` attempt SHALL record a `video` (MP4, H.264, `yuv420p`, `+faststart`)
when ffmpeg is present, a `preview` (GIF at 10 fps and 640 px
wide, under 5 MB, else WebP), a Playwright `trace` with its action count, and
a `photo` (PNG) taken after the last action. A `network` HAR, saved as a
`.zip` with its bodies, SHALL record the attempt's requests with bodies
redacted. Traces SHALL NOT include `fc-runner`'s source.

<!-- anchor: exercise-and-evidence.ui-evidence -->

#### Scenario: a long video
- **WHEN** the GIF preview of an attempt would be 7 MB
- **THEN** a WebP preview is written instead, and if that is still over 5 MB the preview is dropped and listed in `dropped`

#### Scenario: no ffmpeg
- **WHEN** a `ui` attempt ends on a machine without ffmpeg
- **THEN** it keeps the photo, trace and HAR with no `video` or `preview`, and the result warns `evidence_dropped` naming the criterion

### Requirement: API and CLI evidence is the exchange or the transcript

An `api` attempt SHALL record each request and response as a `network` item
(`subkind: exchange`) with headers redacted and bodies capped. A `cli`
attempt SHALL record a `log` item (`subkind: transcript`) with the command,
stdout, stderr and exit code.

<!-- anchor: exercise-and-evidence.exchange -->

#### Scenario: a 403 check
- **WHEN** the agent calls `GET /api/invoices/export` as an outsider
- **THEN** the exchange item shows status 403 and the `authorization` header as `[REDACTED]`

### Requirement: The baseline sweep checks every touched page

After the criteria, the runner SHALL visit each page and endpoint the change
touches (the GET paths the diff adds and the criteria's routes), each page
at each manifest viewport, and record console errors, failed requests (4xx
and 5xx from the sandbox origin), server log errors, and axe-core
violations, each as a `log` or `metric` item. Sweep findings SHALL anchor to
a route. A 5xx is a finding; a 4xx is evidence only.

<!-- anchor: exercise-and-evidence.sweep -->

#### Scenario: a new console error
- **WHEN** `/invoices` logs an uncaught `TypeError` on head
- **THEN** a `runtime` finding anchored to `GET /invoices` cites the console log item

#### Scenario: an expected 401
- **WHEN** a page asks `/api/me` before sign-in and gets 401
- **THEN** the failed request is recorded and no finding is raised

### Requirement: A 5xx the base build also gives is pre-existing

With a base checkout, the runner SHALL ask the base build for each route
and page request that answered 5xx in the sweep, and a 5xx base also gives
SHALL stay a finding at `low`, unconfirmed, with rule `pre-existing`, so it
cannot fail the gate. Without a base checkout, a 5xx stays a confirmed
`high` finding.

<!-- anchor: exercise-and-evidence.pre-existing -->

#### Scenario: a 5xx base gives too
- **WHEN** `GET /api/summary` answers 500 on head and on base
- **THEN** its finding is `low`, unconfirmed, with rule `pre-existing`, and the gate does not fail on it

#### Scenario: a 5xx the change brings
- **WHEN** `GET /api/summary` answers 500 on head and 200 on base
- **THEN** its finding stays a confirmed `high`

### Requirement: Visual comparison photographs base and head

For each touched page and viewport the runner SHALL photograph the base
build and the head build with the same seed and role, and record a `diff`
photo when they differ beyond a pixel threshold (default 0.5%, a default to
tune). The model SHALL judge each diff against the criteria, and an
unexplained change SHALL be a `visual` finding at `low`. The model SHALL
clear a change only by naming a criterion of the run.

<!-- anchor: exercise-and-evidence.visual -->

#### Scenario: an intended new button
- **WHEN** head adds an `Export CSV` button that a criterion describes
- **THEN** the diff is recorded and no finding is raised

### Requirement: Every evidence item is indexed with its hash

Each evidence file SHALL be written once, then hashed, sized and appended to
`evidence.json` with its kind, stage, criterion, capture time, `source: tool`
and alt text. Nothing the model writes SHALL be marked `source: tool`. After
a crash, a step that never recorded runs again and may replace the files a
dead process left that nothing indexed; an indexed file is never replaced.

<!-- anchor: exercise-and-evidence.indexed -->

#### Scenario: the model writes a note
- **WHEN** the agent saves a summary note
- **THEN** it is indexed with `source: model` and cannot verify a criterion

#### Scenario: a sweep cut off by a crash
- **WHEN** the runner dies part-way through the sweep and the run resumes
- **THEN** the sweep runs again, replaces the files it left at the same paths, and keeps every indexed item as it was
