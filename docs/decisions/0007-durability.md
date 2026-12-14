---
description: How a run survives a dying CI runner - one durable workflow per run on DBOS with SQLite, keyed by the run key, behind an internal Runtime interface.
---

# 0007: Durability

- **Status:** accepted; supersedes the Pi Durable plan in the product spec;
  checked by the [spike](https://github.com/MattJColes/feature-complete/blob/main/spikes/durable-evidence/FINDINGS.md)
- **Date:** 2026-12-14

## Context

CI runners get pre-empted, time out and run out of disk. A run takes minutes
and spends model tokens. Starting again from nothing on every retry wastes
both and can repeat side effects such as a form submit.

The product spec chose Pi Durable (TypeScript). It commits model turns, tool
calls and state before showing them, keys submissions by `requestId`, marks
read-only tools `replay: "safe"`, and caps crash loops with
`settings.restartLimit` and `maxTurns`. [0010](0010-go-for-both-binaries.md)
moves `fc-runner` to Go, where Pi Durable cannot run.

What was read of Pi Durable, for the record: `@earendil-works/pi-durable`
1.10.0 (2026-12-11, repo commit `06725ec`, marked "Experimental. The API
changes without notice"). Confirmed names: `Harness.open(storage, { models,
registry, env }, context)`, `openNodeSqliteStorage(file)` from
`@earendil-works/pi-durable/storage/sqlite/node`, `defineTask`, `defineTool`
with `replay: "safe"`, `harness.resume()`, `requestId` deduplication on
`submit`, `harness.usage(context)`, `settings.restartLimit` (default 5) and
`maxTurns`. A custom `ExecutionEnv` sets `id` per container and implements
`exec()`, so routing `bash`, `read` and `write` into Docker was possible.

## Decision

Use **DBOS Transact for Go** (`github.com/dbos-inc/dbos-transact-golang`,
v1.10.0) with its SQLite system database, behind an internal `Runtime`
interface in `internal/runner/runtime`.

| Concept | Pi Durable (spec) | fc on DBOS |
|---|---|---|
| Store | `openNodeSqliteStorage(file)` | `Config.DatabaseURL: "sqlite:<file>"` with the pure-Go driver (`modernc.org/sqlite`), no cgo |
| One run | one conversation | one workflow, ID = the [run key](../reference/glossary.md#run-key) |
| Idempotent start | `requestId` | `dbos.WithWorkflowID(runKey)` |
| Stage checkpoint | `defineTask` phase | one DBOS step that returns the stage's output |
| Model turn | committed entry | one step; its recorded response is returned on replay, so it is never billed twice |
| Read-only tool | `replay: "safe"` | step re-run when interrupted |
| Side-effecting tool | not replay-safe | intent row written first; an interrupted call returns `interrupted` to the model and is never re-run |
| Resume | `harness.resume()` | `dbos.Launch(ctx)` recovers pending workflows for this executor and version |
| Crash loop cap | `settings.restartLimit` | `dbos.WithMaxRecoveryAttempts(n)`, default 5 here (DBOS default 100) |
| Runaway cap | `maxTurns` | `budget.max_turns` checked by the agent loop |
| Spend | `harness.usage()` | a usage ledger summed from recorded model steps |

**Run key.** `fc/1/<forge>/<host>/<repo>/<number>/<head_sha>` for a pull
request, and `fc/1/local/<repo_id>/<head_sha>/<worktree_digest>` for a local
diff. `repo_id` is a hash of the repo's root commit. `worktree_digest` hashes
the uncommitted diff, so a new edit is a new run.

**Criterion attempts.** The sandbox is not durable: a new CI machine has no
containers. Each boot gets an `epoch` ID. Each criterion runs as a child
workflow `<run key>/c/<n>/a/<attempt>` that records the epoch it started in.
After a resume on a new epoch, an unfinished attempt ends `interrupted`, and
the parent starts the next attempt from a clean page. Finished criteria keep
their results and evidence.

**Application version.** DBOS recovers only workflows of the same application
version, which it computes from the binary by default. `fc-runner` sets
`ApplicationVersion` to `<fc-runner version>+contract.<major>`, so a CI retry
on the same release resumes. A different version starts a fresh run under the
same key with `attempt` incremented.

**State location.** One SQLite file per run under `.fc/state/`, cached between
CI attempts with the run key as the cache key.

**Swap point.** `Runtime` exposes `Start`, `Step`, `ChildRun`, `Usage` and
`Close`. Nothing outside `internal/runner/runtime/dbos` imports DBOS. A plain
in-memory implementation backs unit tests.

## Consequences

- No Node runtime for the agent loop. Node still arrives with playwright-go's
  driver ([0012](0012-browser-automation.md)).
- The agent loop is ours to write. DBOS supplies the checkpoints and recovery,
  not a model harness. That is about 300 lines in the MVP plan.
- DBOS workflows must be deterministic: on recovery they must call the same
  steps in the same order. Every model call and every tool call is a step, so
  the loop is deterministic given recorded outputs. Clock reads and random IDs
  go through steps too.
- DBOS v1.10.0 needs Go 1.26 (its `go.mod`). That sets fc's minimum Go
  version.

## Sources

- Pi Durable README and CHANGELOG, `packages/durable` at
  <https://github.com/earendil-works/pi> commit `06725ec`, read 2026-12-14.
- DBOS Transact Go README and source at
  <https://github.com/dbos-inc/dbos-transact-golang> v1.10.0 (commit
  `a3d4f8c`): `dbos/dbos.go` (`Config`, `Launch`), `dbos/workflow.go`
  (`RegisterWorkflow`, `RunWorkflow`, `RunAsStep`, `WithWorkflowID`,
  `WithMaxRecoveryAttempts`, `_DEFAULT_MAX_RECOVERY_ATTEMPTS = 100`),
  `dbos/recovery.go`, `dbos/driver/sqlite`.
- Product spec, "Durability" (Claude doc, revision 24).
