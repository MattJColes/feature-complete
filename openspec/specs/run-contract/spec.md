# run-contract Specification

## Purpose

The versioned JSON contract between `fcx` and `fc-runner`: one request file
in, an NDJSON event stream out, one result file and an evidence folder at the
end. The schemas in `schemas/` are the source of truth; this spec states the
rules around them. Decision: ADR 0001.

## Requirements

### Requirement: fcx writes one request and starts the runner

`fcx` SHALL write `run-request.json` valid against
`schemas/run-request.schema.json` into the run directory and start
`fc-runner run --request <path>`. The request MUST NOT contain a code host
token or store credential; model credentials travel only as environment.

<!-- anchor: run-contract.launch -->

#### Scenario: a request is written
- **WHEN** `fcx verify` starts a run
- **THEN** the run directory holds a schema-valid `run-request.json` with `rules_version` 3

#### Scenario: a selective request without prior evidence
- **WHEN** a request includes `rerun` without verified prior evidence
- **THEN** the runner refuses it before model selection, events or result writes and never falls back to a full run

#### Scenario: a token in the environment
- **WHEN** `GITHUB_TOKEN` is set in `fcx`'s environment
- **THEN** `fc-runner`'s environment does not contain it

### Requirement: The runner streams NDJSON events on stdout

`fc-runner` SHALL write one JSON object per line on stdout, each valid against
`schemas/run-event.schema.json`, with a `seq` that increases by one. Logs MUST
go to stderr, never stdout. Events are progress only; `fcx` SHALL NOT derive
the verdict from them.

#### Scenario: a stray log line
- **WHEN** a dependency prints to stdout
- **THEN** the runner's stdout writer has already redirected it to stderr and the stream stays parseable

#### Scenario: criteria arrive early
- **WHEN** the intent stage finishes
- **THEN** a `criteria_proposed` event is written before any exercise event

### Requirement: The runner writes one result and an evidence index

Unless it crashes, `fc-runner` SHALL write `run-result.json` and
`evidence/evidence.json` valid against `run-result.schema.json` and
`evidence.schema.json` respectively, then exit 0. Non-zero exit signals
runner failure. Without a result, `fcx` SHALL report `not_runnable` with
reason `sandbox_unavailable` except for resumable interruptions.

<!-- anchor: run-contract.result -->

#### Scenario: a resumable interruption
- **WHEN** an interruption makes `fcx` stop the runner or the runner crashes after its run starts
- **THEN** `fcx` MUST NOT write a result and SHALL exit 3 saying the next run resumes it

#### Scenario: the app never boots
- **WHEN** the health check times out
- **THEN** the runner writes a result with verdict `not_runnable`, reason `boot_failed`, and exits 0

#### Scenario: a setup command fails
- **WHEN** `setup[1]` exits non-zero after the app started
- **THEN** the runner writes a `not_runnable` result with reason `boot_failed`, names `setup[1]` on stderr, and exits 0

#### Scenario: no model credentials
- **WHEN** the request's model provider has no credentials in the runner's environment
- **THEN** the runner boots nothing, writes a `not_runnable` result with reason `no_model_credentials`, names the variable to set on stderr, and exits 0

#### Scenario: the provider rejects the key
- **WHEN** the first model call answers HTTP 401 or 403, as it does for a wrong or expired key
- **THEN** the runner boots nothing, writes a `not_runnable` result with reason `no_model_credentials`, names the variable to check on stderr, and exits 0

#### Scenario: the developer presses Ctrl-C
- **WHEN** one Ctrl-C stops `fc-runner` before it writes a result
- **THEN** `fcx` writes no result, exits 3 saying the run was interrupted, and the next `fcx verify` resumes the run

### Requirement: A crashed runner leaves its run to resume

`fc-runner` SHALL exit 3 when it reports its own failure, including a run
past its recovery limit. Any other non-zero exit, or death by a signal, after
`run_started` SHALL be a crash: its durable state holds what finished, so
`fcx` MUST NOT write a result, and SHALL exit 3 naming the crash, the runner
log and that the next run resumes it. The recovery limit SHALL end a run that
keeps crashing `not_runnable`.

