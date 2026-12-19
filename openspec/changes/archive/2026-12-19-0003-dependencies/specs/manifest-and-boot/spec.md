## ADDED Requirements

### Requirement: A CLI-only app needs no health check or base URL

The manifest SHALL accept no `app.health` and no `app.base_url` when
`surfaces` names only `cli`. Such a run MUST skip the health wait, the
baseline sweep and the browser.

#### Scenario: a command line tool
- **WHEN** a manifest has only `surfaces.cli` and no `app.health`
- **THEN** it validates and its criteria run through the shell tool

### Requirement: fcx init drafts a Dockerfile when the repo has none

`fcx init` SHALL draft a Dockerfile for a Node, Python, Go or Rails repo
that has none, marked TODO for review, and point the drafted compose service
at it.

#### Scenario: a Python repo with no Dockerfile
- **WHEN** `fcx init` runs in a repo with `pyproject.toml` and no Dockerfile
- **THEN** it writes a Dockerfile that installs the project and a TODO to review it

### Requirement: Test users sign in without a real provider

The runner SHALL sign test users in without a real provider. For hosts named
in `auth.provider`, the gateway SHALL answer OIDC discovery, the JWKS, the
token endpoint and Cognito `InitiateAuth` with a key pair made for the run,
and the runner SHALL mint a token per test user with the claims in
`auth.users`. A `token` login SHALL take sessions a setup command prints as
JSON. `auth.token_in` SHALL put a token into the browser. Tokens MUST be
redacted.

#### Scenario: an app behind Cognito
- **WHEN** the app verifies tokens against a Cognito user pool's JWKS
- **THEN** the minted token for the `admin` user passes and the app signs it in

#### Scenario: a UI the browser cannot fill in
- **WHEN** `auth.token_in` names local storage key `session`
- **THEN** the browser starts each attempt with the token there and no login page is used
