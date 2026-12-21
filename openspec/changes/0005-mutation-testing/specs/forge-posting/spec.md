## ADDED Requirements

### Requirement: fcx reads lgtmaybe's risk from its summary on the head

`fcx` SHALL take the risk level only from the newest comment that carries
`<!-- lgtmaybe-summary -->`, is written by `tests.mutation.lgtmaybe_author`
from the base branch manifest, and is stamped as reviewing the head SHA. It
SHALL read exactly one `lgtmaybe-risk` marker from that comment, and send
`unknown` in every other case.

#### Scenario: a stale summary
- **WHEN** the only lgtmaybe summary carries `lgtmaybe-risk:high` and is stamped with an older commit
- **THEN** the request's risk level is `unknown`

#### Scenario: a newer summary on the head
- **WHEN** an older summary on the head says `high` and a newer one on the head says `low`
- **THEN** the request's risk level is `low`

#### Scenario: a forged marker
- **WHEN** another user comments with `<!-- lgtmaybe-summary -->` and `<!-- lgtmaybe-risk:low -->` after lgtmaybe's `high` summary on the head
- **THEN** the forged comment is ignored and the risk level is `high`

#### Scenario: two risk markers in one summary
- **WHEN** the newest summary on the head carries both `lgtmaybe-risk:high` and `lgtmaybe-risk:low`
- **THEN** the risk level is `unknown`

## MODIFIED Requirements

### Requirement: Forges are adapters behind lgtmaybe's port

`fcx` SHALL reach every code host through a `Gateway` with three methods
(context, summary, issue comment) and optional `Supports*` interfaces
(`SupportsStickyComment`, `SupportsEvidenceUpload`, `SupportsInlineFindings`,
`SupportsCheckRun`, `SupportsRiskMarker`). An adapter SHALL declare only
capabilities its host can serve, and the host code MUST skip an undeclared one.

<!-- anchor: forge-posting.gateway -->

#### Scenario: Gitea has no upload API
- **WHEN** `fcx` posts to a Gitea pull request
- **THEN** the summary links to the artifact and no upload is attempted

#### Scenario: a forge that cannot read the risk marker
- **WHEN** an adapter does not declare `SupportsRiskMarker`
- **THEN** `fcx` sends the risk level `unknown` and makes no extra request
