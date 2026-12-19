## MODIFIED Requirements

### Requirement: The post job re-derives the facts the rules read

The post job SHALL measure every evidence file's SHA-256 and size, take each
attempt's window from the result's optional `attempt_windows` (contract
4.1), and decide C6's runtime errors from the bundle's traces, HAR files and
http exchanges with the readers `fc-runner` uses, kept in `internal/core`. It
MUST NOT take a hash, a runtime error or a gate field on trust, and SHALL
refuse a result without `attempt_windows` as one it cannot re-check.

<!-- anchor: verdict-and-gating.runtime-facts -->

#### Scenario: a hidden page error
- **WHEN** the result says criterion 1 is `verified` by C7 and its trace in the bundle records a `pageError` inside attempt 1's window
- **THEN** the post job reaches `unverified` by C6, refuses the result and posts a validation notice

#### Scenario: a result from a 4.0 runner
- **WHEN** a contract 4.0 result has no `attempt_windows`
- **THEN** the post job accepts its schema, refuses to post its verdict, and names the runner version in the notice
