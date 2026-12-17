## MODIFIED Requirements

### Requirement: CI retries resume through cached state

The verify job SHALL save the run folder's `.fc/state/` (with SQLite's `-wal`
and `-shm` files) and `evidence/` together on every exit, keyed by pull
request, head SHA and run attempt, and SHALL restore the newest save for that
pull request and head before `fcx` starts, so a retried job resumes the run.
The post job MUST NOT restore one. A run past its recovery limit SHALL end
`not_runnable` with reason `sandbox_unavailable`, and `fcx` SHALL show
`fc-runner`'s stderr line naming the limit.

#### Scenario: a crash loop
- **WHEN** the runner crashes on the same step six times: the first run and five recoveries
- **THEN** the seventh start ends the run `not_runnable` instead of trying again, and stderr says it passed its recovery limit of 5

#### Scenario: a timed-out job is re-run
- **WHEN** a verify job hits its timeout during criterion 3 and a maintainer re-runs it
- **THEN** the re-run restores the save, emits `run_resumed`, keeps criteria 1 and 2 with their evidence, and boots the app again for criterion 3

#### Scenario: the runner machine is lost
- **WHEN** the machine running the verify job disappears, so no save step runs
- **THEN** the re-run resumes from the last save for that head, or starts from scratch when there is none
