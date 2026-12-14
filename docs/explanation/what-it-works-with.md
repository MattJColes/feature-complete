---
description: Which kinds of project feature-complete can verify today, which come later, and why infrastructure as code such as CDK or Terraform is out of scope.
---

# What It Works With

!!! note "Design settled, code in progress"
    The design is settled in the decision records and the code is being
    built, so this page describes intended behaviour.

feature-complete proves a change by running it. So it fits a project only
when the change can run in the [sandbox](../reference/glossary.md#sandbox)
and someone could watch it work. This page helps you decide whether your
project fits before you write a [manifest](../reference/glossary.md#manifest).

## The Short Version

| Project | Fit | Why |
|---|---|---|
| Web app with a browser UI | Yes | The browser drives it and records what it sees |
| HTTP API or backend service | Yes | The HTTP tool calls it and records each exchange |
| Web app or API that also ships a command line | Yes | The CLI runs in the app's container |
| Static site or docs site | Yes, if served | Serve it over HTTP and the browser can check it |
| CLI tool with no server | Later | The manifest needs an HTTP health check today |
| Worker or queue behind a web app or API | Yes | Criteria drive it through the app, and its logs are evidence |
| Worker, queue consumer or batch job on its own | Later | Nothing to drive over HTTP or a browser |
| Library or SDK on its own | No | There is no app to boot. Its own tests are the proof |
| Mobile or desktop app | Later, maybe | The sandbox runs Linux containers and a Chromium browser |
| Infrastructure as code (CDK, Terraform and the like) | No | The sandbox cannot deploy it |

## What a Good Fit Looks Like

A project fits well when four things are true.

**It boots in Linux containers from a shell command.** The manifest's
`app.start` command starts the app, usually with `docker compose up`. A
`build` step may fetch packages first, through an allowlist of hosts.

**It answers on HTTP inside the sandbox.** The manifest names a `health` URL
that returns 2xx once the app is ready. It also names a `base_url`, the
origin the browser and HTTP tools may reach. The
[target lock](../reference/glossary.md#target-lock) refuses every other
origin.

**It runs with no secrets and no internet.** The run phase has no way out of
the sandbox network. So a payment provider, email service or cloud API must
be a local fake on that network. Tools such as LocalStack, MinIO or a stub
server fill that role. A feature that only works against the live service
cannot be shown working.

**Its changes show up on a [surface](../reference/glossary.md#surface).**
Each [criterion](../reference/glossary.md#criterion) targets the `ui`, the
`api` or the `cli`. A change a user or client can see fits. A refactor with
no visible effect is `library_internal` and is skipped.

## Infrastructure as Code Is Out of Scope

CDK apps, CloudFormation and SAM templates, Terraform, Pulumi, Helm charts and
Kubernetes manifests describe cloud resources. Proving such a change works
means deploying it to a real account and checking what came up. The sandbox
holds no cloud credentials and cannot reach a cloud API, by design
([ADR 0005](../decisions/0005-sandbox-has-no-secrets-and-closed-egress.md)).
Giving it those credentials would hand a pull request's code the keys to
your account.

So intake classifies a change that touches only infrastructure as
`infra_only`. The run ends `not_applicable` and no container starts.

A change that is part app and part infrastructure still runs. The criteria
cover only the app part, such as a new route called over HTTP. The result
carries an `infra_not_verified` warning that names the infrastructure files
it left out, so a reviewer knows what still needs another check.

Review infrastructure changes where the credentials already live. Your own
pipeline can run `cdk diff`, `terraform plan` or a policy checker against a
real account. [lgtmaybe](relation-to-lgtmaybe.md) reviews the diff itself.

## What Comes Later

The order of new surfaces is an open question with a default
([open question 7](../decisions/open-questions.md)): command line tools
first, then background workers, then mobile.

- **Command line tools with no server.** `surfaces.cli` already exists, but
  `app.health` and `app.base_url` assume an HTTP app. A CLI-only project
  needs a boot check that is not a URL.
- **Background workers on their own.** A queue consumer or a scheduled job
  with no app in front of it has no page or endpoint to drive. Verifying it means sending it work and checking what it
  wrote, which needs new tools.
- **Mobile and desktop apps.** These need emulators or a desktop session in
  the sandbox. Nothing is designed yet.

Until then, a run on a project that cannot boot ends `not_runnable` and names
its reason, such as `boot_failed`. It never ends `verified` by guessing. See
[evidence and verdicts](evidence-and-verdicts.md) for how each
[verdict](../reference/glossary.md#verdict) is decided.

## Next

- [Why run the code](why-run-the-code.md) covers what running adds over
  reading the diff.
- [How a run works](how-a-run-works.md) walks through intake, boot and the
  rest of a run.
- The [manifest reference](../reference/manifest.md) lists every key named
  on this page.
