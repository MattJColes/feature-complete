## MODIFIED Requirements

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

#### Scenario: invalid list
- **WHEN** a writer omits a clause, repeats a number or skips an entry
- **THEN** the host replies with the expected format and leaves the run unchanged

#### Scenario: renumbering
- **WHEN** a correction moves an existing criterion to another number or omits the last criterion
- **THEN** the comparison fails without returning a partial list or selecting any work

#### Scenario: the author adds a criterion
- **WHEN** the author posts `/fc criteria` with a sixth criterion
- **THEN** criterion 6 is exercised and 1 to 5 keep their results

## ADDED Requirements

### Requirement: Authenticate correction delivery

The trusted workflow MUST recheck the writer, source, approved inputs and retained proof before reuse and publication. Repeated delivery MUST NOT launch a second attempt.

#### Scenario: The writer or post source changes
- **WHEN** the host checks an edit before replay or publication
- **THEN** GitHub must still report the same unedited comment, user ID, write access and open same-repository pull request at the same base tip and head
- **AND** the prior artifact must still belong to the approved successful default-branch post run and attempt and be unexpired
- **AND** passing these checks alone cannot authorise dispatch or establish the artifact contents

#### Scenario: Prepare the same edit twice
- **WHEN** independently resolved CI inputs, trusted parent bytes and the original comment still match
- **THEN** the host derives the same replay key from the post and comment identities, exact comment digest, inputs, parent digest, full list and selection
- **AND** it excludes the edited criteria's old attempts and keeps only evidence cited by unchanged criteria
- **AND** a different title, description, base tip, diff, feature map, effective configuration or tool version prevents reuse
- **AND** the key alone does not reserve a run or authorise publication

#### Scenario: Edit an already corrected run
- **WHEN** a second edit retains a window older than its immediate parent
- **THEN** reuse requires an authenticated match to the original source run and its unexpired evidence
- **AND** a missing source, changed window, altered file or unsupported contract leaves the prior report unchanged

#### Scenario: Two deliveries race
- **WHEN** two deliveries try to reserve the same published parent
- **THEN** a duplicate cannot start another attempt and a competing comment cannot start against the reserved parent
- **AND** cancellation leaves the prior report in place and replaying the cancelled delivery starts no new attempt

#### Scenario: An edit targets a disabled surface
- **WHEN** the list includes a surface that the base manifest disables
- **THEN** the host rejects the whole correction before the runner can drop a row

#### Scenario: unavailable prior evidence
- **WHEN** a valid edit lacks a matching verified receipt and prior bundle
- **THEN** the host explains that the edit cannot run and changes no result
