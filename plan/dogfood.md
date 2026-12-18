# Dogfood Log

Runs of `fcx verify` (then called `fc verify`) against a real model, with what each one found. The
numbers are single runs on one change, so treat them as anecdotes, not
benchmarks. A benchmark repo will replace them.

The `demo` workflow (`.github/workflows/demo.yml`) repeats these runs in CI
with the `OPENROUTER_API_KEY` repo secret. It runs `scripts/demo.sh` on each
sample app change listed in its matrix, puts each verdict in an annotation
and the job summary, and uploads the evidence as an artifact. Run it from
the Actions tab, or open a pull request that changes the demos.

## 2026-12-17: Demo Runs on Pull Request 74, and Why Runs Were not_runnable

**Setup.** As on pull request 72, with the annotations now naming a
`not_runnable` run's reason and quoting the end of its logs.

| App | Change | Expected | Verdict | Criteria verified | Calls | Time |
|---|---|---|---|---|---|---|
| invoices | `export` (seeded bug) | `failed` | `failed` | 10 of 13 | 73 | 4.1 min |
| notes | `search` (seeded bug) | `failed` | `failed` | 12 of 14 | 106 | 4.0 min |
| notes | `archive` (correct) | `verified` | `failed` | 20 of 22 | 232 | 11.0 min |
| shop | `discount-codes` (seeded bug) | `failed` | `failed` | 11 of 13 | 145 | 6.1 min |
| shop | `sort-products` (correct) | `verified` | `not_runnable` | none | none | none |

### What It Found

- **The `not_runnable` runs were a bug in the test audit.** The model's
  answer to the test mapping, which says which criteria the new tests
  cover, came back cut off ("the reply is not JSON: unexpected EOF") twice.
  That error failed the whole run, so the runner wrote no result and `fcx`
  reported `sandbox_unavailable`. Now a mapping answer that never fits its
  schema loses only the mapping: the suite and the revert check stand, and
  a `mapping-failed` finding says the tests were not mapped. The mapping's
  4096 output tokens may be too few for a large test file. That cap is a
  default to tune.
- **Both notes changes ran this time**, so on pull request 72 they most
  likely hit the same failure.
- **`notes/archive` failed on a bug in the HTTP tool, not in the app.** Its
  two failed criteria say a signed-out request answers 303 to `/login`. The
  app does that, but the HTTP tool followed the redirect and recorded only
  the sign-in page's 200, so no 303 could ever be seen. The tool now records
  a redirect without following it.
- **`notes/search` failed for the right reason**, 12 of 14 verified in 4
  minutes, against 0 of 19 in 25 minutes before the maps.

## 2026-12-17: Demo Runs on Pull Request 72, With Feature Maps

**Setup.** The `demo` workflow on pull request 72, with
`deepseek/deepseek-v4.1-flash` through OpenRouter. This was the first run
with a Feature Map in each demo app, the sharper descriptions, and the
criteria prompt that asks for one criterion per stated behaviour and only
named routes.

| App | Change | Expected | Verdict | Criteria verified | Calls | Time |
|---|---|---|---|---|---|---|
| invoices | `export` (seeded bug) | `failed` | `failed` | 7 of 12 | 75 | 4.2 min |
| notes | `search` (seeded bug) | `failed` | `not_runnable` | none | none | none |
| notes | `archive` (correct) | `verified` | `not_runnable` | none | none | none |
| shop | `discount-codes` (seeded bug) | `failed` | `failed` | 7 of 10 | 136 | 4.7 min |
| shop | `sort-products` (correct) | `verified` | `not_runnable` | none | none | none |

### What It Found

