## MODIFIED Requirements

### Requirement: fcx verify reuses a finished run unless it was not_runnable

`fcx verify` SHALL print again a valid result for the same run key that the
run folder already holds, rather than run twice, unless its verdict is
`not_runnable`. A `not_runnable` result, or a run folder whose request
names another base, another model choice, another budget, another
manifest source or another risk level, MUST NOT be reused: `fcx` SHALL
remove the result, the evidence and the durable state, and run again.

<!-- anchor: cli-and-local.verify-reuse -->

#### Scenario: a failed run
- **WHEN** a run ends `failed` and the developer runs `fcx verify` again on the same commit
- **THEN** `fcx` prints the finished result again and does not start `fc-runner`

#### Scenario: a run that could not run
- **WHEN** a run ends `not_runnable` because Docker was stopped, and the developer starts Docker and runs `fcx verify` again on the same commit
- **THEN** `fcx` runs it again from scratch

#### Scenario: the same head against another base
- **WHEN** a run against `--base main` finished and the developer runs `fcx verify --base release` on the same commit, whose base commit differs
- **THEN** `fcx` runs it again from scratch rather than reusing the run against `main`

#### Scenario: the same head with another model or manifest
- **WHEN** a run finished and the developer runs `fcx verify --model <another model>`, adds `--use-head-manifest`, or sets another budget with `fcx config set`, on the same commit
- **THEN** `fcx` says what changed and runs it again from scratch

#### Scenario: lgtmaybe rates the head after a run
- **WHEN** a run finished with risk `unknown` and lgtmaybe then posts a `high` summary on the same head
- **THEN** `fcx verify` on the same commit runs it again from scratch with risk `high`
