## MODIFIED Requirements

### Requirement: CI integrations wrap the same CLI

The composite Action (`uses: MattJColes/feature-complete@v1`) SHALL take a
`command` input (`verify`, `post` or `comment`), do the OIDC exchange for
keyless models, and run the release image of its own version, with the
Docker socket and the workspace mounted at its path on the runner. The GitLab
template SHALL define the verify and post jobs. Both SHALL call `fcx` and add
no logic of their own.

#### Scenario: the major tag moves
- **WHEN** v1.4.0 is released
- **THEN** the `v1` tag of the Action points at it

#### Scenario: a slash command
- **WHEN** the comment workflow runs the Action with `command: comment`
- **THEN** the Action runs `fcx github comment` in the image and nothing else
