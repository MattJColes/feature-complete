## Why

An HTTP 200 with the wrong body currently meets the API evidence minimum.
The same gap applies to a recording of the wrong state or a transcript of a
queued job. A reviewer needs the assertion, the observation and the promised
result together. See #273.

## What Changes

- **BREAKING** Use contract 5.0 and rules 3. Both request and result schemas
  currently require rules 2. Old hosts cannot enforce the new minimum.
- Before exercise, record a structured expected observation for each atomic
  Then. Show it for correction. Unsupported expectations stay unverified.
- Reuse the check tool. Replay its assertion on the saved, redacted target in
  shared code. Require the expected observation as well as all existing proof.
  Keep failed checks, disputed checks and runtime errors in their current order.

## Impact

Change the criterion, request, result and evidence schemas, model prompts,
tool records, verdict inputs, artifact validation, examples and reports.
No extra network calls, model judge or extension of the tool budget.
A passing assertion cannot establish that the original requirement was
interpreted correctly. Keep the independent omission review in #272.

Upgrade fcx, fc-runner and the post job together. Export existing reports
first. Finish or resume 4.x runs with their original pair. Start fresh on
5.0 and reject mixed majors before execution or posting. Never rescore a
saved run silently. Roll back the pair and workflow pin together.
