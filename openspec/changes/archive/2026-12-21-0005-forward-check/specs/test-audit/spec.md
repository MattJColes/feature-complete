## ADDED Requirements

### Requirement: The forward check runs edited and deleted tests' base versions on the change

With a base checkout, the runner SHALL boot a build-only tree of head source plus base versions of edited and removed test files, and run only the edited and deleted tests. A base test that fails while its head version passes SHALL be `info` when a criterion asks for the new behaviour, else `medium` rule `test-edited-to-pass`. A deleted test that fails SHALL be `medium` rule `deleted-test-fails`. A tree that does not build, or a run where none ran, SHALL skip with a reason.

#### Scenario: an assertion edited to match a wrong total
- **WHEN** the change breaks the invoice total and edits `TestTotalSums` to expect the wrong total, and no criterion asks for it
- **THEN** a confirmed `medium` `test-edited-to-pass` finding points at the test and cites the forward check's test report

#### Scenario: an expectation the description asks for
- **WHEN** the same edit comes with a criterion that asks for the new total
- **THEN** the finding is `info` with rule `test-edited-as-described` and names that criterion

#### Scenario: a deleted test
- **WHEN** the change deletes a test that fails on head source
- **THEN** a `medium` `deleted-test-fails` finding points at the test on the base side of the diff
- **AND** a deleted test that passes raises nothing

#### Scenario: one diagnosis for an edited test
- **WHEN** an edited test passes on base and its base version fails on head
- **THEN** its `revert-check-pass` finding is dropped for the forward check's

#### Scenario: the criteria check never fits its schema
- **WHEN** the model's answer about the edited tests does not fit its schema after the retry
- **THEN** each edit stays a `medium` `test-edited-to-pass` finding that says the criteria were not checked

#### Scenario: nothing to check
- **WHEN** the change edits and deletes no tests
- **THEN** the result has no `forward_check` and no tree is booted
