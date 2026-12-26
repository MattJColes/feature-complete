# exercise-and-evidence Specification

## Purpose

How `fc-runner` drives the app for each criterion, sweeps touched pages, and
records evidence. Every evidence kind in the index is defined here. Decisions:
ADR 0005 (target lock), ADR 0012 (browser and media). Schema:
`schemas/evidence.schema.json`.

## Requirements

### Requirement: The agent gets a fixed tool set locked to the sandbox

Tools SHALL be limited to `browser`, `http`, `shell` and `check`. Each MUST declare its replay class and refuse origins outside `app.base_url` and `app.extra_origins`.
`http` sends one request and records redirects without following them. `shell` runs each command in a fresh container of a named sandbox service.
`browser` has navigation, hover, drag, click, fill, select, press, insert_text, fixture upload, ARIA snapshots and screenshots. `targets` shows the ARIA tree with refs for guidance.

#### Scenario: checking recorded data
- **WHEN** the agent uses `check`
- **THEN** it can assert exchange status and response headers by case-insensitive name
- **AND** it can assert text presence or absence in a body, transcript or page snapshot without reading headers, the page URL or binary files
- **AND** text checks on snapshots with a textbox and code require a scope, either the page or one plain code output which can also be checked for emptiness
- **AND** `inspect` records the live document title or one element property, including textarea `rows` and `placeholder`. Checks distinguish missing attributes from empty values and search only the value. `focused` checks keyboard focus without moving it or reading input. `overflows-y` compares scroll height with client height and returns no value for zero client height.
- **AND** `page_url` compares the browser URL recorded by each snapshot with an exact URL or app path, including query and fragment
- **AND** unsupported evidence or a redacted URL returns a tool error without recording a passing or failing check. Inspecting `text` on an input or textarea requests a fresh snapshot and records no property.
- **AND** UI text checks on JavaScript responses ask for a browser snapshot and record no assertion

#### Scenario: the browser changes the query
- **WHEN** a snapshot records `/?order=name` and the browser then moves to `/?order=price`
- **THEN** checking the snapshot for `/?order=name` passes and checking it for `/?order=price` fails

#### Scenario: the page links out
- **WHEN** the agent clicks a link to `https://example.com`
- **THEN** the browser route handler aborts the request and the tool returns `blocked_origin`

#### Scenario: the app answers with a redirect
- **WHEN** the agent's `http` request gets a 303 to `/login`
- **THEN** the exchange records the 303 and its `Location`, and no request goes to `/login` until the agent sends one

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
start to recording stop. Between criteria the runner SHALL recreate app
containers and volumes, repeat setup and login, and stop on reset failure.

<!-- anchor: exercise-and-evidence.attempt -->

#### Scenario: one criterion writes data
- **WHEN** one criterion creates invoices and the next checks an aggregate
- **THEN** the second criterion starts with the manifest's seed data and none of the first criterion's invoices

#### Scenario: the last turn of a multi-turn attempt
- **WHEN** only two turns remain
- **THEN** the agent is warned to collect the last evidence and the final turn offers only `propose` within the existing limit

#### Scenario: the agent runs out of turns
- **WHEN** an attempt reaches `max_turns` without a proposal
- **THEN** the proposal is `unverified`, the recorded evidence is kept, and the reasoning counts the attempt's calls and errors per tool, total errors, rejected proposals and turns with no tool call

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

#### Scenario: a command names the text it should omit
- **WHEN** a command excludes a word and the word appears only in its arguments
- **THEN** the absence check passes on complete output and ignores the command and recorded exit marker
- **AND** a truncated transcript cannot prove absence

#### Scenario: a 403 check
- **WHEN** the agent calls `GET /api/invoices/export` as an outsider
- **THEN** the exchange item shows status 403 and the `authorization` header as `[REDACTED]`

### Requirement: CLI guidance distinguishes worker completion from submission

fc-runner SHALL tell the agent to check the job ID and completion result in a CLI transcript, compare the effects of duplicate delivery and treat an unexpected wait timeout as unverified.

<!-- anchor: exercise-and-evidence.worker -->

#### Scenario: a job is queued
- **WHEN** a CLI command returns a receipt for the job
- **THEN** the instructions require a completion check for that same job

#### Scenario: duplicate delivery
- **WHEN** the criterion requires one effect from two deliveries
- **THEN** the agent checks the effect against the original job

#### Scenario: the deadline passes
- **WHEN** the worker does not finish within the wait and the criterion does not expect a timeout
- **THEN** the instructions call for an unverified proposal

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
cannot fail the gate. A 5xx the runner cannot check, with no base checkout
or a base that does not boot, SHALL stay a confirmed `high` finding.

<!-- anchor: exercise-and-evidence.pre-existing -->

#### Scenario: a 5xx base gives too
- **WHEN** `GET /api/summary` answers 500 on head and on base
- **THEN** its finding is `low`, unconfirmed, with rule `pre-existing`, and the gate does not fail on it

#### Scenario: a 5xx the change brings
- **WHEN** `GET /api/summary` answers 500 on head and 200 on base
- **THEN** its finding stays a confirmed `high`

#### Scenario: base does not boot
- **WHEN** `GET /api/summary` answers 500 on head and the base build fails its health check
- **THEN** the sweep does not fail, its findings are kept, the 5xx finding stays a confirmed `high`, and a `base_photos_missing` warning says the check was skipped and why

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

### Requirement: A missing base photo skips only its comparison

The runner SHALL skip the visual comparison of each page and viewport it
has no base photo for, because the base build does not boot or cannot show
that page, and SHALL still compare the rest and keep the sweep's findings.
A `base_photos_missing` warning SHALL say how many comparisons it skipped
and why. `visual_changes` SHALL be absent when every comparison was skipped,
and a cancelled run still stops the sweep.

<!-- anchor: exercise-and-evidence.base-photos-missing -->

#### Scenario: base does not boot
- **WHEN** the base build fails its health check and one of three base photos is in the cache
- **THEN** that one is compared, the other two are skipped, and a `base_photos_missing` warning says 2 of 3 comparisons were skipped and why

#### Scenario: no base photo at all
- **WHEN** the base build does not boot and no base photo is in the cache
- **THEN** the sweep does not fail, `visual_changes` is absent, and a `base_photos_missing` warning says every comparison was skipped

#### Scenario: base cannot show one page
- **WHEN** base boots but its visit to `/reports` at `mobile` fails
- **THEN** only that comparison is skipped, and the warning names `GET /reports at mobile`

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

### Requirement: An attempt records the app's outside calls

The runner SHALL write the attempt's redacted gateway calls as a `network`
item with subkind `gateway`. A gateway refusal alone MUST NOT count as an
application runtime error.

<!-- anchor: exercise-and-evidence.gateway -->

#### Scenario: a service handles a refusal
- **WHEN** the app handles a gateway 502 and serves a successful response
- **THEN** the refusal is visible in evidence without failing the attempt under C6

### Requirement: The browser gets faked hosts' answers from the gateway

The browser's route handler SHALL fulfil a request to a host the gateway
fakes with the gateway's answer, and SHALL abort every other origin that is
not the sandbox app, as before. Nothing MUST leave the run network.

#### Scenario: a page loads a payments script
- **WHEN** a page requests `https://js.stripe.com/v3/` and a fake file covers that host
- **THEN** the browser gets the fake's answer and the call is in the gateway's log

#### Scenario: a page calls an unknown host
- **WHEN** a page requests an origin that is neither the app nor a faked host
- **THEN** the request is aborted

<!-- anchor: exercise-and-evidence.browser-fakes -->