- **Both seeded bugs that ran were caught, for the right reason.** On
  `invoices/export` the four criteria that failed are the four that filter
  by date (`from`, `to`, both, and both on the range's ends). On
  `shop/discount-codes` the two that failed are the charge on the order,
  in the browser and over HTTP. No criterion used an invented route.
- **`shop/discount-codes` took 136 calls in 4.7 minutes**, against 228 calls
  in 8.2 minutes before the maps.
- **Three runs were `not_runnable` with no model named and no calls**, so
  they ended before the runner reached the model. The same changes reach
  the model when run locally with `scripts/demo.sh`. The annotations did
  not say why, so they now carry the reason and the end of fcx's stderr
  and the runner's log, to find out on the next run.

## 2026-12-16: Demo Runs on Pull Request 65, Then Feature Maps

**Setup.** The `demo` workflow on pull request 65, one run per change, with
`deepseek/deepseek-v4.1-flash` through OpenRouter and no Feature Map. It was
the first run with the shop app.

| App | Change | Expected | Verdict | Criteria verified | Calls | Time |
|---|---|---|---|---|---|---|
| invoices | `export` (seeded bug) | `failed` | `failed` | 8 of 11 | 74 | 4.3 min |
| notes | `search` (seeded bug) | `failed` | `failed` | 0 of 19 | 408 | 25 min, the time budget |
| notes | `archive` (correct) | `verified` | `partially_verified` | 14 of 16 | 249 | 12.8 min |
| shop | `discount-codes` (seeded bug) | `failed` | `failed` | 11 of 15 | 228 | 8.2 min |
| shop | `sort-products` (correct) | `verified` | `verified` | 1 of 1 | not recorded | not recorded |

### What It Found

- **Four of five verdicts were right**, but two of them for thin reasons.
- **`sort-products` got one criterion.** Its description names about eight
  behaviours a reviewer would check: the four choices, the default order,
  the URL, an unknown value, the API's order and its 400. The model folded
  them into one.
- **`notes/search` verified nothing.** It ran into the 25 minute budget
  with 408 calls, and most attempts reached `max_turns`. The verdict was
  `failed`, as expected, but not because the body-match criterion was
  shown to fail.
- **`notes/archive` came back `partially_verified`.** ac-10 was
  `check_disputed`: a failed check under a `verified` proposal. ac-3 ran out
  of turns.
- Release 0.1.1, since then, makes a `max_turns` criterion's reasoning count
  its tool calls, tool errors, rejected proposals and turns with no tool
  call, so the next run shows where the turns went.

### What Changed for the Next Run

- **Each demo app has a Feature Map**, at
  `testdata/apps/<app>/.feature-complete/feature-map.md`, so it is on the
  base branch. Each maps only what `main` has: the routes, the test users,
  the seed data and the traps found in the runs so far. For example, the
  invoices map says invoices are made with a form body on `POST /invoices`
  and that there is no `POST /api/invoices`. The notes map warns that
  `Sign out` ends a role's shared session. The shop map says how to carry a
  cart's `cart_id` over HTTP.
- **Two descriptions say more.** `invoices/export` now states the invoice
  date, the CSV's header and file name, and that `from` and `to` are
  inclusive and work alone. `shop/sort-products` lists each behaviour as
  its own bullet, as the other descriptions do. Its tie rule moved to the
  tests line, because no two seeded products share a price, so no run can
  show it. The seeded bugs and the expected verdicts are unchanged.
- The next demo run, on the pull request that adds the maps, is the
  comparison with the table above.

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

## Phase 2, invoices on a pull request

On 18 December 2026, adding `verify` to [the CSV fixture](https://github.com/MattJColes/feature-complete/pull/122)
started no verification before the three workflows were installed. The
fixture claims both ends of a date range work. Its new test only sums
an invoice and can pass on the base.

The [first Action run](https://github.com/MattJColes/feature-complete/actions/runs/50253482791/attempts/1)
used v0.17.0 and DeepSeek V4.1 Flash. The three-minute step timeout caught
criterion 8. The cache saved 232 KiB. The [second attempt](https://github.com/MattJColes/feature-complete/actions/runs/50253482791/attempts/2)
reported recovery 1, booted again and replayed the first seven criteria.
The interrupted child had already failed because it started before the
parent had a sandbox. Neither attempt posted a verdict.

A regression test kills the SQLite-backed runner during criterion 2.
It reproduced the same failure. The recovered child now waits until the
parent reaches that attempt. The test checks that criterion 1 keeps its
evidence and criterion 2 retries in the new sandbox.

A [fresh head on v0.18.0](https://github.com/MattJColes/feature-complete/actions/runs/50256207726)
failed verification. Both app tests passed. Seven of twelve criteria
verified. The estimate was US$0.087 for 104 model calls. Criteria 5, 6 and 7
failed under C2. The March export included the February and April invoices.
The new test also passed without the change.

Criterion 2 was a false failure. The HTTP evidence showed the correct
quoted filename. The model tried several substring checks, including an
unquoted filename. A failed check was enough for C2. Criterion 3 ran out
of turns. Neither result establishes another app bug.

The [post job](https://github.com/MattJColes/feature-complete/actions/runs/50257134332)
first tried the default branch's v0.19.0 image while it was still building.
The three installed workflows pin a published Action by commit.

After publication, [posting the same result](https://github.com/MattJColes/feature-complete/actions/runs/50257134332/attempts/2)
put a failed [check](https://github.com/MattJColes/feature-complete/runs/155014307849)
on the pull request head and left [one summary](https://github.com/MattJColes/feature-complete/pull/122#issuecomment-7835308338).
The tests line counted one new test passing without the change. The
inline revert finding landed on line 5 of export_test.go. The weak test
finding landed on line 6. The downloaded fc-report contained report.html
and the failed date check at evidence/ac-7/a1/t07-c2-check.json.

### Installed workflows

[PR 127](https://github.com/MattJColes/feature-complete/pull/127) ran the
original CSV change with the `verify` label. The [v0.19.0 run](https://github.com/MattJColes/feature-complete/actions/runs/50265489282)
estimated US$0.142. App tests passed. Verification failed under V4.
Criterion 5 failed under C2. Request ev-0115 returned all five rows
for March, including 10 February and 20 April. The filename check again
reported a false failure.

The [post job](https://github.com/MattJColes/feature-complete/actions/runs/50266526067)
and its second attempt left one [summary](https://github.com/MattJColes/feature-complete/pull/127#issuecomment-7836294508),
one inline finding and one [failed check](https://github.com/MattJColes/feature-complete/runs/155038056083).
Their IDs and contents matched. Both downloaded reports contained the
same files and bytes, including the failed checks for criterion 5.

[PR 128](https://github.com/MattJColes/feature-complete/pull/128)
edited the verify workflow. Post marked it untrusted and requested a
writer's approval. A writer's [command](https://github.com/MattJColes/feature-complete/pull/128#issuecomment-7836157656)
[started a run](https://github.com/MattJColes/feature-complete/actions/runs/50265686110).
Two faults followed. GitHub refused the acknowledgement with HTTP 403
when the job had read access to pull requests. The workflow now requests
write access for replies. The model proposed no criteria for the comment-only
edit. The runner emitted null, which the event validator rejected. It now
emits an empty array.

### Recovery on v0.19.1

[The timed job](https://github.com/MattJColes/feature-complete/actions/runs/50267977725/attempts/1)
stopped in criterion 9. A wall-clock timeout cannot select a criterion.
The SQLite process test covers the exact criterion 2 interruption.

[The rerun](https://github.com/MattJColes/feature-complete/actions/runs/50267977725/attempts/2)
restored the cache, reported recovery 1, booted again and finished.
Criterion 1 retained its first attempt from 09:40:12 to 09:40:21 UTC,
before the restart. All eleven files matched the [posted report](https://github.com/MattJColes/feature-complete/actions/runs/50269102768).
The failed verdict caught the seeded date bug. The app tests passed.
The result estimated US$0.051. The same summary comment now showed
the recovery. The gate and dogfood workflows remain pinned to v0.19.0
for the original comparison. That pin predates the recovery fix.
