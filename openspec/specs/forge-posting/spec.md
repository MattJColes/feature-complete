# forge-posting Specification

## Purpose

How `fcx` reads pull request context from, and posts results to, GitHub,
GitLab, Gitea and Azure DevOps, through gateways ported from lgtmaybe.
Decisions: ADR 0002 (porting), ADR 0003 (verify and post jobs).

## Requirements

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

### Requirement: fcx reads lgtmaybe's risk from its summary on the head

`fcx` SHALL take the risk level only from the newest review or comment
written by `tests.mutation.lgtmaybe_author` (default `lgtmaybe[bot]`) from
the base branch manifest that carries `<!-- lgtmaybe-reviewed:<sha> -->`
for the head SHA. It SHALL read exactly one `lgtmaybe-risk` marker from
that summary, and send `unknown` in every other case.

<!-- anchor: forge-posting.risk-marker -->

#### Scenario: a summary posted as a review
- **WHEN** `lgtmaybe[bot]` submits a review on the head whose body carries `lgtmaybe-reviewed` for the head SHA and `lgtmaybe-risk:high`
- **THEN** the request's risk level is `high` with the source `lgtmaybe_review`, and a summary posted as a comment gives the source `lgtmaybe_comment`

#### Scenario: a stale summary
- **WHEN** the only lgtmaybe summary carries `lgtmaybe-risk:high` and is stamped with an older commit
- **THEN** the request's risk level is `unknown`

#### Scenario: a newer summary on the head
- **WHEN** an older summary on the head says `high` and a newer one on the head says `low`
- **THEN** the request's risk level is `low`

#### Scenario: a forged marker
- **WHEN** another user comments with a `lgtmaybe-reviewed` stamp for the head and `<!-- lgtmaybe-risk:low -->` after lgtmaybe's `high` summary on the head
- **THEN** the forged comment is ignored and the risk level is `high`

#### Scenario: two risk markers in one summary
- **WHEN** the newest summary on the head carries both `lgtmaybe-risk:high` and `lgtmaybe-risk:low`
- **THEN** the risk level is `unknown`

### Requirement: Markers use the fc- family

Every hidden marker `fcx` writes SHALL start with `fc-` (`fc-run`,
`fc-criteria`, `fc-summary`, `fc-finding`), so feature-complete and lgtmaybe
never read or edit each other's comments. Marker text from any untrusted
string MUST be stripped before posting.

<!-- anchor: forge-posting.markers -->

#### Scenario: lgtmaybe and feature-complete on one pull request
- **WHEN** both tools post summaries on the same pull request
- **THEN** each updates only the comment carrying its own marker

### Requirement: Re-runs are idempotent per head SHA

The summary and criteria comments SHALL be sticky: one per pull request,
edited in place. A run at the same head SHA SHALL update the same check run
and summary. A run at a new head SHALL update the sticky comments and create
a new check run. Inline findings SHALL be de-duplicated by lgtmaybe's two
hidden IDs.

<!-- anchor: forge-posting.reruns -->

#### Scenario: a retried CI job
- **WHEN** the post job runs twice for the same head SHA
- **THEN** there is one summary comment and one check run, and no inline finding is duplicated

### Requirement: Each host gets the richest delivery it supports

GitHub SHALL get a check run with the summary as its output and a sticky
comment. GitLab SHALL get media uploaded through the project uploads API and
shown inline, a sticky note and a commit status. Gitea and Azure DevOps SHALL
get a sticky comment with links and a commit status where supported.
<!-- anchor: forge-posting.gitlab -->

#### Scenario: a GitLab merge request
- **WHEN** `fcx gitlab-ci post` runs with a project access token
- **THEN** the note shows the GIF previews inline from `/uploads/` links and the pipeline has a `feature-complete` commit status

### Requirement: Every posted string is defanged

Model text, page text and app output that reach a comment SHALL pass through
lgtmaybe's `defang_fences` and `strip_markers` ports, and links SHALL point
only at the evidence store, the artifact or the forge itself. Prose from the
result SHALL be escaped onto one line, with mentions, issue references and
autolinks broken.

<!-- anchor: forge-posting.defang -->

#### Scenario: an app returns Markdown
- **WHEN** a response body containing a Markdown image to an outside host is quoted in a finding
- **THEN** it is posted inside a code span and renders as text

### Requirement: The post job takes its target and gate from trusted sources

The post job SHALL find the pull request, its head SHA and the verify run
from the `workflow_run` event and the forge API, never from the artifact. A
dispatched run's pull request and head SHALL come from the run name that the
base branch's workflow sets. The post job SHALL read `gate.fail_on` and
`gate.partial` from the base branch's manifest through the forge API, and
MUST refuse a result whose `run_key` is not that pull request's and head's.

<!-- anchor: forge-posting.target -->

#### Scenario: an artifact that names another pull request
- **WHEN** the artifact's `run_key` names pull request 17 and the event's run is for pull request 482
- **THEN** nothing is posted on pull request 17, and pull request 482 gets only a validation notice

#### Scenario: a gate the base branch does not set
- **WHEN** the artifact's gate gives `neutral` for a `partially_verified` run and the base branch's manifest has no `gate.partial`
- **THEN** the post job refuses the result, because the default `fail` gives `failure`

### Requirement: A pull request that edits the verify workflow gets no verdict

The post job MUST NOT publish a verdict if the pull request changes the
verify workflow or any file under `.github/actions/`. The post job
SHALL set the check run to `action_required` and say that a writer can run
`/fc verify`, which runs the base branch's workflow.

<!-- anchor: forge-posting.workflow-edits -->

#### Scenario: a pull request that edits the verify workflow
- **WHEN** a pull request changes `.github/workflows/fc-verify.yml` and its artifact says `verified`
- **THEN** the check run is `action_required`, the summary says the result is not trusted, and no verdict is shown
