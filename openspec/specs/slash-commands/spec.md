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

An opted-in GitHub correction MUST bind a verified writer and a new comment to the latest checked report for the same open pull request. Both branches MUST belong to the repository. The host SHALL reject stale, expired, ambiguous or altered inputs. The runner MUST derive fresh checks for edited and added rows only. Both sides MUST recheck combined proof.

<!-- anchor: slash-commands.correction -->

#### Scenario: Edit one of three claims
- **WHEN** a writer posts the full numbered list after a trusted parent completed and changes only number 2
- **THEN** the runner exercises only number 2 and preserves the other attempts and hashes
- **AND** the host rechecks all three and marks the author edit in the report

#### Scenario: Stale or duplicate delivery
- **WHEN** the comment predates the latest report, a delivery repeats or the parent no longer matches
- **THEN** no new attempt starts and the existing report remains unchanged

#### Scenario: Interrupted correction publication
- **WHEN** the check was accepted but the summary write lost its response
- **THEN** the job MUST revalidate the receipt, approvals and matching completed check before accepting the new summary or updating the original comment by ID
- **AND** a different or missing summary prevents recovery without starting verification again

#### Scenario: Disabled trial
- **WHEN** a writer posts a correction without the trial enabled
- **THEN** the normal handler only checks syntax and cannot authorise a new run

### Requirement: /fc rerun reruns named criteria

`/fc rerun <n>[,<n>...]` SHALL rerun only those criteria at the current head,
keeping earlier results and evidence for the rest when the head is unchanged.
At a new head it SHALL run everything.

#### Scenario: a flaky criterion
- **WHEN** a writer comments `/fc rerun 2`
- **THEN** only criterion 2 gets a new attempt and the summary updates in place
