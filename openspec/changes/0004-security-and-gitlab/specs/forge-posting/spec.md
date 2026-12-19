## ADDED Requirements

### Requirement: GitLab posts stay bound to the selected project and revision

The GitLab adapter SHALL bind requests to the configured GitLab origin
and project. It MUST reject incomplete or changing merge request
revisions and refuse to post a report for a different head.

#### Scenario: a new commit arrives during verification
- **WHEN** the current merge request head differs from the verified head
- **THEN** the post job refuses the stale report without updating the note or status

#### Scenario: a project moves
- **WHEN** the API redirects to another host
- **THEN** the adapter refuses the redirect without forwarding credentials
