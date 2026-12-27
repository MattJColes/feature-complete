## ADDED Requirements

### Requirement: Contract 5.0 binds assertions to observations

Contract 5.0 MUST require rules 3 and a criterion expectation fixed before exercise. The expectation SHALL name the observation kind, comparison and operand, or explicitly mark an unsupported Then. A check SHALL reference its target by evidence ID. Both sides MUST resolve the same unique target within the criterion and attempt and replay the comparison over the recorded bytes.

<!-- anchor: run-contract.replay-assertion -->

#### Scenario: A pass points to another attempt
- **WHEN** a check references a matching observation from an earlier attempt
- **THEN** the observation cannot support verification

#### Scenario: A claimed pass disagrees with the saved observation
- **WHEN** replay contradicts the recorded outcome
- **THEN** the host rejects the inconsistent artifact

#### Scenario: An older consumer receives new proof
- **WHEN** a 4.x host reads a 5.0 result
- **THEN** it rejects the major version and posts no verified result