<!-- anchor: run-contract.crash -->

#### Scenario: the runner panics mid-run
- **WHEN** `fc-runner` panics after `run_started` and before it writes a result
- **THEN** `fcx` writes no result and exits 3, and the next `fcx verify` resumes the run and shows `resumed after a crash (recovery 1)`

#### Scenario: a crash loop
- **WHEN** the run has crashed on each of its 5 recoveries and is started again
- **THEN** `fc-runner` exits 3 saying the run crashed too often, and `fcx` writes `not_runnable` with reason `sandbox_unavailable`

### Requirement: A stopped runner removes its sandboxes before it exits

A SIGTERM or SIGINT to `fc-runner` SHALL NOT make it exit until every
sandbox the run booted is removed: its containers, any labelled helper among
them, its volumes, images, builder, proxy and networks. The wait SHALL have
its own bound, a default to tune, that keeps the runner inside the two
minutes `fcx` waits after a SIGTERM. Once the wait begins, the runner MUST
NOT boot another sandbox.

<!-- anchor: run-contract.stop-cleanup -->

#### Scenario: Ctrl-C while the app boots
- **WHEN** `fcx` sends `fc-runner` SIGTERM while the app's services run and its health check waits
- **THEN** once `fc-runner` exits, no network or container labelled with that run's sandbox project is left

#### Scenario: a removal that hangs
- **WHEN** a sandbox's removal is still running when the bound passes
- **THEN** `fc-runner` exits anyway and names on stderr how many sandboxes were still closing

### Requirement: Contract versions are checked on both sides

`contract_version` SHALL be `MAJOR.MINOR`. A new optional field bumps MINOR;
any other change bumps MAJOR. Each side MUST refuse input with a different
MAJOR and MUST ignore unknown fields only within the same MAJOR.

<!-- anchor: run-contract.versions -->

#### Scenario: an older fcx reads a newer minor
- **WHEN** `fcx` 1.2 reads a result with `contract_version` 1.4
- **THEN** it accepts the result

#### Scenario: a major mismatch
- **WHEN** `fcx` 4.0 reads a result with `contract_version` 3.0
- **THEN** it refuses it and names both versions

### Requirement: Paths in the contract stay inside the run directory

Every evidence path in a result or evidence index SHALL be relative and resolve
inside the run directory's `evidence/` folder. `fcx` MUST refuse a result
with an absolute path, a `..` segment or a symlink that leaves `evidence/`.

<!-- anchor: run-contract.paths -->

#### Scenario: a hostile path
- **WHEN** an evidence item's path is `../../.git/config`
- **THEN** the schema rejects it and `fcx` refuses the result

### Requirement: Contract 4.0 carries outside calls

A 4.0 reader SHALL accept `outside_calls` with calls, omitted count and fake
file use, and the warnings `dependency_refused` and `dependency_synthesised`.
It SHALL accept `provider` as the answer source for simulated sign-in calls.

#### Scenario: a refused request
- **WHEN** the gateway returns a refusal
- **THEN** the result names the host and points to the network evidence

### Requirement: Contract 4.2 carries the forward check

A 4.2 reader SHALL accept `tests.forward_check` with `ran`, the counts of
edited and deleted tests run, the lists `edited_to_pass`,
`changed_as_described` and `deleted_failing`, and `skipped_reason`. The
field is optional, so an older 4.x result stays valid.

#### Scenario: a 4.1 result
- **WHEN** `fcx` 4.2 reads a 4.1 result with no `forward_check`
- **THEN** it accepts the result

#### Scenario: a forward check
- **WHEN** a result lists a deleted test that fails on the change
- **THEN** the schema accepts it and the report names the test

### Requirement: Contract 4.3 carries the risk level and the mutation summary

