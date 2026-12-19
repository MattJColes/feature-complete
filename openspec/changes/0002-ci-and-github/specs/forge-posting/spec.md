## MODIFIED Requirements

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

When a pull request changes the workflow file its verify run used, or any
file under `.github/actions/`, the post job MUST NOT post the result's
verdict, because GitHub ran the pull request's copy of the workflow. It
SHALL set the check run to `action_required` and say that a writer can run
`/fc verify`, which runs the base branch's workflow.

<!-- anchor: forge-posting.workflow-edits -->

#### Scenario: a pull request that edits the verify workflow
- **WHEN** a pull request changes `.github/workflows/fc-verify.yml` and its artifact says `verified`
- **THEN** the check run is `action_required`, the summary says the result is not trusted, and no verdict is shown
