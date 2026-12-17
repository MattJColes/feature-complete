## ADDED Requirements

### Requirement: Contract 3.0 carries outside calls and new sign-in modes

The contract SHALL be version 3.0. `auth.users[].password_env` SHALL be
optional, `app.health` and `app.base_url` optional for CLI-only apps, and
the result SHALL carry the outside calls, the warnings `dependency_refused`
and `dependency_synthesised`, and a `synthesised` mark on criterion results.
fcx MUST refuse a result from another major version.

#### Scenario: an old runner
- **WHEN** a 3.0 fcx reads a 2.0 result
- **THEN** it refuses the result and names both versions
