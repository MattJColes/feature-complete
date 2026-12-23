## MODIFIED Requirements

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

#### Scenario: a run resumes after one criterion finishes
- **WHEN** criterion 2 has a durable result and criterion 1 was interrupted
- **THEN** the runner reuses result 2 and applies the existing epoch and replay rules to 1
- **AND** each evidence item stays with its original attempt

#### Scenario: no remaining budget
- **WHEN** the run budget expires while a criterion is queued
- **THEN** the runner starts no new attempt and accounts for the queued criterion under the existing budget rules
