## ADDED Requirements

### Requirement: Contract 4.4 carries the probe's scope and skips

A 4.4 reader SHALL accept an optional `account` on each test user, optional
`security.public_paths` in the manifest, and optional `security.excluded`
and `security.skipped` in the result. Each skipped entry SHALL name the
check, the route when there is one, and the reason.

#### Scenario: a 4.3 result
- **WHEN** `fcx` reads a 4.3 result with no `excluded` or `skipped`
- **THEN** it accepts the result and reports no excluded routes or skipped checks
