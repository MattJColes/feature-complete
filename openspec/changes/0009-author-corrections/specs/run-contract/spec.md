## ADDED Requirements

### Requirement: Corrections require a verified prior bundle

The host MUST bind a correction receipt to the writer, comment ID and content digest, repository, PR, base and head, prior bundle digest, input digest, complete criteria and changed numbers. Inputs SHALL include the PR text, commits, diff, manifest, Feature Map, leads, risk, model, budgets, sandbox, runner and rules versions. Both sides MUST recheck retained evidence and the combined verdict.

#### Scenario: new text on the same head
- **WHEN** the description changes between the source run and the correction
- **THEN** reuse is refused before exercise

#### Scenario: evidence cannot be checked
- **WHEN** a prior record lacks its files, digests, attempt windows or trusted workflow identity
- **THEN** the correction is refused without a dispatch or verdict
