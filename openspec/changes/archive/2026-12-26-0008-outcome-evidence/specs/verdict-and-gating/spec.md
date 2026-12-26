## ADDED Requirements

### Requirement: Outcome proof supplements interaction proof

Under rules 3, C5 SHALL require a valid passing check of the expected result and the existing surface evidence in the same deciding attempt. Missing proof MUST leave a verified proposal unverified with a reason naming the missing check. C2 MUST still consider every valid failed check, including those outside the model's citations. C6 MUST still prevent verification on runtime errors.

<!-- anchor: verdict-and-gating.outcome-proof -->

#### Scenario: HTTP content
- **WHEN** the Then requires a response value and the exchange returns 200
- **THEN** status alone cannot verify it and a passing body check can supply proof only on a successful response for the expected app origin, method, path and query

#### Scenario: Browser state
- **WHEN** the Then requires a selected option
- **THEN** navigation alone cannot verify it and a matching inspected property can supply outcome proof

#### Scenario: Command output
- **WHEN** the Then requires exported text
- **THEN** exit zero alone cannot verify it and a matching output check needs the expected exit code (zero by default)

#### Scenario: Worker completion
- **WHEN** the Then requires a completed job
- **THEN** submission alone cannot verify it and a check on the observed downstream effect can supply outcome proof
