---
description: Why feature-complete runs your change instead of reading it, what that catches, what it cannot prove, and which changes it skips.
---

# Why Run the Code

A change makes a promise: "the export now honours the date filter", or
"members can no longer see other accounts' invoices". Most checks before a
merge never test that promise. feature-complete does, by booting your app and
trying the feature.

## The Gap

Look at what usually happens before a merge:

- **Tests** prove the tests pass. They do not prove the tests check what the
  change claims. Tests written alongside the code tend to check what the code
  does, not what was promised.
- **Linters and static analysis** read the code for known bad patterns. They
  never see the app run.
- **Code review**, by a person or a tool, reads the diff. A reviewer can spot
  a missing permission check. They cannot see a button that does nothing.

So a change can pass all three and still not do what it says. Nobody in that
chain boots the app and tries the feature. A reviewer might do it by hand, but
that is slow and leaves no record.

## What Running the Code Adds

feature-complete restates your change as numbered
[criteria](../reference/glossary.md#criterion). It boots the change in a
[sandbox](../reference/glossary.md#sandbox) on your machine and drives each
criterion through a browser, HTTP calls or a shell command. Every step leaves
[evidence](../reference/glossary.md#evidence) you can open.

That catches things a read of the diff cannot:

- **A UI change that renders but does nothing.** The video shows the click
  and the unchanged screen.
- **An API that answers wrongly.** The recorded HTTP exchange shows the
  status and body it really sent.
- **A new test that passes with or without the change.** The
  [revert check](../reference/glossary.md#revert-check) runs the new tests
  against the old source and flags any that still pass.
- **A console error, a failed request or an accessibility problem** on a page
  the change touches. The [baseline sweep](../reference/glossary.md#baseline-sweep)
  records these even when no criterion asked.
- **A visual change nobody mentioned.** The sweep photographs each touched
  page on the base and on your change, and compares them.

The result is a [verdict](../reference/glossary.md#verdict) backed by files.
You can watch the video instead of trusting a summary. Fixed rules, not the
model, decide whether the evidence is enough.
[Evidence and verdicts](evidence-and-verdicts.md) explains how.

## What It Cannot Prove

Running the code proves less than it might seem. Keep these limits in mind
when you read a verdict.

- **It checks the criteria it wrote, and nothing else.** If the model
  misreads your change, it verifies the wrong thing well. Read the criteria
  first. `fcx criteria` prints them without booting anything.
- **It cannot prove the absence of bugs.** A `verified` criterion means one
  path worked once, with seeded data, as one user.
- **It runs in a sandbox, not production.** The app has no internet while it
  runs, so third-party services must be local fakes. A bug in the real
  integration stays hidden.
- **It says nothing about performance at scale.** One sandbox on one machine
  is not a load test.
- **It cannot judge whether the promise was the right one.** A change that
  does exactly what it says can still be the wrong change.

[Trust and cost](trust-and-cost.md) covers where to rely on a verdict and
where to look harder.

## Changes It Skips

A run boots containers, drives a browser and spends model tokens. Some changes
give that work nothing to look at. Before anything boots, feature-complete
sorts the change by its file paths:

- **Docs only**, such as a README or a `docs/` folder.
- **Repository tooling only**, such as CI or lint settings.
- **Infrastructure as code only**, such as a CDK stack or a Terraform module.
  The sandbox cannot deploy it.

When the change touches code, a short model call decides whether anything a
user or client could see has changed. If not, the change is library
internal. Each of these ends `not_applicable` with its reason, and no
container starts.

Some projects do not fit at all yet. If the app cannot boot in Docker, or
every feature needs a live third-party service, there is nothing to drive.
Such a run ends `not_runnable` and names its reason.
[What it works with](what-it-works-with.md) lists which projects fit.

## Next

- [How a run works](how-a-run-works.md) follows one run from your branch to
  the verdict.
- [Verify your first change](../tutorial/verify-your-first-change.md) walks
  through a run on a sample app.
