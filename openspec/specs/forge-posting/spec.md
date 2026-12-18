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
`SupportsCheckRun`). An adapter SHALL declare only capabilities its host can
serve, and the host code MUST skip an undeclared one.

<!-- anchor: forge-posting.gateway -->

#### Scenario: Gitea has no upload API
- **WHEN** `fcx` posts to a Gitea pull request
- **THEN** the summary links to the artifact and no upload is attempted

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
