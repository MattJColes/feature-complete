## ADDED Requirements

### Requirement: Correction retries preserve earlier work

A correction MUST have a durable identity distinct from the original run and any other edit. Retries SHALL resume the same correction without duplicating attempts. The host MUST reject a superseded parent or a changed head before publishing.

#### Scenario: duplicate delivery
- **WHEN** a second delivery names the same approved comment and prior bundle
- **THEN** only one correction can execute or replace the report

#### Scenario: the head moves
- **WHEN** the head changes before publication
- **THEN** the previous results are never posted to the new head
