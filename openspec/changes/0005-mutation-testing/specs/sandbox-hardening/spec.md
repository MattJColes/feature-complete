## MODIFIED Requirements

### Requirement: Mutation tools come from the release, never the network

`fc-runner` SHALL take gremlins, mutmut and Stryker only from the mutation
tools image pinned by digest in its own build, and SHALL install them with
no network. The mutation container SHALL get the head build's limits and no
network. The tools MUST NOT add a host to `egress.build`, and the manifest
MUST NOT choose a tool version.

<!-- anchor: sandbox-hardening.mutation-tools -->

#### Scenario: the tools image does not match its digest
- **WHEN** the pulled tools image's digest differs from the pinned one
- **THEN** the mutation check skips with that reason and no tool runs

#### Scenario: a mutant reaches for the network
- **WHEN** mutated code opens a connection to `pkg.example.com` during a test
- **THEN** the connection fails, because the mutation container has no network
