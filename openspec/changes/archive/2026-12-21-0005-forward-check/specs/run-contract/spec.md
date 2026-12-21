## ADDED Requirements

### Requirement: Contract 4.2 carries the forward check

A 4.2 reader SHALL accept `tests.forward_check` with `ran`, the counts of edited and deleted tests run, the lists `edited_to_pass`, `changed_as_described` and `deleted_failing`, and `skipped_reason`. The field is optional, so an older 4.x result stays valid.

#### Scenario: a 4.1 result
- **WHEN** `fcx` 4.2 reads a 4.1 result with no `forward_check`
- **THEN** it accepts the result

#### Scenario: a forward check
- **WHEN** a result lists a deleted test that fails on the change
- **THEN** the schema accepts it and the report names the test
