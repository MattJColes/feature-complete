# Phase 4 implementation

Start at 81. Use one pull request per task, beginning with a failing test.
Keep automatic checks and review on each PR. Move complex or human-led
acceptance work to the [final checklist](../../../../plan/README.md#final-acceptance).
A deferred check stays open until its evidence is recorded.

## Parallel criteria

- [x] 81. Exercise the serial default with a deterministic runner fixture. Check attempt IDs, evidence ownership, report order and resume after one completed criterion. Reuse existing coverage where it already proves these behaviours.
- [x] 82. Isolate concurrent attempts. Test two criteria writing the same app record and evidence filename. Keep execution serial where isolation is unavailable.
- [x] 83. Bound active criteria and preserve one run budget. Use a blocking fake at the runtime boundary to prove the limit, reversed completion order, cancellation and resume under the race detector.
- [x] 84. Expose opt-in parallelism through the trusted configuration after specifying the contract. Reject invalid limits and verify an unchanged manifest still runs serially.

## Other Phase 4 features

- [x] 85. Exercise CLI-only apps end to end through the existing shell path. Check transcripts and exit status without a browser, sweep or health endpoint.
- [x] 86. Specify worker completion and evidence. Test one completed job, a duplicate delivery and a timeout with a local fixture.
- [x] 87. Specify the remote sandbox boundary and implement it behind the sandbox port. Test boot, loss, resume and cleanup with a fake service before using a remote environment.
- [x] 88. Implement headed `fcx drive` inside the run network per [decision 25](../../../../docs/decisions/open-questions.md). Test loopback-only access and cleanup before exposing the command.
- [x] 89. Add advisory fix suggestions linked to recorded evidence. Test that a missing or incorrect suggestion cannot edit the checkout or change a verdict.

Fold each implemented requirement into its living spec with its anchor.
Record outstanding checks in the plan before archiving this change.
