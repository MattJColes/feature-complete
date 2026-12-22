## ADDED Requirements

### Requirement: A test user may name its account

An `auth.users` entry MAY carry an `account`, a free-text label for the
tenant or organisation the user belongs to. `fc-runner` SHALL use it only to
pair users of different accounts for the security probe, and SHALL treat a
missing `account` as one shared account.

#### Scenario: two tenants
- **WHEN** the manifest has `member_a` in account `acme` and `member_b` in account `globex`
- **THEN** the probe can replay `member_a`'s requests as `member_b`
