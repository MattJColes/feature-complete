---
description: Why feature-complete runs a pull request instead of reading it, what running it adds, what it cannot prove, and when a run is not worth it.
---

# Why Run the Code

!!! note "Design settled, code in progress"
    The design is settled in the decision records and the code is being
    built, so this page describes intended behaviour.

A pull request makes a promise: "the export now honours the date filter", or
"members can no longer see other accounts' invoices". Most of the checks
around a pull request never test that promise. This page explains the gap,
what running the code adds, and where running it stops helping.

## The Gap

Look at what usually happens before a merge:

- **CI** builds the code and runs the tests. It proves the tests pass. It
  does not prove the tests check what the pull request claims.
- **Static analysis and linters** read the code for known bad patterns. They
  never see the app run.
- **Code review**, by a person or by a tool such as
  [lgtmaybe](relation-to-lgtmaybe.md), reads the diff. A reviewer can spot a
  missing permission check. They cannot see a button that does nothing, or an
  endpoint that returns another user's rows only when the query string
  changes.

So a change can pass all three and still not do what it says. The tests were
written alongside the code, often by the same author or agent. They tend to
check what the code does, not what the pull request promised.

Nobody in that chain boots the app and tries the feature. Reviewers sometimes
do it by hand, but that is slow, varies by person and leaves no record.

## The Trust Pyramid

Lauren Tan (poteto) describes trust in a change as layers: the codebase,
static analysis, verification, prose and human review. Cost rises toward the
bottom. A human reading prose is the most expensive check, so the cheaper
layers should catch what they can first.

feature-complete sits on the verification layer. lgtmaybe covers static
analysis and the prose read of the diff, and it never runs pull request code
on purpose. feature-complete is the runtime half.

Its design follows a few of Lauren Tan's principles:

- **Verification is infrastructure.** "Done" means evidence, not a green
  build or an agent saying it checked.
- **Context engineering is the human's job.** The tool restates the intent
  first and lets the author correct it.
- **Give the agent a map of reality.** A [Feature
  Map](../reference/glossary.md#feature-map) tells the agent where features
  live and which traps to avoid.
- **Build the lever.** The [manifest](../reference/glossary.md#manifest) gives
  people and agents the same way to boot and drive the app.
- **Parallelism comes after trust.** One agent per pull request comes first.

## What Running the Code Adds

feature-complete restates the pull request as numbered
[criteria](../reference/glossary.md#criterion). It boots the head of the pull
request in a [sandbox](../reference/glossary.md#sandbox) and drives each
criterion through a browser, HTTP or a shell. Every step leaves
[evidence](../reference/glossary.md#evidence) a reviewer can open.

That catches things a diff read cannot:

- A UI change that renders but does nothing when clicked. The video shows the
  click and the unchanged screen.
- An API that returns another account's data. The security probe sends the
  same request as a second seeded user and records the response.
- A new test that passes with or without the change. The
  [revert check](../reference/glossary.md#revert-check) runs the new tests
  against the old source and flags any that still pass.
- A console error, a 5xx or an accessibility regression on a touched page. The
  [baseline sweep](../reference/glossary.md#baseline-sweep) records them even
  when no criterion asked.
- A visual change nobody mentioned. Base and head are photographed at each
  viewport and compared.

The result is a [verdict](../reference/glossary.md#verdict) backed by files.
A reviewer can watch the video instead of trusting a summary. Rules, not the
model, decide whether the evidence is enough
([0006](../decisions/0006-verdict-from-rules-over-evidence.md)).
[Evidence and verdicts](evidence-and-verdicts.md) explains how.

## What It Cannot Prove

Running the code proves less than it might seem. Keep these limits in mind
when you read a verdict.

- **It checks the criteria it wrote, and nothing else.** If the model misreads
  the pull request, it verifies the wrong thing well. That is why criteria post
  first and the author can correct them.
- **It cannot prove the absence of bugs.** A `verified` criterion means one
  path worked once, with seeded data, as one role.
- **It runs in a sandbox, not production.** There is no internet during the
  run phase ([0005](../decisions/0005-sandbox-has-no-secrets-and-closed-egress.md)).
  Third-party APIs must be stubbed, so a bug in the real integration stays
  hidden.
- **It says nothing about performance at scale.** One sandbox on a CI runner
  is not a load test.
- **The security probe is not a penetration test.** It probes only the routes
  the change added or modified, and only confirms what it can replay
  ([0013](../decisions/0013-security-probe-tooling.md)).
- **It cannot judge whether the promise was the right one.** A pull request
  that does exactly what it says can still be the wrong change.

[Trust and cost](trust-and-cost.md) covers where to rely on a verdict and
where to look harder.

## When It Is Not Worth Running

A run boots containers, drives a browser and spends model tokens. Some changes
give that work nothing to look at. Intake classifies each change before
anything boots:

- **Docs-only changes**, such as a README or a `docs/` folder.
- **Config-only changes** that do not alter what the app does at runtime.
- **Infrastructure-only changes**, such as a CDK stack or Terraform module.
  The sandbox cannot deploy them.
- **Library-internal changes** with no user-facing or API surface.

Each of these ends `not_applicable` with its reason, and no container starts.
Path rules decide first, and a cheap triage model decides only when the rules
cannot. A maintainer who disagrees can comment `/fc verify` to force a full
run.

Some repos are not worth it at all yet. If the app has no way to boot in a
container, or every feature depends on a live third-party service, there is
nothing to drive. Such a run ends `not_runnable` and names its reason.
[What it works with](what-it-works-with.md) lists which kinds of project fit
today and which come later.

Even for runtime changes, CI does not verify every push by default. A run
starts on a label, a path match or a slash command from someone with write
access. [Trust and cost](trust-and-cost.md) explains the triggers and the
budgets.

## Next

- [How a run works](how-a-run-works.md) follows one run from the pull request
  to the posted verdict.
- [Verify your first change](../tutorial/verify-your-first-change.md) walks
  through a local run.
