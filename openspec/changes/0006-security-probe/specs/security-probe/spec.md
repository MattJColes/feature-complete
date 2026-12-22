## ADDED Requirements

### Requirement: Cross-user access needs two accounts

The `idor` check SHALL run only when `auth.users` names users in at least
two different accounts. Otherwise it MUST be listed in `security.skipped`
with reason `one_account`, and the report SHALL say it did not run. A
skipped check MUST NOT be reported as a pass.

#### Scenario: a manifest with one account
- **WHEN** every test user has the same `account`, or none
- **THEN** `security.skipped` holds `idor` with reason `one_account` and no `idor` request is sent

### Requirement: Public paths skip the auth check

The `missing-auth` check SHALL skip every target whose path matches a glob
in `security.public_paths`, and list each skipped route in
`security.skipped` with reason `public_path`. Every other baseline check
SHALL still run on those routes.

#### Scenario: a public landing page
- **WHEN** `/pricing` matches `public_paths` and answers with no session
- **THEN** no `missing-auth` finding is raised and the security headers are still checked

### Requirement: An interrupted unsafe replay is not repeated

A probe replay with method `POST`, `PUT`, `PATCH` or `DELETE` SHALL be an
`unsafe` durable step. One that was interrupted MUST NOT be sent again on
resume, and its target SHALL be reported as not probed with reason
`interrupted`.

#### Scenario: killed during a replay
- **WHEN** the runner is killed after a `DELETE` replay recorded its intent and before its result
- **THEN** on resume the request is not sent again and the target is listed as not probed
