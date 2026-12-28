---
description: What happens when you run fcx verify, stage by stage, from reading your branch to the verdict, and what happens when a run is interrupted.
---

# How a Run Works

`fcx verify` turns the change on your branch into a
[verdict](../reference/glossary.md#verdict) backed by
[evidence](../reference/glossary.md#evidence). Everything runs on your
machine. This page follows one run from start to finish.

```mermaid
flowchart TD
  A[Your branch] --> B[Read the change and the manifest]
  B --> C[Intake]
  C -->|docs, tooling, infra or library only| NA[not_applicable]
  C --> D[Intent: numbered criteria]
  D --> E[Boot: build, start, health, setup, log in]
  E -->|a step fails| NR[not_runnable]
  E --> F[Baseline sweep of touched pages]
  F --> G[Exercise each criterion]
  G --> H[Test audit and revert check]
  H --> I[Verdict rules]
  I --> J[Reports under .fc/runs/]
```

## Two Processes

A run uses two programs. `fcx` is the one you call. It reads your repository,
starts `fc-runner`, shows progress and writes the reports. `fc-runner` talks
to the model, boots your app in the [sandbox](../reference/glossary.md#sandbox),
drives it and records evidence.

`fcx` starts `fc-runner` with a short list of environment variables, never
your whole environment. The runner gets the credentials of the model
provider you chose and the basics a process needs, such as `PATH`, `HOME`,
proxy settings and `DOCKER_HOST`. Every other token and key in your shell is
dropped. [Security model](security-model.md) explains why.

## Where fc-runner Runs

`fc-runner` reaches the app and the browser at their addresses on the
sandbox's internal Docker network. Where it runs depends on whether your
machine can route to that network:

- **On Linux, beside `fcx`.** The host can reach a container on an
  internal network, so `fcx` starts `fc-runner` as a process.
- **On a Mac, in the release image.** Docker Desktop, OrbStack and Colima
  run containers in a VM the Mac cannot route into. So `fcx` starts
  `fc-runner` in a container of `ghcr.io/mattjcoles/feature-complete`, at
  `fcx`'s own version. That container joins each run network the sandbox
  makes, and leaves it before the network is removed.

In the container, `fc-runner` gets the Docker socket and the run folder,
mounted at the same path as on the host. So every path it hands Docker,
such as the checkout a compose file builds from, means the same to the
engine. It publishes no port. `FC_RUNNER=host` or `FC_RUNNER=container`
picks the mode by hand. In `remote` mode, the runner and sandbox share a
trusted Linux host. The run folder must have the same path on both machines.
See [Use a remote Docker engine](../how-to/run-on-a-mac.md#use-a-remote-docker-engine).

CI that runs `fcx` itself in the release image works the same way:
`FC_SELF_CONTAINER` names that container, and `fc-runner` beside `fcx`
joins it to each run network.

## Progress and the Result

While it runs, `fc-runner` reports progress to `fcx` one line at a time.
`fcx` checks each line, and stops the run with an error that quotes any line
that breaks the format. When the runner finishes, `fcx` checks its result
file before writing the reports. A runner that crashes without a result gives
a `not_runnable` result with reason `sandbox_unavailable`, and the last lines
of its log say why.

## Reading the Change

`fcx verify` compares your branch with the point where it left its base. The
base defaults to `origin/HEAD`, then `origin/main`, `origin/master`, `main` and
`master`; `--base` picks another. The change is every commit since that point.
With `--working`, it also includes uncommitted edits and untracked files.

Locally your commit messages are the change's description. The model reads
them to learn what the change promises, so a clear commit message gives
clearer [criteria](../reference/glossary.md#criterion).

`fcx` reads the [manifest](../reference/glossary.md#manifest) and the
[Feature Map](../reference/glossary.md#feature-map) from the base, not from
your branch. So a change cannot alter how it is booted or checked. If your
head commit's manifest or Feature Map differs from the base's, the run uses
the base copies and warns `config_changed`. An edit you have not committed
counts only with `--working`. To try an edit, or a manifest the base does not
have yet, pass `--use-head-manifest`. It reads both files from your head
commit, or from your working tree with `--working`. With no manifest at all,
the run ends `not_runnable` with reason `no_manifest`.

## Intake

Intake sorts the change by its file paths. A change that touches only docs,
only repository tooling such as CI and lint settings, or only infrastructure
as code ends `not_applicable` with reason `docs_only`, `config_only` or
`infra_only`. No model is asked and no container starts.

When the change touches code, paths cannot tell a visible change from an
internal refactor. A short model call decides. If nothing a user or client
could see has changed, the run ends `not_applicable` with reason
`library_internal`. [What it works with](what-it-works-with.md) explains why
infrastructure is out of scope.

## Intent

The intent stage restates the change as numbered criteria in Given, When,
Then form. The model reads the commit messages, the diff and the Feature Map,
each [redacted](../reference/glossary.md#redaction) first. Each criterion
names a [surface](../reference/glossary.md#surface) (`ui`, `api` or `cli`), a
risk and whether your description stated it or the model inferred it.
The model is asked for one criterion per behaviour your description states,
so a sentence that names a default and an error case gives two or more. Each
criterion starts at a page or endpoint that your description, the diff or
the Feature Map names.
[Evidence and verdicts](evidence-and-verdicts.md#criteria) shows an example.

`fcx criteria` runs this stage on its own. It boots nothing, so it is a cheap
way to see what feature-complete thinks your change does.

## Outside Calls

The runner starts a [gateway](../reference/glossary.md#gateway) before the
app. It reads [fake files](../how-to/fake-outside-calls.md) from the head
and records which ones answer requests during the run.

## Boot

Boot has two network phases. First `app.build` builds your images. The build
may reach only the hosts in `egress.build`, through a proxy that refuses
everything else. Then `app.start` brings up the app and its services on a
Docker network with no route out.

The runner polls `app.health` until it answers 2xx or `app.boot_timeout`
passes. Then it runs each `setup` command in order, such as migrations and
seeding. Last, it logs in once as each test user in `auth.users`. Each
password is a seeded fake that the runner reads inside the sandbox, and it
never appears in any output.

If any step fails, the run ends `not_runnable` with reason `boot_failed`. The
result names the step, its exit code and the last 200 lines of its output.

## Baseline Sweep

The [baseline sweep](../reference/glossary.md#baseline-sweep) visits each
page and endpoint the change touches. It records console errors, failed
requests, 5xx responses, server log errors and accessibility violations. It
also photographs each page at each viewport, on the base and on your change. A
visible difference the change does not explain becomes a low
[finding](../reference/glossary.md#finding).

A 5xx is a `high` finding, which fails the run. But the bug may be older
than your change. So the sweep asks the base build for the same page or
request. If base answers 5xx too, the finding is kept as `low`, unconfirmed
and `pre-existing`, and it cannot fail the run. The base build boots at most
once for this and the photos together.

A broken base never throws away what the sweep found on your change. If the
base build does not boot, or cannot show a page, the sweep skips only the
checks that needed it. A 5xx it could not check stays `high`. A photo it
could not compare finds no change. A `base_photos_missing`
[warning](../reference/glossary.md#warning) says how many checks were
skipped and why. Base photos already in the cache are still compared.

## Exercise

Each criterion runs as an attempt. The attempt gets a fresh browser, logged
in as the criterion's user, with video and tracing on. An agent works
through the criterion until it proposes `verified`, `failed` or `unverified`,
or reaches `budget.max_turns`.

The agent has four tools:

- `browser` navigates, clicks, fills forms, takes photos and reads the page.
- `http` sends one request to the app and records the exchange.
- `shell` runs one command, with no shell to parse it, in a fresh
  container of the service `surfaces.cli` names. The container is made for
  that command and removed when it exits. It shares the app's network and
  volumes, but not the running app's processes or scratch files.
- `check` asserts a condition over what the attempt recorded, such as a
  response status or text on the page.

A `ui` attempt's recording becomes an MP4 video and a short preview through
ffmpeg. Without ffmpeg the attempt still runs. It keeps its photos, trace and
request log, has no video, and the result warns `evidence_dropped`.

Each tool refuses any origin but your app's. That
[target lock](../reference/glossary.md#target-lock) lives in code, so nothing
a page says can move it. Every file a tool writes is redacted, hashed and
listed in `evidence/evidence.json`.

## Test Audit

If the manifest sets `tests.command`, the
[test audit](../reference/glossary.md#test-audit) runs your test suite in the
sandbox. It finds the tests your change added and maps them to criteria. The
[revert check](../reference/glossary.md#revert-check) then runs those new
tests against the base source. A new test that still passes does not test the
change. The [forward check](../reference/glossary.md#forward-check) does
the reverse. It runs the base versions of the tests your change edited or
deleted against your source. An edited test that no criterion explains, or
a deleted test that fails, becomes a finding. If the model's answer about
which criteria the tests cover does not fit its schema, the run keeps the
suite and revert check results. A `mapping-failed` finding says the tests
were not mapped.
[Evidence and verdicts](evidence-and-verdicts.md#test-audit) has the detail.

## Verdict and Reports

The model proposes a status for each criterion. Fixed rules then read the
recorded evidence and decide. They can keep the proposal or move it away
from `verified`, never towards it.

`fcx` writes the result under `.fc/runs/<run id>/`, or the folder you pass to
`--output`:

- `run-result.json`, the full result;
- `report.md` and `report.html`, the reports to read;
- `evidence/`, every recorded file and its index.

It exits with a code that follows the verdict: 0 for `verified` or
`not_applicable`, 1 for `failed`, 2 for `not_runnable`. `partially_verified`
exits 1 unless `gate.partial` is `pass`. Exit code 3 means `fcx` itself failed.
[Read a report](../how-to/read-a-report.md) walks through the output.

## Budgets

A run stops starting new work when it reaches `budget.max_minutes` or
`budget.max_usd`. It still finishes the verdict with the evidence it has, and
skips the test audit. Criteria it never started end `unverified`, and the
result warns `budget_exhausted`. [Trust and cost](trust-and-cost.md#budgets)
covers the limits.

## If a Run Is Interrupted

Press Ctrl-C once and `fcx` asks the runner to stop. The runner removes the
sandbox's containers, volumes, images and networks, then exits. It waits up to
90 seconds for that, and `fcx` waits up to two minutes for the runner. Both
are defaults to tune. A second Ctrl-C quits at once.
Either way the run has no verdict, so `fcx` writes no result. It exits 3 and
says the run was interrupted.

The same goes for a runner that crashes part way through the run, from a panic
or a kill `fcx` did not send. `fcx` writes no result, exits 3 and says the
runner crashed, so the next run resumes rather than starting again.

A run that is killed outright leaves its sandbox behind. Every resource the
sandbox makes is labelled with when it was made and how long it may live. The
next boot removes any that are past that age, and never touches a resource
without the label.

Each run keeps its resume state inside its run folder. Run the same
`fcx verify` again on the same commit, and the run picks up where it stopped.
When it picks up a run that stopped part way, from a Ctrl-C or a crash, `fcx`
says so and counts the recoveries:

```text
fcx: resumed after a crash (recovery 1)
```

The result's `resumed` field holds the same count. A Ctrl-C counts as a
recovery too. On resume:

- Finished stages and model calls return their recorded output, so you do not
  pay for them twice.
- The sandbox does not survive, so the runner boots the app again and starts
  the unfinished criterion afresh.
- An action that changes the app, such as a form submit, is never repeated
  blind. If it was in flight when the run died, the agent is told it was
  interrupted. Even in a fresh sandbox, the agent can only observe and
  check that criterion, then propose a result. Other criteria can still act.
- After 5 recoveries (a default to tune), the run ends `not_runnable` with
  reason `sandbox_unavailable` instead of trying again. Stopping the same run
  with Ctrl-C 5 times reaches the limit too.

A run that already finished returns its recorded result. A new commit, or an
edit with `--working`, is a new run. To run the same commit again from
scratch, delete its run folder. A run that ended `not_runnable` is the
exception. Its cause, such as a missing key, is usually fixed without a new
commit, so `fcx` clears its result, evidence and resume state and runs it
again.

## Recovery in GitHub Actions

The verify job restores the database, its write-ahead log and the
evidence together. A fresh sandbox boots for unfinished work. The
[summary](../how-to/verify-pull-requests-in-github-actions.md#re-run-a-verify-job)
shows how often the run resumed. The post job sees only the checked
result and its evidence.

## Next

- [Evidence and verdicts](evidence-and-verdicts.md) explains how the rules
  decide.
- [Security model](security-model.md) explains how the sandbox contains your
  change's code.
