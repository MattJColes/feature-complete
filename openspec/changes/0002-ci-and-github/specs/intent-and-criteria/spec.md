## MODIFIED Requirements

### Requirement: Criteria post early and the author can correct them

`fcx` SHALL post the criteria as a sticky comment as soon as the
`criteria_proposed` event arrives, without waiting for the run, whenever it
holds a forge write token, as `fcx verify --pr --post` does. In CI the verify
job holds none, so the post job SHALL post the criteria in the summary. The
run MUST NOT wait for a reply. `/fc criteria` with an edited list SHALL rerun
only the changed or added criteria, marking them `edited_by_author`.

#### Scenario: the author fixes criterion 2
- **WHEN** the author replies `/fc criteria` with a new criterion 2
- **THEN** only criterion 2 is rerun and the others keep their results

#### Scenario: a CI run
- **WHEN** the verify job's runner emits `criteria_proposed`
- **THEN** nothing is posted until the post job runs, and the summary's criteria table is where the criteria first appear
