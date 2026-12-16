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
- **THEN** the run directory holds a schema-valid `run-request.json` with `rules_version` 1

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

On every exit path except a crash, `fc-runner` SHALL write
`run-result.json` (valid against `run-result.schema.json`) and
`evidence/evidence.json` (valid against `evidence.schema.json`), then exit
0. A non-zero runner exit SHALL mean the runner itself failed, and `fcx`
reports `not_runnable` with reason `sandbox_unavailable` when no result exists,
unless `fcx` stopped the runner because it was interrupted: then `fcx` MUST
NOT write a result, and SHALL exit 3 saying the next run resumes it.

<!-- anchor: run-contract.result -->

#### Scenario: the app never boots
- **WHEN** the health check times out
- **THEN** the runner writes a result with verdict `not_runnable`, reason `boot_failed`, and exits 0

#### Scenario: a setup command fails
- **WHEN** `setup[1]` exits non-zero after the app started
- **THEN** the runner writes a `not_runnable` result with reason `boot_failed`, names `setup[1]` on stderr, and exits 0

#### Scenario: no model credentials
- **WHEN** the request's model provider has no credentials in the runner's environment
- **THEN** the runner boots nothing, writes a `not_runnable` result with reason `no_model_credentials`, names the variable to set on stderr, and exits 0

#### Scenario: the developer presses Ctrl-C
- **WHEN** one Ctrl-C stops `fc-runner` before it writes a result
- **THEN** `fcx` writes no result, exits 3 saying the run was interrupted, and the next `fcx verify` resumes the run

### Requirement: Contract versions are checked on both sides

`contract_version` SHALL be `MAJOR.MINOR`. A new optional field bumps MINOR;
any other change bumps MAJOR. Each side MUST refuse input with a different
MAJOR and MUST ignore unknown fields only within the same MAJOR.

<!-- anchor: run-contract.versions -->

#### Scenario: an older fcx reads a newer minor
- **WHEN** `fcx` 1.2 reads a result with `contract_version` 1.4
- **THEN** it accepts the result

#### Scenario: a major mismatch
- **WHEN** `fcx` reads a result with `contract_version` 2.0
- **THEN** it refuses it and names both versions

### Requirement: Paths in the contract stay inside the run directory

Every path in a result or evidence index SHALL be relative and resolve
inside the run directory's `evidence/` folder. `fcx` MUST refuse a result
with an absolute path, a `..` segment or a symlink that leaves `evidence/`.

#### Scenario: a hostile path
- **WHEN** an evidence item's path is `../../.git/config`
- **THEN** the schema rejects it and `fcx` refuses the result
