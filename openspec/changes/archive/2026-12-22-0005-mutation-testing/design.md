## Context

The test audit runs the suite on the head build, maps new and changed tests
to criteria with the model, then runs the revert check: base source with
the head's new tests laid over it. Findings from executed runs are
confirmed `medium` `tests` findings. Under the default `gate.fail_on: high`
they inform the reader and leave the verdict to the criteria.

lgtmaybe ends every review summary with a hidden
`<!-- lgtmaybe-risk:<level> -->` marker, where the level is `low`,
`medium`, `high` or `critical`, and stamps the summary with the head SHA it
reviewed (`<!-- lgtmaybe-reviewed:<sha> -->`). Its risk-of-change docs say a
missing marker means the risk is unknown. Older summaries on the same pull
request can carry stale levels.

## Goals / Non-Goals

**Goals:**

- Find changed lines whose behaviour the pull request's own tests do not
  pin down, with executed evidence.
- Spend nothing on pull requests that did not ask for it and are not rated
  risky.
- Stop inside a budget and say how far the run got.

**Non-Goals:**

- A whole-repo mutation score. Only changed lines are mutated.
- Mutating test files, generated files or files outside the three supported
  languages.
- Changing the verdict rules. A surviving mutant is a finding, as a failed
  suite is.
- Asking the model to judge mutants. Survival is decided by running tests.

## Decisions

### 1. fcx reads the marker; fc-runner decides whether to run

`fcx` already holds the forge read token and reads the pull request
through the ported gateway. lgtmaybe can post its summary as a pull request
review (as the `lgtmaybe[bot]` app does on this repo) or as a comment or
note, so `fcx` reads both. It takes the newest review or comment written by
the configured lgtmaybe author that carries a
`<!-- lgtmaybe-reviewed:<sha> -->` stamp for the head SHA. It reads the one
risk marker from that summary and writes `risk: {level, source}` into the
run request. Anything else (no such summary, a stamp for another SHA, zero
or several risk markers, an unknown level) gives `unknown`. The stamp, not
a summary marker, identifies the summary: a review body carries no
`lgtmaybe-summary` marker.

The author defaults to `lgtmaybe[bot]`, and is set by
`tests.mutation.lgtmaybe_author` in the base branch manifest for repos that
run lgtmaybe under another login, such as `github-actions[bot]`. A forge
without a way to read reviews or comments does not implement
`SupportsRiskMarker`, and `fcx` sends `unknown`.

`fc-runner` combines that level with `tests.mutation.mode` from the
manifest. Keeping the decision in one function in `internal/core` lets the
runner report why it skipped, and keeps the forge out of the runner.

*Alternative considered:* reading the `risk/<level>` label lgtmaybe can
add. Rejected: labels are optional in lgtmaybe, anyone with triage access
can change them, and a label carries no head SHA, so it can be stale.

### 2. Changed lines only, with the runner as the final filter

The adapter gets the added and changed line ranges for each non-test
source file in the diff. Where the tool can limit itself to line ranges,
the adapter passes them in the tool's own form. Whatever the tool does,
`fc-runner` drops any mutant outside those ranges before counting or
reporting it. The filter in the runner is the rule; the tool's own filter
only saves time.

The spike in `spikes/mutation-tools/` settled each tool's part. Stryker
takes a line range (`--mutate file:start-end`). gremlins' `--diff` needs git
history the mutation tree does not have, so the Go adapter lists every
mutant with a dry run (`gremlins unleash --dry-run -o`) and the runner
filters the list. mutmut has no line filter and reports lines from the start
of each function, so the Python adapter runs a small helper in the
container that adds each function's first line.

### 3. Only the tests the audit mapped to criteria

The run uses the tests the mapping step tied to at least one criterion. If
the mapping failed (`mapping-failed`), it uses the new and changed tests
from the diff. If neither gives a test, the check skips with a reason.

The mapping also leaves a language with no mapped test when its tests
check a helper, not the entry point a criterion describes. The bench's
`mutation` suite showed this: its unit tests of `bulkDiscount` mapped to
none of the `GET /api/discount` criteria in five of six runs, so no mutant
ran. Such tests still decide whether the changed lines are tested, so in a
language with no mapped test the run uses that language's new and changed
tests, and a finding names them rather than criteria.

This narrows what a finding claims. A surviving mutant means "the tests
this pull request offers for these criteria do not notice this line
changing", not "no test in the repo notices it". The finding body says so,
because an older test outside the selection may still kill the mutant.

mutmut takes the tests as pytest node IDs and Stryker as `--testFiles`.
gremlins cannot run named tests, so Go runs the tests of the mutated
package. That set is wider and can only kill more mutants, so a Go finding
says the package's tests miss the line.

### 4. A writable mutation tree in the head image

