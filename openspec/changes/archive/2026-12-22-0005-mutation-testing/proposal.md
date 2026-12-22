## Why

The revert check treats the whole change as one large mutant. It shows
whether the new tests notice the change at all, not which parts of it they
pin down. A boundary change (`>` to `>=`) or a dropped branch inside an
otherwise tested change can survive with a green suite, a passing revert
check and a clean lgtmaybe review.
[Issue 187](https://github.com/MattJColes/feature-complete/issues/187)
records the gap.

Mutation testing finds those lines, but it is slow. Running it on every
pull request would cost more than the bug classes it catches are worth on a
low-risk change. So it runs only on the lines the change touches, only on
changes lgtmaybe already rated as risky or whose repo asks for it, and
inside a fixed budget.

This is Phase 4 work. It needs the scale work (parallel workers or remote
sandboxes) to be affordable on real teams, and it waits for the Phase 3
gate to close so the test audit does not change while that gate is
collecting evidence.

## What Changes

- `fcx` reads lgtmaybe's risk level from its latest review summary on the
  head commit and passes it to `fc-runner` in the run request. Only a
  summary from the configured lgtmaybe author counts. A missing, stale or
  unreadable marker is `unknown`.
- A new manifest block, `tests.mutation`, sets the trigger (`off`, `risk`
  or `always`, default `risk`), a mutant cap and a time limit. Both limits
  are defaults to tune, not measured values.
- When the trigger fires, `fc-runner` builds a mutation tree from the head
  checkout and runs one adapter per language inside the sandbox: gremlins
  for Go, mutmut for Python and Stryker for TypeScript and JavaScript. It
  mutates only lines the diff adds or changes, and runs only the tests the
  audit mapped to criteria.
- Each surviving mutant on a changed line becomes a confirmed `medium`
  `tests` finding with rule `mutant-survived`. It cites the mutant, the line
  and the test run, like `suite-failed` and `revert-check-pass`. It never
  fails a run under the default `gate.fail_on: high`.
- When the budget runs out, the runner stops and reports the partial score.
- The mutation tools ship pinned with the release and are installed offline.
  No new egress host is opened.
- Contract 4.3 adds the risk level to the request and a `tests.mutation`
  summary to the result. Both are optional, so this is a minor bump.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `test-audit` adds the mutation check, its scope and its findings.
- `cost-and-budget` adds the risk trigger and the mutation budget.
- `forge-posting` adds reading lgtmaybe's risk marker.
- `run-contract` adds contract 4.3.
- `sandbox-hardening` adds the rule that mutation tools come from the
  release, never the network.
- `cli-and-local` runs again when the risk level changes.
- `verdict-and-gating` has the post job recount the mutation score.

## Impact

- **Cost.** A pull request with no risk marker, or a `low` or `medium` one,
  and the default `risk` trigger runs no mutants, builds no mutation tree
  and pulls no tools. It costs nothing extra. A triggered run adds sandbox
  minutes but no model calls.
- **Trust boundary.** The risk marker is read by `fcx`, which already holds
  the read token. `fc-runner` never talks to the forge. A forged marker in a
  review or comment by anyone other than the configured author is ignored. A forged
  `high` can only spend budget. A forged `low` cannot suppress the check,
  because only the configured author's summary is read.
- **Test-audit trees.** The mutation tree is a writable copy of the head
  checkout, beside the revert check's tree.
  [Issue 186](https://github.com/MattJColes/feature-complete/issues/186)
  proposes a forward check with its own tree. Whichever lands first sets
  the tree layout, and the other follows it (see `design.md`).
- **Bench.** feature-complete-bench scores verdicts today. A surviving
  mutant does not change the verdict under the default gate, so the bench
  needs a way to expect a finding rule as well as a verdict.
- **Release.** The release adds a pinned mutation tools image. Existing
  installations are unchanged until a run triggers mutation.
