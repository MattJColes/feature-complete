# AGENTS.md

feature-complete proves a pull request works by running it. It is the runtime
companion to [lgtmaybe](https://github.com/MattJColes/lgtmaybe), by the same
author, and borrows its conventions.

## Current Stage: Specification

Nothing is implemented yet. The next piece of work is the specification pass
described in [`plan/spec-prompt.md`](plan/spec-prompt.md). Read it in full
before changing anything. It lists what to read in lgtmaybe, the decisions
already made, the deliverables and the definition of done.

That pass replaces this file with a full `AGENTS.md` modelled on lgtmaybe's:
What This Is, Non-Negotiables, Key Decisions, Architecture, Security Rules,
Conventions and Living Specs.

## Rules That Already Apply

- **Never run pull request code outside the sandbox,** and never give the
  sandbox a secret. The host shell (`fc`) holds tokens; the runner
  (`fc-runner`) and the sandbox never do.
- **Evidence or it did not happen.** A result with no attached evidence is
  unverified.
- **TDD, red, green, refactor,** as in lgtmaybe. Every task states its inputs,
  outputs and acceptance test.
- **Conventional commits** (`feat:`, `fix:`, `docs:`, `spec:`, `chore:`), so
  release-please can version the project.
- **Docs** follow lgtmaybe's `docs/how-to/write-docs.md`: written for an
  engineer new to the project, short sentences, Australian spelling, no em
  dashes.