A 4.3 reader SHALL accept an optional request `risk` with a `level` of
`low`, `medium`, `high`, `critical` or `unknown` and its `source`. It SHALL
accept an optional result `tests.mutation` with whether it ran, the counts
of mutants run, killed, survived, timed out and not run, `partial`, the
skip or stop reason and the skipped languages.

#### Scenario: a request with no risk
- **WHEN** `fc-runner` reads a 4.3 request with no `risk`
- **THEN** it treats the risk level as `unknown`

#### Scenario: a check that did not run
- **WHEN** the mutation check was skipped because the risk is `medium`
- **THEN** `tests.mutation.ran` is false and `skipped_reason` names the risk level

### Requirement: Contract 4.4 reports exclusions and skipped checks

A 4.4 reader SHALL accept optional result lists `security.excluded` and
`security.skipped`. The first lists matched route patterns. Each skipped
entry MUST name the check and reason, with a route when one applies.

<!-- anchor: run-contract.security-summary -->

#### Scenario: A 4.3 result
- **WHEN** a 4.3 result omits both lists
- **THEN** the reader accepts it and reports no exclusions or skipped checks

### Requirement: Contract 4.5 limits concurrent criteria

fc-runner SHALL accept an optional integer `manifest.parallelism` from 1 to 4, defaulting to 1. It MUST cap exercise apps at that limit and reuse them across batches. It MUST run serially unless the stages support isolation. Live stages share synthesis when a draft client is configured and `dependencies.synthesise` is true or omitted. Shared synthesis disables isolation.

<!-- anchor: run-contract.parallelism -->

#### Scenario: an older request
- **WHEN** a 4.4 request omits the limit
- **THEN** the runner boots one app for the criteria

#### Scenario: a head manifest raises the limit
- **WHEN** the base manifest sets 2 and a pull request sets 4
- **THEN** fcx sends the base limit of 2 in CI and flags the changed configuration

#### Scenario: shared replies override the requested limit
- **WHEN** the manifest sets parallelism to 2, omits `dependencies.synthesise` and the runner has a draft client
- **THEN** the runner boots one app and runs the criteria serially

### Requirement: Contract 6.0 binds assertions to observations

Contract 6.0 MUST require rules 3 and a criterion expectation fixed before exercise. The expectation SHALL name the observation kind, comparison and operand, or explicitly mark an unsupported Then. A check SHALL reference its target by evidence ID. Both sides MUST resolve the same unique target within the criterion and attempt and replay the comparison over the recorded bytes.

<!-- anchor: run-contract.replay-assertion -->

#### Scenario: A pass points to another attempt
- **WHEN** a check references a matching observation from an earlier attempt
- **THEN** the observation cannot support verification

#### Scenario: A claimed pass disagrees with the saved observation
- **WHEN** replay contradicts the recorded outcome
- **THEN** the host rejects the inconsistent artifact

#### Scenario: An older consumer receives new proof
- **WHEN** a 5.x host reads a 6.0 result
- **THEN** it rejects the major version and posts no verified result

### Requirement: Selective requests pair edits with retained evidence

Contract 6.0 MUST pair a non-empty sorted `rerun` list with an unexpired `correction` receipt for a same-repository GitHub CI request. Each numbered criterion SHALL appear once, either marked for a fresh check or preserved with its result, standing attempt and cited evidence. The receipt MUST carry the comment digest without its raw body.

<!-- anchor: run-contract.correction -->

#### Scenario: The author changes one criterion
- **WHEN** only criterion 2 changes in a three-criterion request
- **THEN** only 2 appears in `rerun` and its expectation starts as `unsupported`
- **AND** the receipt retains the earlier results and cited items for 1 and 3

#### Scenario: A receipt reuses the wrong attempt
- **WHEN** a retained item falls outside its standing attempt window or names a different attempt
- **THEN** correction validation rejects the request

#### Scenario: A previous major sends a receipt
- **WHEN** a 5.x request carries a correction receipt
- **THEN** the reader rejects the major before using any prior evidence
