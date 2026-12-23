# Phase 4 scale

## Why

Implementation can proceed while the team gate is open. Repeating a paid
sample after each change spends the budget before the features work together.
Keep routine regression checks close to each change and assess the complete
candidate once at the end.

## What Changes

- Start with bounded parallel criteria. Existing runs stay serial by default.
  Preserve durable attempt identities, evidence ownership and run budgets.
- Cover CLI and worker apps, remote sandboxes, headed drive and advisory
  fixes in the [task list](tasks.md). Add the relevant contract or trust
  boundary proposal before implementing each new interface.
- Keep complex, paid and human-led checks in [final acceptance](../../../plan/README.md#final-acceptance).
  An open gate still prevents a claim that the gate passed.

## Impact

Contract 4.5 adds optional `manifest.parallelism` to the run request.
Use the same trusted manifest source as other app settings. Values from
1 to 4 cap the number of app instances used for criteria. The default
is 1. The upper bound is a resource limit to tune. Shared model-written
replies require serial execution. Scoring rules and required CI stay the same.
