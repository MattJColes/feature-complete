---
description: What a feature-complete run sends to your model provider, what stays on your machine, how redaction works, and how to keep evidence free of real data.
---

# Data and Privacy

A run reads your change, boots your app and records what it sees. This page
says what leaves your machine, what is
[redacted](../reference/glossary.md#redaction) first, and what stays on disk.

## What Leaves Your Machine

A local check can contact these services:

- **Your model provider.** `fc-runner` sends it redacted text and a few
  photos, listed below. With ollama or another model you host, this stays on
  your network too.
- **The build's package hosts.** While your images build, the build may
  reach the hosts you list in `egress.build`, such as a package registry.
  Docker also pulls the images the run needs.
- **Your code host.** A remote pull request lookup reads the change from
  its host. CI can upload reports and post comments and checks.
- **A remote Docker engine**, if configured, can read the shared checkout,
  model credentials, run state and evidence. Use only a [trusted host](../how-to/run-on-a-mac.md#use-a-remote-docker-engine).

A local `fcx verify` on your branch keeps reports on disk by default.
Neither program sends usage telemetry.

A build script can reach every host you list in `egress.build`, not only to
download. So list only the registries the build needs.

## What the Model Provider Sees

The model reads your change and judges what it sees, so most text passes
through it. Every block is redacted, then wrapped as untrusted data
([Security model](security-model.md#prompt-injection)). The model may
receive:

- **Your description:** commit messages or the pull request title and body.
- **The diff** and the list of changed files. Infrastructure files appear by
  name only.
- **The [Feature Map](../reference/glossary.md#feature-map)**, read from the
  base.
- **Page content** the agent reads, such as a page's accessibility tree.
- **Tool results:** HTTP responses and command output from the sandbox.
- **New and changed tests:** their source, so the test audit can map them to
  [criteria](../reference/glossary.md#criterion).
- **Photos for visual judgement:** the base and head photos of a page that
  changed, and the difference between them.

The model is not sent your whole source tree. The agent's shell tool can read
the files in the image of the service `surfaces.cli` names, and the app's
volumes, though, so anything there can reach the model as command output,
redacted. Each command runs in a fresh container, never inside the running
app.

The provider's own terms decide how long it keeps a request. Pick a provider
whose terms suit your code, as you would for any coding tool.
[Choose a model](../how-to/choose-a-model.md) lists the options.

## Outside Calls

The [gateway](../reference/glossary.md#gateway) records requests and
responses as network evidence. It hides secret headers and redacts bodies
before writing them. Use only test data in [fake files](../how-to/fake-outside-calls.md).

## Who Gets Credentials

- **Model credentials** reach `fc-runner` and its provider. They stay out
  of app containers.
- **Code host and storage credentials** belong to `fcx`. The runner never
  receives them ([Security model](security-model.md)).
- **Test users' passwords** are read inside the sandbox, treated as secrets
  by redaction, and kept out of every log and evidence file.
- **Usage and cost figures** can appear in `run-result.json`, including
  uploaded results. Posted summaries omit costs ([Trust and cost](trust-and-cost.md)).

## Fake Data Only

The app runs with seeded fake users and data. The manifest names each test
user's email and the environment variable that holds its fake password inside
the app container ([manifest](../reference/manifest.md)). The sandbox has no
route to your real databases or services while the app runs.

So every photo, video and trace shows seeded data. That matters, because
evidence is meant to be shared with reviewers. Never seed the sandbox from a
production dump. Redaction cannot clean a photo or a video, so real customer
data on screen stays in the evidence.

## Redaction

Redaction replaces each secret it finds with `[REDACTED]`. It catches these
shapes:

- cloud and service keys: AWS access key IDs, OpenAI, GitHub, GitLab, Slack,
  Google, Stripe, npm and PyPI tokens, and Azure storage account keys;
- JSON Web Tokens and their encrypted form;
- PEM private key blocks, one `[REDACTED]` per line so line numbers still
  line up;
- values assigned to names like `api_key`, `token`, `client_secret` and
  `password`, quoted or bare, and `Authorization: Bearer` headers;
- the password in a connection URL, such as `postgres://app:secret@db`.

Each test user's password is added as an extra secret for the run once the
app has booted and the runner has read it. From then on it is replaced
wherever it appears. That covers evidence files and everything sent to the
model: tool results, the criterion, the Feature Map and test source. It
also covers findings, with their server log lines and test names, the
model's reasoning, and the runner's own log and events. The intent stage runs before the app
boots, so its prompt gets the pattern rules only.

Redaction runs before text goes to the model, and before each text evidence
file is indexed. That covers HTTP exchanges, logs, transcripts and the text
inside HAR and trace archives. Photos and videos are binary and pass
through as they are.

Each evidence item records its redaction result: `applied`, `not_needed` or
`failed`. A `failed` item cannot verify a criterion, so a pass never rests on
it. Its file is removed from the evidence folder, as it may still hold a
secret, and the result carries a `redaction_failed` warning. The item stays
in the index so the gap is visible.

Redaction matches known secret shapes. It cannot know that a field in your
app is sensitive. Keep seeded data fake, and the question does not arise.

The patterns are a port of [lgtmaybe](relation-to-lgtmaybe.md)'s. A test
checks the port against more than 7,000 cases taken from lgtmaybe, and
requires the same output byte for byte. Every pattern runs in time linear in
its input, so a hostile log cannot stall a run.

## What Stays on Your Disk

| Folder | Holds | Kept |
|---|---|---|
| `.fc/runs/<run id>/` | `run-result.json`, the reports, `evidence/`, `runner.log` and the run's resume state | until you delete it |
| `.fc/criteria/<run id>/` | `fcx criteria` requests and logs | until you delete it |
| `.fc/doctor/` | `fcx doctor` logs and photos | until you delete it |

Add `.fc/` to your `.gitignore`. Evidence does not belong in the repository.

## What the Model Sees for an Outside Call

For a [synthesised answer](../reference/glossary.md#synthesised-answer),
the runner sends the redacted request, recent calls to that host in the
attempt, the criterion and excerpts from matching source and seed files.
It looks at changed files first. Set `dependencies.synthesise: false`
to prevent these calls. Check [drafts](../how-to/fake-outside-calls.md)
for sensitive data before sharing them.

## CI Access and Retention

In [GitHub Actions](../how-to/verify-pull-requests-in-github-actions.md),
give the verify job read access to contents and pull requests.
Only that job needs the model key. For the default artifact path,
the separate post job reads actions and contents. It writes checks,
issues and pull requests. Keep the post job on the default branch.

The example workflows retain `fc-result` and `fc-report` for 14 days.
Set `retention-days` on both uploads. The verify job can also cache
resume state and evidence. Artifact expiry leaves caches, downloads,
comments and logs on their own schedules. For early removal, delete
both artifacts and the matching cache, then check copied reports and
posted links separately.

[GitLab](../how-to/verify-merge-requests-in-gitlab.md) uses separate
read and post tokens. Its uploads can be visible to anyone with a link.
Select artifact storage before running a private check.

If sensitive data appears, stop sharing, restrict access and rotate
affected credentials. [Report suspected exposure privately](https://github.com/MattJColes/feature-complete/security/advisories/new).

## Who Can Open a Link

The GitHub Actions artifact requires read access. On a public repository,
the branch store makes screenshots and previews public. Pruning removes
the current links but Git history may retain the files. Anyone with a
bucket link can view that object. On a private repository, bucket uploads
need `private_repo_ack: capability_urls`. Without it, the post job warns
and keeps the files in the artifact.

[Choose where to keep the files](../how-to/choose-an-evidence-store.md) before
sharing screenshots.
