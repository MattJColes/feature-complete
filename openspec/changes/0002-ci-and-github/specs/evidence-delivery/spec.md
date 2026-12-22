## MODIFIED Requirements

### Requirement: The Markdown summary follows a fixed shape

`report.md` SHALL start with `## feature-complete: <verdict> (<n> of <m>
criteria verified)`, then any reason, the criteria table, any inline
evidence, the tests line, a security line if supplied, the runtime line,
the warnings, the findings collapsed, where to find `report.html`, the model
and rule IDs, and a hidden `fc-run` marker. It MUST NOT show a cost, and MUST
fit the host's comment limit, dropping the least severe findings first.

<!-- anchor: evidence-delivery.markdown -->

#### Scenario: GitLab's note limit
- **WHEN** the rendered summary would exceed the host's limit
- **THEN** the findings block is cut and ends with a link to the full report

#### Scenario: a run that never booted
- **WHEN** the verdict is `not_runnable` with reason `boot_failed`
- **THEN** the summary names the reason and has no criteria table or findings block

#### Scenario: a security summary
- **WHEN** the result includes a security summary
- **THEN** Markdown, HTML and terminal reports show the route count if known, exclusions and skipped checks with reasons and any route
- **AND** only confirmed findings count as hits
- **AND** level `off` says the probe was disabled instead of reporting hits

#### Scenario: a local run with no probe
- **WHEN** `fcx verify` renders a local result with no security summary
- **THEN** the evidence line names `report.html` in the run folder, not the run's artifact, and there is no security line

#### Scenario: a store with URLs
- **WHEN** the evidence store returns URLs for criterion 2's preview and photo
- **THEN** the inline evidence shows both, each with its alt text, linked only to those URLs

#### Scenario: the artifact store
- **WHEN** a pull request's evidence store is `artifact`
- **THEN** the summary has no inline evidence and no image, and links to the bundle in text
