## MODIFIED Requirements

### Requirement: /fc criteria replaces the criteria

A new `/fc criteria` comment from a verified writer on an open pull request SHALL supply a full list numbered from 1. Each line MUST use `1. [api] Given ... | When ... | Then ...` with surface ui, api or cli. The host SHALL only replace criteria after validating the prior run and matching inputs. It MUST mark changed or added items `edited_by_author` and rerun only those items.

#### Scenario: invalid list
- **WHEN** a writer omits a clause, repeats a number or skips an entry
- **THEN** the host replies with the expected format and leaves the run unchanged

#### Scenario: renumbering
- **WHEN** a correction moves an existing criterion to another number or omits the last criterion
- **THEN** the comparison fails without returning a partial list or selecting any work

#### Scenario: unavailable prior evidence
- **WHEN** a valid edit lacks a matching verified receipt and prior bundle
- **THEN** the host explains that the edit cannot run and changes no result

#### Scenario: one change
- **WHEN** only the second of three criteria changes at matching inputs
- **THEN** only criterion 2 gets a fresh attempt and the report names the edit
- **AND** the second criterion retains its risk, route and role but requires a fresh outcome check
- **AND** criteria 1 and 3 retain their validated evidence

#### Scenario: the author adds a criterion
- **WHEN** the author posts `/fc criteria` with a sixth criterion
- **THEN** criterion 6 is exercised and 1 to 5 keep their results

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
- **THEN** a duplicate returns the recorded attempt and a competing comment cannot start against the reserved parent
- **AND** cancellation leaves the prior report in place and replaying the cancelled delivery starts no new attempt

#### Scenario: An edit targets a disabled surface
- **WHEN** the list includes a surface that the base manifest disables
- **THEN** the host rejects the whole correction before the runner can drop a row
