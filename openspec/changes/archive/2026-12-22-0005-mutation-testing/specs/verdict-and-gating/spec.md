## MODIFIED Requirements

### Requirement: The post job recounts the mutation score from its record

The post job SHALL recount `tests.mutation` from the mutation test result
item, with a timed-out mutant killed and a not-viable one not counted. It
MUST refuse a result whose counts differ, whose `mutant-survived` findings
do not match the record's survivors line for line, or that claims a run or
a survivor with no record.

<!-- anchor: verdict-and-gating.mutation-score -->

#### Scenario: a hidden survivor
- **WHEN** the result says `mutants 6/6 killed` and the mutation record holds one survived mutant
- **THEN** the post job refuses the result and its notice names the mutation check

#### Scenario: a skipped check
- **WHEN** `tests.mutation.ran` is false and the bundle has no mutation record
- **THEN** the post job accepts the result
