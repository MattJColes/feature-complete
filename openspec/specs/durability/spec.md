# durability Specification

## Purpose

How a run survives the CI machine dying: one DBOS workflow per run key on
SQLite, stages as steps, criterion attempts as child workflows, replay
classes per tool, and resume on retry. Decision: ADR 0007. Proven by
`spikes/durable-evidence/`.

## Requirements

### Requirement: A run is one durable workflow keyed by the run key

`fc-runner` SHALL start the run as a DBOS workflow whose ID is the run key,
with state in `workspace.state_dir` on SQLite, `ApplicationVersion` set
explicitly to `<runner version>+contract.<major>`, and at most 5 recovery
attempts. Nothing outside `internal/runner/runtime/dbos` SHALL import DBOS.

<!-- anchor: durability.workflow -->

#### Scenario: two runs of the same head
- **WHEN** `fc-runner` is started twice with the same run key and the first finished
- **THEN** the second returns the recorded result without running any stage

#### Scenario: a crash after the evidence index was written
- **WHEN** the workflow finished and wrote the index but stopped before publishing the result
- **THEN** a replay preserves the index and its files after checking the run key, file sizes and hashes
- **AND** it refuses to publish a result whose criterion evidence is missing

### Requirement: A version change starts a fresh run, never waits on the old one

Before starting, `fc-runner` SHALL look the run key up. A `SUCCESS` or
`ERROR` workflow SHALL return its recorded result; a `PENDING` workflow of
this version SHALL be waited on; a `PENDING` workflow of another version
SHALL be cancelled and the run started as `<run key>/r/<n>`. It MUST NOT wait
on a workflow no executor of its version will run.

<!-- anchor: durability.version-change -->

#### Scenario: a new runner release after a crash
- **WHEN** the run crashed under runner 0.3.0 and is retried under 0.4.0
- **THEN** the old workflow is cancelled and `<run key>/r/1` starts, and the report notes the restart

### Requirement: A resumed run says so

When `fc-runner` picks up a run that has saved progress, it SHALL emit
`run_resumed` with `recovery_attempt`, how many times the run has been
recovered after it was stopped or crashed, right after `run_started`, and
SHALL set `resumed` in the result to the same count. A run that never
stopped part way SHALL do neither. `fcx` SHALL show the event as
`resumed after a crash (recovery <n>)`.

<!-- anchor: durability.resumed -->

#### Scenario: a run killed twice
- **WHEN** the runner is killed mid-run twice and started a third time with the same request
- **THEN** the stream has `run_resumed` with `recovery_attempt` 2 after `run_started`, and the result has `resumed` 2

### Requirement: A stopped run is resumed, not cancelled

A SIGTERM or SIGINT to `fc-runner` SHALL stop the run without marking its
workflow cancelled, so the next start with the same request resumes it
under the same workflow ID, as after a crash. The steps it was in SHALL NOT
be recorded, and an unsafe call it stopped MUST NOT run again. Each stop
SHALL count toward the recovery limit.

<!-- anchor: durability.stop -->

#### Scenario: Ctrl-C during boot
- **WHEN** one Ctrl-C makes `fcx` send `fc-runner` SIGTERM while the app boots, and the developer runs `fcx verify` again
- **THEN** the run resumes with `run_resumed`, and the intent stage's recorded output is replayed rather than its model calls made again

### Requirement: Stages are steps and attempts are child workflows

Each stage SHALL run as a durable step whose output is recorded. Each
criterion attempt SHALL run as a child workflow with ID
`<run key>/c/<n>/a/<attempt>` and a sandbox epoch.

<!-- anchor: durability.attempts -->

#### Scenario: a crash after intent
- **WHEN** the runner is killed during boot and restarted with the same request
- **THEN** intent returns its recorded criteria and boot starts again

### Requirement: Tools declare a replay class

Every tool SHALL be `safe` (may run again on resume, such as a screenshot) or
`unsafe` (changes app state, such as submitting a form). An unsafe call SHALL
be two steps: an intent step that records the process epoch, then an execute
step whose body returns `interrupted`, without acting, when the recorded epoch
is not the current one. An interrupted call MUST NOT run again, and the agent
SHALL see `interrupted` and a warning.

