## MODIFIED Requirements

### Requirement: CI retries resume through cached state

Verify SHALL save all of `.fc/state/` (including SQLite's `-wal` and `-shm`)
and `evidence/` on every exit, keyed by pull request, head SHA, workflow
run and attempt. A retry SHALL restore the latest save from that run and
check the input digest before launching the runner. Post MUST NOT restore
it. A run past its recovery limit SHALL end `not_runnable` with reason
`sandbox_unavailable`, and `fcx` SHALL show the runner's stderr line naming
the limit.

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

#### Scenario: a timed-out job is re-run
- **WHEN** a verify job hits its timeout during criterion 3 and a maintainer re-runs it
- **THEN** the re-run restores the save, emits `run_resumed`, keeps criteria 1 and 2 with their evidence, and boots the app again for criterion 3

#### Scenario: the runner machine is lost
- **WHEN** the machine running the verify job disappears, so no save step runs
- **THEN** the re-run resumes from the last save for that workflow run, or starts from scratch when there is none
