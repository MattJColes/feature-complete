## MODIFIED Requirements

### Requirement: Contract 4.3 carries the risk level and the mutation summary

A 4.3 reader SHALL accept an optional request `risk` with a `level` of
`low`, `medium`, `high`, `critical` or `unknown` and its `source`. It SHALL
accept an optional result `tests.mutation` with whether it ran, the counts
of mutants run, killed, survived, timed out and not run, `partial`, the
skip or stop reason and the skipped languages.

#### Scenario: a request with no risk
- **WHEN** `fc-runner` reads a 4.3 request with no `risk`
- **THEN** it treats the risk level as `unknown`

#### Scenario: a check that did not run
- **WHEN** the mutation check was skipped because the risk is `medium`
- **THEN** `tests.mutation.ran` is false and `skipped_reason` names the risk level
