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

| Concept | Pi Durable (spec) | fcx on DBOS |
|---|---|---|
| Store | `openNodeSqliteStorage(file)` | `Config.DatabaseURL: "sqlite:<file>"` with the pure-Go driver (`modernc.org/sqlite`), no cgo |
| One run | one conversation | one workflow, ID = the [run key](../reference/glossary.md#run-key) |
| Idempotent start | `requestId` | `dbos.WithWorkflowID(runKey)` |
| Stage checkpoint | `defineTask` phase | one DBOS step that returns the stage's output |
| Model turn | committed entry | one step; its recorded response is returned on replay, so it is never billed twice |
| Read-only tool | `replay: "safe"` | step re-run when interrupted |
| Side-effecting tool | not replay-safe | two steps: an intent step records the process epoch, then an execute step whose body returns `interrupted` when that epoch is not the current one |
| Resume | `harness.resume()` | `dbos.Launch(ctx)` re-queues this executor's PENDING workflows of the same version, parents and children, before it returns |
| Crash loop cap | `settings.restartLimit` | `dbos.WithMaxRecoveryAttempts(n)`, default 5 here (DBOS default 100) |
| Runaway cap | `maxTurns` | `budget.max_turns` checked by the agent loop |
| Spend | `harness.usage()` | a usage ledger summed from recorded model steps |

**Run key.** `fc/1/<forge>/<host>/<repo>/<number>/<head_sha>` for a pull
request, and `fc/1/local/<repo_id>/<head_sha>/<worktree_digest>` for a local
diff. `repo_id` is a hash of the repo's root commit. `worktree_digest` hashes
the uncommitted diff and every untracked, non-ignored file, so a new edit or a
new file is a new run (`git diff HEAD` alone misses new files; the spike
found this). A fresh start of the same key after a version change appends
`/r/<n>` (see Application version).

**[Criterion](../reference/glossary.md#criterion) attempts.** The sandbox is not durable: a new CI machine has no
containers. Each boot gets an `epoch` ID. Each criterion runs as a child
workflow `<run key>/c/<n>/a/<attempt>` that records the epoch it started in.
After a resume on a new epoch, an unfinished attempt ends `interrupted`, and
the parent starts the next attempt from a clean page. Finished criteria keep
their results and evidence.

**Application version.** DBOS recovers only workflows of the same application
version, which it computes from the binary by default. `fc-runner` sets
`ApplicationVersion` to `<fc-runner version>+contract.<major>`, so a CI retry
on the same release resumes.

A different version does not start fresh on its own. The spike found that
`RunWorkflow` with the same ID returns the old PENDING workflow's handle, and
waiting on it blocks for ever, because no executor of the old version will
run it. So `fc-runner` looks the run key up before it starts
(`GetWorkflowStatus`):

- `SUCCESS` or `ERROR`: return the recorded result.
- `PENDING` under this version: `Launch` has already re-queued it; wait on it.
- `PENDING` under another version: cancel it and start `<run key>/r/<n>`,
  where `n` counts fresh starts. The report notes the restart.

**Side-effecting tools.** Each call is two steps. The intent step records the
arguments and the process epoch, a random ID made per process boot outside
DBOS. The execute step's body first compares the recorded epoch with the
current one; if they differ, the call began in a process that died, so it
returns `interrupted` without acting. A finished execute step is never re-run,
because DBOS returns its recorded output. The check sits inside the step body
because the workflow must call the same steps in the same order on replay.

**State location.** One SQLite database per run under `.fc/state/`: the `.db`
file and its `-wal` and `-shm` files. After a crash the state lives in the
`-wal` file, so CI caches the whole directory, never `*.db` alone. The cache
key is the pull request number and head SHA, the parts of the run key a
cache key can hold.

**Swap point.** `Runtime` exposes `Start`, `Step`, `ChildRun`, `Recoveries`, `Usage` and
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
- DBOS v1.10.0 needs Go 1.26 (its `go.mod`). That sets fcx's minimum Go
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
- Spike: [`spikes/durable-evidence/FINDINGS.md`](https://github.com/MattJColes/feature-complete/blob/main/spikes/durable-evidence/FINDINGS.md),
  run 2026-12-14 with go1.26.0, DBOS v1.10.0 and `modernc.org/sqlite`
  v1.62.0. Two SIGKILLs, one resume under the same ID, the side-effecting
  tool run once. Not tested: the recovery cap being hit,
  `WorkflowIDReusePolicyReject` and `ForkWorkflow`.
