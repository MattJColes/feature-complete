---
description: What feature-complete sends to model providers, forges and evidence stores, what never leaves, who can open evidence, and how long it is kept.
---

# Data and Privacy

!!! note "Design settled, code in progress"
    The design is settled in the decision records and the code is being
    built, so this page describes intended behaviour.

A run reads your pull request, boots your app and records what it sees. This
page says what leaves the machine, to whom, what is
[redacted](../reference/glossary.md#redaction) first, and how long it lasts.

## Where Data Goes

A run talks to three kinds of outside service, and each gets something
different.

| Recipient | What it gets | Sent by |
|---|---|---|
| Model provider | Redacted pull request text, diff, page text, logs, new tests, photos for visual judgement | `fc-runner` |
| [Forge](../reference/glossary.md#forge) | The rendered report, criteria comment, check run and inline findings | `fcx` |
| [Evidence store](../reference/glossary.md#evidence-store) | Redacted evidence files: videos, photos, traces, HARs, logs | `fcx` |

A local run with `fcx verify` posts nothing, so only the model provider is
involved. With ollama or another model you host, nothing leaves your network
at all.

## What the Model Provider Sees

The model does the reading and judging, so most text passes through it.
Every block is redacted, then wrapped in its own marker family
([Security model](security-model.md)). The model may receive:

- **The pull request's intent:** title, body and commit messages.
- **The diff** of the change.
- **The [Feature Map](../reference/glossary.md#feature-map)** from the base
  branch, and the entry for each [criterion](../reference/glossary.md#criterion).
- **Page content** the agent reads, such as an ARIA snapshot of a page.
- **Tool results:** HTTP responses, command output and log excerpts from the
  sandbox.
- **New and changed tests:** their names and bodies, so the test audit can
  map them to criteria.
- **Visual changes:** base and head photos of a touched page, so the model can
  judge whether a difference was intended.
- **lgtmaybe findings** passed in as leads, when you run both tools.

Two things follow. First, the screens and data the model sees are the
sandbox's seeded data, not yours (see below). Second, the provider's own
terms decide how long it keeps a request. Pick a provider whose terms suit
your code, as you would for lgtmaybe. [Choose a model](../how-to/choose-a-model.md)
lists the options.

## What Never Leaves

- **Forge tokens and store credentials.** They stay with `fcx` and never reach
  `fc-runner` or the sandbox ([0001](../decisions/0001-split-along-the-trust-boundary.md)).
- **Model credentials.** They stay with `fc-runner` and never enter a
  container.
- **The repository as a whole.** The model gets the diff, the mapped tests and
  the Feature Map, not the full source tree.
- **Seeded passwords.** They are read inside the sandbox, treated as secrets
  by redaction, and kept out of every log, event and evidence file.
- **Cost figures.** Spend is recorded for budgets and never posted
  ([Trust and cost](trust-and-cost.md)).

## Fake Data Only

The app runs with seeded fake users and data. The manifest names each test
user's email and the environment variable that holds its fake password inside
the app container ([manifest](../reference/manifest.md)). The sandbox has no
route to your real databases or services during the run
([0005](../decisions/0005-sandbox-has-no-secrets-and-closed-egress.md)).

So every photo, video and HAR shows seeded data. That matters because
evidence is meant to be shared with reviewers, and on public repos with
anyone. Never seed the sandbox from a production dump. If you do, the
evidence carries real customer data wherever it is stored.

## Redaction

Text leaves `fc-runner` only after redaction
([0002](../decisions/0002-reuse-lgtmaybe-by-porting.md)). The patterns are a
Go port of lgtmaybe's secret patterns, in `internal/core/redact`. Each match
becomes `[REDACTED]`. The port catches these shapes:

- cloud and service keys: AWS access key IDs, OpenAI, GitHub, GitLab, Slack,
  Google, Stripe, npm and PyPI tokens, and Azure storage account keys
- JSON Web Tokens and their encrypted form
- PEM private key blocks, with one `[REDACTED]` per line so line numbers
  still line up
- values assigned to names like `api_key`, `token`, `client_secret` and
  `password`, quoted or bare, and `Authorization: Bearer` headers
- the password in a connection URL such as `postgres://app:secret@db`

Each test user's password is added as an extra secret for the run. Extra
secrets are replaced first, wherever they appear, even inside a longer word.

The port has to match lgtmaybe exactly, so a fix in one can be checked
against the other. A script runs lgtmaybe's own Python against more than
7,000 inputs and saves each input with its expected output in
`testdata/lgtmaybe/redact/`. The inputs are lgtmaybe's test cases, hand-written
edge cases and seeded random ones. The Go test requires the same
output, byte for byte. Go's regular expressions cannot express some of
lgtmaybe's patterns, so a small scanner does those. Every part of the port
runs in time linear in the size of its input, so a hostile log cannot stall a
run.

Redaction runs at two points:

1. **In `fc-runner`, before indexing.** HAR files, HTTP exchanges, logs and
   transcripts are redacted, and so is every block sent to the model.
   An `authorization` header shows as `[REDACTED]`.
2. **In the post job, before upload.** `fcx` runs redaction again, so a gap in
   the runner's pass is caught on the trusted side.

Each evidence item records its redaction result: `applied`, `not_needed` or
`failed`. A `failed` item is never uploaded and cannot verify a criterion.
That makes a redaction bug cost a pass, rather than leak a secret.

Redaction finds known secret shapes. It cannot know that a field in your app
is sensitive. Keep seeded data fake, and the question does not arise.

## Who Can Open Evidence

That depends on the evidence store ([0008](../decisions/0008-evidence-stores.md)):

- **The CI artifact** needs a signed-in user with read access to the repo.
  It is the default for private GitHub repos, so they get no inline media.
- **GitLab uploads** follow the project: on a private project only members
  can open them.
- **The `fc-evidence` branch** is public. It is refused on private repos.
- **S3, R2, GCS and Azure Blob** use [capability URLs](../reference/glossary.md#capability-url).
  The object is public, but its path holds a random 256-bit token and listing
  is off. Anyone with the link can open it, and nobody can guess it.

Capability URLs are not signed URLs. Keyless cloud credentials last about an
hour, and a signed link cannot outlive the credential that signed it. A
capability link lasts until the object expires. The trade is that a leaked
link exposes that run's evidence. So a bucket store on a private repo needs
`evidence.store.private_repo_ack: capability_urls` in the manifest. Without
it, the post job falls back to the artifact and warns.

## How Long It Lasts

These are defaults to tune, not measured needs:

| Where | Default | Set by |
|---|---|---|
| Bucket stores | 30 days | `evidence.store.ttl_days`, as a lifecycle rule `fcx doctor` checks |
| `fc-evidence` branch | 30 days | the post job prunes older run folders in the same push |
| CI artifact | 14 days | `retention-days` in the workflow |
| GitLab uploads | until the merge request is deleted | GitLab |
| Local runs | until you delete them | `.fc/runs/` and `.fc/state/` on your machine |

## Local Runs

`fcx verify` on your machine writes the reports and evidence under
`.fc/runs/` and posts nothing, unless you pass `--post` to `fcx verify --pr`.
The run's durable state sits in `.fc/state/`. Keep `.fc/` out of version
control, because evidence does not belong in the repo. The model calls still go to your
chosen provider, with the same redaction.

## The Docs Site

This documentation site runs no analytics, so there is no consent banner. No
decision record or spec adds usage telemetry to `fcx` or `fc-runner`, and the
probe tools run with their own telemetry off.
