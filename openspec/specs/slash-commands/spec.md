# slash-commands Specification

## Purpose

`/fc verify`, `/fc criteria` and `/fc rerun <n>` as pull request comments,
with the permission gate ported from lgtmaybe's `execute_comment`.

## Requirements

### Requirement: Only new comments from writers are obeyed

`fcx` SHALL act on a slash command only for a comment `created` event (never
`edited` or `deleted`), and only when the commenter has write access to the
repo, checked through the forge API. The check MUST fail closed: an API
error means no action.

<!-- anchor: slash-commands.write -->

#### Scenario: an edited comment
- **WHEN** someone edits an old comment to say `/fc verify`
- **THEN** nothing runs

#### Scenario: a read-only user
- **WHEN** a user with read access comments `/fc verify`
- **THEN** nothing runs and `fcx` replies that the command needs write access

### Requirement: /fc verify starts a run, even when triage would skip

`/fc verify` SHALL start a verify run for the pull request's current head,
bypassing the label and path triggers and the `not_applicable` skip. On a
fork pull request it SHALL dispatch the maintainer opt-in run, which requires
gVisor on the runner.

#### Scenario: a fork pull request
- **WHEN** a maintainer comments `/fc verify` on a fork's pull request
- **THEN** a `workflow_dispatch` run starts with a read-only token, a model credential and `sandbox.runtime: runsc`

### Requirement: Check correction syntax before accepting an edit

The GitHub comment handler SHALL check a writer's `/fc criteria` list on an open pull request. It MUST require consecutive numbers from 1, one surface and three non-empty clauses per line. It MUST leave the run unchanged when the host cannot verify the prior evidence. Replies MUST NOT quote the list.

<!-- anchor: slash-commands.criteria-syntax -->

#### Scenario: a malformed second row
- **WHEN** a writer posts a valid first row and skips to number 3
- **THEN** the reply shows the expected format and no workflow starts

#### Scenario: no verified parent
- **WHEN** the list is well formed but the host cannot verify the earlier run
- **THEN** the reply explains that selective replay is unavailable and no workflow starts

### Requirement: /fc criteria replaces the criteria

`/fc criteria` followed by a numbered list SHALL replace the run's criteria
with the parsed list, marking changed ones `edited_by_author`, and rerun only
changed or new criteria. A list that cannot be parsed SHALL get a reply with
the expected format and change nothing.

#### Scenario: the author adds a criterion
- **WHEN** the author posts `/fc criteria` with a sixth criterion
- **THEN** criterion 6 is verified and 1 to 5 keep their results

### Requirement: /fc rerun reruns named criteria

`/fc rerun <n>[,<n>...]` SHALL rerun only those criteria at the current head,
keeping earlier results and evidence for the rest when the head is unchanged.
At a new head it SHALL run everything.

#### Scenario: a flaky criterion
- **WHEN** a writer comments `/fc rerun 2`
- **THEN** only criterion 2 gets a new attempt and the summary updates in place