Mutation tools rewrite source in place. The head build's root filesystem is
read-only, so the runner copies the head checkout to a mutation tree,
mounts it into a container from the head test image with the same
hardening and no network, and runs the adapter there. Task 61 changed how
the tree is made: the container copies the image's own working directory to
a volume, rather than mounting a copy of the checkout. The image's tree is
the head build, with what the build added, such as installed packages, and
its paths are the ones the tests already run from. The container is the
test service from a copy of the frozen compose model, with
`network_mode: none` and the tools and tree volumes added, so it keeps
every other part of the service's hardening.

### 5. Tools ship pinned with the release, installed offline

Run-phase egress is closed and the build allowlist belongs to the app, not
to us. So the release publishes a mutation tools image, pinned by digest
in `fc-runner`. It holds the gremlins binary, a wheelhouse for mutmut and an
offline npm cache for Stryker and its test runner plugins. The runner
mounts the needed part read-only and installs it into the mutation
container with no network (`pip install --no-index`, `npm install
--offline`). The image is pulled only when a run triggers mutation.

The spike found three constraints. gremlins needs Go 1.27 to build, so the
image builds it as a static binary that runs against any app Go version.
mutmut's wheelhouse holds compiled wheels, so it carries one set for each
Python minor from 3.10 to 3.14 and each architecture. Stryker must install
into the mutation tree, because its Vitest runner loads the app's own
Vitest, and it needs `ps`: an app image without it skips TypeScript and
JavaScript with that reason. Task 64 settled the runners. Stryker uses the
Vitest or Jest runner the image carries when the tree has that package,
and otherwise its command runner with `node --test` on the selected test
files. Node 24 runs TypeScript as it is, so an app with no test package
needs no plugin. Any other runner, such as Mocha, skips TypeScript and
JavaScript with its name. Stryker lists no mutants without running them,
so the list runs each mutant against `true`, which reports every mutant
and its place in milliseconds. A dry run with the real runner then checks
the selected tests pass on the unmutated tree.

Task 60 settled the rest ([ADR 0016](../../../../docs/decisions/0016-mutation-tools-in-a-pinned-image.md)).
The image is published by its own workflow on `main`, not by GoReleaser,
because `fc-runner` must pin a digest that exists before it is built. Each
Python minor has its own hashed lock, because pip reads a lock's markers
for the Python it runs on. npm's cache also holds the registry documents an
offline `npm install` needs, resolved as of a fixed date so the offline
install asks only for the locked versions. npm writes to its cache, so the
install copies it to scratch first.

*Alternative considered:* installing tools through the build proxy.
Rejected: it would add package hosts to every repo's allowlist, and the
version would float.

### 6. Budget: a mutant cap and a time limit

`tests.mutation.max_mutants` (default 40) and `tests.mutation.timeout`
(default `300s`) are both defaults to tune. The runner orders mutants by
path, line and operator so a re-run picks the same ones, and runs the
first `max_mutants`. It runs them in batches and records each finished
batch: one mutant per gremlins run (`--mutant <ID>`), one name per mutmut
run and one mutant's place per Stryker run (`--mutate file:line:col-line:col`).
A Stryker run at a place also reports the mutants nested in it, so the
helper keeps each report in the mutation volume and a later mutant there
reads its result from it. A Go batch also pays one
coverage pass, about 6 seconds on the spike's tiny package. Recording each
batch means a run stopped by the timeout or by `budget.max_minutes` keeps
what it finished. The time limit is the smaller of `timeout` and the run's
remaining minutes. A stopped run reports `partial: true`, the counts so
far and the stop reason.

### 7. Durability: one safe step per batch

A batch changes only the throwaway mutation tree, so it is replay class
`safe`. Each batch is a durable step. On resume, finished batches replay
their recorded results and the rest run inside the remaining budget. Each
batch is one mutant. The check's start and each batch record the time
they finished, and every decision to stop reads those times, so a
resumed check stops where the first one would have stopped. A mutant cut
off by the time limit counts as not run, never as killed.

## Risks / Trade-offs

- **Tool fit.** mutmut and Stryker install into the app's own runtime, so a
  Python or Node version the pinned tool does not support skips that
  language with a reason. → The tools image lists the versions it supports,
  and the skip reason names the mismatch.
- **Equivalent mutants.** Some mutants cannot change behaviour, so they
  survive any test. → Each finding shows the mutation so a reviewer can
  dismiss it, and findings stay `medium`.
- **Flaky tests** can kill or spare a mutant by chance. → A mutant counts
  as killed only when its tests fail and the same tests passed on the
  unmutated tree in the same run.
- **Timing.** lgtmaybe may post after `fcx` starts. → The marker is then
  `unknown`, and a later `/fc verify` picks it up. The run key leaves the
  risk level out, so `fcx` treats another risk level like another budget:
  it does not reuse the finished run and runs again.

## Migration Plan

Additive. Contract 4.3 adds two optional fields, and the manifest block is
optional with a default that runs nothing without a risk marker. Rollback is
`tests.mutation.mode: off`.

## Open Questions

- Whether `critical` should raise the mutant cap. Default: no, one cap for
  both levels until the bench shows the cost.
- Whether a local `fcx verify` should accept a risk level by flag. Default:
  no; local runs use `mode: always` in the manifest.
