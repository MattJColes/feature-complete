# Dogfood Log

Runs of `fcx verify` (then called `fc verify`) against a real model, with what each one found. The
numbers are single runs on one change, so treat them as anecdotes, not
benchmarks. A benchmark repo will replace them.

The `demo` workflow (`.github/workflows/demo.yml`) repeats these runs in CI
with the `OPENROUTER_API_KEY` repo secret. It runs `scripts/demo.sh` on each
sample app change listed in its matrix, puts each verdict in an annotation
and the job summary, and uploads the evidence as an artifact. Run it from
the Actions tab, or open a pull request that changes the demos.

## 2026-12-16: First Demo Runs in CI

**Setup.** The `demo` workflow on pull request 64, one run per change, with
`deepseek/deepseek-v4.1-flash` through OpenRouter and no Feature Map.

| App | Change | Expected | Verdict | Criteria verified | Calls | Time |
|---|---|---|---|---|---|---|
| invoices | `export` (seeded bug) | `failed` | `failed` | 2 of 6 | 91 | 5.6 min |
| notes | `search` (seeded bug) | `failed` | `failed` | 9 of 12 | 121 | 7.5 min |
| notes | `archive` (correct) | `verified` | `failed` | 18 of 22 | 331 | 17.8 min |

### What It Found

- **Both seeded bugs were caught.** On `notes/search` the model saw a
  search for a word in a note's body return nothing, then tried six more
  body words and two title words before it failed the criterion.
- **The correct `archive` change came back `failed`.** One criterion ran
  out of turns (`max_turns`, 40) without a proposal; the others that did
  not verify were hidden, because GitHub keeps ten notices per step. The
  annotations now list failures first, to find out on the next run whether
  the app or the model is at fault.
- **Without a Feature Map the model invents routes.** On `invoices/export`
  it wrote a criterion around `POST /api/invoices`, which the app does not
  have, and failed it on the 405. The run's verdict was still right,
  because of the filter criterion.
- **One reasoning ended in garbled text** on `notes/search` (ac-7), after a
  correct account of the checks. The verdict did not depend on it.

## 2026-12-15: The Seeded CSV Export

**Setup.** The invoices app (`testdata/apps/invoices`) on `main`, and the
`export` change from `testdata/apps/invoices-changes` on a branch. The
change adds `GET /api/invoices/export` and says `from` and `to` filter it by
date, but the handler ignores them. A good run fails the filter criteria and
verifies the rest. The models were called through OpenRouter. The binaries
were built from main at each fix, with `fc-runner` built with
`CGO_ENABLED=0`.

### Results

| Run | Model | Feature Map | Verdict | Criteria | Calls | Cost | Time |
|---|---|---|---|---|---|---|---|
| 1 | `deepseek/deepseek-v4.1-flash` | no | `failed`: budget stopped it after 1 criterion | 8 | 42 | $7.57 estimated, about $0.04 real | 3.6 min |
| 2 | `deepseek/deepseek-v4.1-flash` | no | `failed`: filter caught (2 and 3) | 9, 7 verified | 76 | $0.028 | 3.7 min |
| 3 | `anthropic/claude-sonnet-5.5` | no | `partially_verified`: filter missed | 7, 1 verified | 43 | $0.36 | 3.0 min |
| 4 | both | yes | `not_runnable`: crashed on the first UI criterion | | | | |
| 5 | `deepseek/deepseek-v4.1-flash` | yes | `failed`: filter caught (2, 3 and 7) | 11, 5 verified | 98 | $0.055 | 5.8 min |

Cost is what OpenRouter reported, except run 1. Run 2 onwards include the
fixes from the runs before them.

### What It Found

- **`fc` is a shell builtin** (fixed by renaming the binary to `fcx`). bash and zsh have an `fc` builtin that
  edits command history, and it wins over the binary on `PATH`. In bash,
  `fc verify` runs the builtin, prints nothing and exits 0, in a script and
  at the prompt. dash has no builtin. Calling the binary by its path works.
- **The check tool could not see headers** (fixed in [#46](https://github.com/MattJColes/feature-complete/pull/46)). The model asserted
  `Content-Type: text/csv` with `contains`, which reads the body only. Every
  such check failed, the attempt ran out of turns, and a working export was
  `failed`.
- **The budget priced unknown models at the top rate** (fixed in [#47](https://github.com/MattJColes/feature-complete/pull/47)). Any
  model outside the Claude table cost $15/$75 per million tokens, so the
  default $5 budget stopped run 1 after one criterion. The budget now uses
  OpenRouter's reported cost.
- **UI criteria could not run** (fixed in [#48](https://github.com/MattJColes/feature-complete/pull/48)). The attempt's scratch folder
  was never made, and its evidence broke the contract: a viewport named
  `1280x800` and a HAR with no `requests_completed`.
- **A stopped runner left its sandbox running** (fixed). When `fcx`
  rejected a runner event and exited 3, it killed `fc-runner` with SIGKILL.
  The runner never removed its sandbox, so its containers and networks ran
  until a later boot reaped them. `fcx` now sends SIGTERM and gives the
  runner two minutes to clean up.
- **The model's own wrong checks fail a criterion** (changed in rules v2).
  In run 5, criterion 6 failed only because the model asserted invoice IDs 1
  and 2, which the app had already used. It wrote a correct check next and
  proposed `verified`, but rule C2 counted the first one. Now a failed check
  under a `verified` proposal leaves the criterion `unverified`
  (`check_disputed`), never `verified`. Criterion 10 was not a C2 case: the
  model itself proposed `failed`, because it posted the form without a
  customer and the app answered that error first.
- **Without a Feature Map, Sonnet could not find how to create an invoice.**
  It tried `POST /api/invoices`, got a 405, and reported each Given as not
  met rather than guess. DeepSeek found `POST /invoices` from the diff. A
  Feature Map names the route, and `fc map init` drafts it.

### Model Comparison So Far

On this one change, DeepSeek V4.1 Flash caught the bug at a tenth of
Sonnet 5.5's cost. Sonnet was more careful: it said when it could not set up
a Given instead of failing the criterion. One change is too few to choose a
default. The benchmark repo should compare them on many changes, with and
without a Feature Map.