<!-- anchor: durability.replay-class -->

#### Scenario: killed mid-submit
- **WHEN** the runner is killed after `submit_form` recorded its intent and before its result
- **THEN** on resume the form is not submitted again and the agent sees `interrupted`

#### Scenario: the model asks to submit again
- **WHEN** an unsafe call was interrupted and the model requests another unsafe call in the same attempt
- **THEN** the agent refuses it without dispatch, including in the same batch
- **AND** safe observations, checks and a proposal remain available

### Requirement: A stale sandbox restarts the attempt

An attempt SHALL be abandoned on resume when its sandbox epoch is older than
the current sandbox, and started again as the next attempt number after a
fresh boot, because sandbox state is not durable. Its partial evidence SHALL
be kept, outside the new attempt's window.

<!-- anchor: durability.stale-sandbox -->

#### Scenario: a new CI machine
- **WHEN** a retried CI job resumes a run whose sandbox died with the old machine
- **THEN** the app boots again and the interrupted criterion's attempt 2 starts

#### Scenario: the stale attempt left an unsafe call unresolved
- **WHEN** an earlier attempt of this criterion has an unsafe intent without a completed result, including a recorded interruption
- **THEN** the fresh attempt warns the agent, refuses unsafe calls and reports the interrupted tool
- **AND** safe observations, checks and proposals remain available

#### Scenario: the stale attempt stopped during a read
- **WHEN** no earlier attempt of this criterion left an unsafe call unresolved
- **THEN** the fresh attempt can still change app state

### Requirement: CI retries resume through cached state

CI SHALL cache all of `.fc/state/`, including SQLite's `-wal` and `-shm`
files, by pull request and head SHA. GitHub MUST scope recovery to one
workflow run, restore evidence with state and check the input digest
before launching the runner. A run past its recovery limit SHALL end
`not_runnable` with reason `sandbox_unavailable`. The runner SHALL name
that limit on stderr and `fcx` SHALL show that line.

#### Scenario: edited inputs at the same head
- **WHEN** a retry restores saved work but its input digest is missing, invalid or different
- **THEN** the host refuses recovery before launch and keeps the saved work
- **AND** diagnostics and the digest file contain no pull request text

#### Scenario: incomplete recovery state
- **WHEN** a retry restores evidence or SQLite sidecars without a regular, non-empty `fc-runner.db`
- **THEN** verification stops before runner launch and keeps the restored files

#### Scenario: another workflow at the same head
- **WHEN** a new GitHub workflow run verifies the same pull request and commit
- **THEN** it starts fresh and cannot restore the earlier workflow's saved state

#### Scenario: a crash loop
- **WHEN** the runner crashes on the same step six times: the first run and five recoveries
- **THEN** the seventh start ends the run `not_runnable` instead of trying again, and stderr says it passed its recovery limit of 5

### Requirement: Parallel criteria preserve independent attempts

fc-runner SHALL run one criterion at a time by default. When parallelism is enabled it MUST bound active criteria, isolate mutable app state and evidence by attempt, share the run budget and report results in criterion order.

<!-- anchor: durability.parallel-criteria -->

#### Scenario: two slots and three criteria
- **WHEN** criteria 1 and 2 are running with a limit of two
- **THEN** criterion 3 waits for the first batch to finish
- **AND** if 2 finishes before 1, the report still lists 1, 2 and 3 in order

#### Scenario: isolation is unavailable
- **WHEN** two attempts would share mutable app state
- **THEN** the runner runs them serially

#### Scenario: two interrupted criteria need fresh sandboxes
- **WHEN** both attempts in a parallel batch are stale on resume
- **THEN** the runner starts both replacements before waiting for either to finish
- **AND** it waits for child workflows in launch order and reports results in criterion order

#### Scenario: a run resumes after one criterion finishes
- **WHEN** criterion 2 has a durable result and criterion 1 was interrupted
- **THEN** the runner reuses result 2 and applies the existing epoch and replay rules to 1
- **AND** each evidence item stays with its original attempt

#### Scenario: no remaining budget
- **WHEN** the run budget expires while a criterion is queued
- **THEN** the runner starts no new attempt and accounts for the queued criterion under the existing budget rules
