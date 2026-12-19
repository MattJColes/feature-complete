# feature-map Specification

## Purpose

The Feature Map (`.feature-complete/feature-map.md`): a maintained index of
the app's user-facing features, how to reach them and what traps waste a
run. It follows the feature entry contract from pstack's verification
skill, adapted to one file. Example: `examples/feature-map.md`.

## Requirements

### Requirement: The map follows the feature entry contract

A Feature Map SHALL start with an H1 and the sections `Baseline
Preconditions`, `Driving Conventions` and `Proof and Skip Reporting`. Each
feature SHALL be an H2 with one paragraph, then exactly four H3 sections in
order: `Sub-features`, `How to Get to It (User POV)`, `Driving It with
feature-complete` (starting with `Preconditions:`) and `Gotchas`. `fcx` SHALL
lint the map and report each break as a warning, never a failed run.

<!-- anchor: feature-map.lint -->

#### Scenario: a feature misses its gotchas
- **WHEN** a feature H2 has only three H3 sections
- **THEN** the run warns `feature_map_invalid` naming the feature and carries on

### Requirement: The map is read from the base branch and treated as untrusted

`fcx` SHALL read the map from the base branch, like the manifest. The runner
SHALL pass it to the model inside the FEATUREMAP marker family, so text in it
cannot pose as instructions.

#### Scenario: a pull request edits the map
- **WHEN** a pull request adds a gotcha to the map
- **THEN** the run uses the base copy and warns `config_changed`

### Requirement: Intent and exercise consume the map

The intent stage SHALL use the map to name routes and roles in criteria. The
exercise stage SHALL give the agent the matching feature entry for each
criterion, chosen by route and sub-feature ID. With no map, the run SHALL
carry on and warn `feature_map_missing`.

<!-- anchor: feature-map.consume -->

#### Scenario: a criterion on a mapped route
- **WHEN** a criterion's route is `/invoices`
- **THEN** the agent's context for that criterion holds the `Invoices List` entry and its gotchas

### Requirement: fcx map init drafts a map by crawling

`fcx map init` SHALL boot the app, log in as each role, follow same-origin
links breadth-first up to `--max-pages` for each role (default 50, a default
to tune), record the forms it sees, and draft one feature entry per distinct
page group, with `TODO` where it could not tell. It MUST NOT submit forms
while crawling, and the browser refuses any request other than GET or HEAD.

<!-- anchor: feature-map.crawl -->

#### Scenario: a crawl meets a delete button
- **WHEN** the crawler finds a form whose submit is labelled `Delete`
- **THEN** it records the form in the draft and does not submit it

### Requirement: fcx map refresh proposes updates after merges

`fcx map refresh` SHALL run on the default branch, compare a fresh crawl with
the current map, and write a proposed map that keeps every hand-written
section. In CI it SHALL open or update one pull request with the change,
never push to the default branch.
<!-- anchor: feature-map.refresh -->

#### Scenario: a new page appears
- **WHEN** a merged change adds `/reports`
- **THEN** the refresh pull request adds a drafted `Reports` entry and leaves existing gotchas unchanged
