---
description: Which kinds of project feature-complete can verify, which it cannot, and why infrastructure as code such as CDK or Terraform is out of scope.
---

# What It Works With

feature-complete proves a change by running it. So it fits a project only
when the change can run in the [sandbox](../reference/glossary.md#sandbox)
and someone could watch it work. This page helps you decide whether your
project fits before you write a [manifest](../reference/glossary.md#manifest).

## Release Targets

The team is still testing these combinations for 1.0. None has passed
release acceptance yet. Start with an optional check.

| Status | Setup |
| --- | --- |
| Target | Linux amd64, local Docker, serial browser and HTTP checks. Use the CLI or same-repository [GitHub Actions](../how-to/verify-pull-requests-in-github-actions.md) with the default token. Keep reports local or in GitHub artifacts. Use an Anthropic key and `claude-sonnet-5-5` for both model roles. |
| Preview | macOS, arm64, remote Docker, parallel runs, CLI and worker apps, interactive drive, mutation and suggested fixes. Also [GitLab](../how-to/verify-merge-requests-in-gitlab.md), other code hosts, external stores, other models and keyless access. |
| Deferred | Windows, hosted runners, fork opt-in, GitHub App identity, private attachments and active security checks. |

## The Short Version

| Project | Fit | Why |
|---|---|---|
| Web app with a browser UI | Yes | The browser drives it and records what it sees |
| HTTP API or backend service | Yes | The HTTP tool calls it and records each exchange |
| Web app or API that also ships a command line | Yes | The shell tool runs each command in a fresh container of the service you name |
| Static site or docs site | Yes, if served | Serve it over HTTP and the browser can check it |
| Worker or queue behind a web app or API | Yes | Criteria drive it through the app, and its logs are evidence |
| CLI tool with no server | Yes | Name the service in `surfaces.cli.container` |
| Worker, queue consumer or batch job on its own | Preview | Provide a CLI to submit a job and check its completed effect. A receipt alone proves only submission. |
| Library or SDK on its own | No | There is no app to boot. Its own tests are the proof |
| Mobile or desktop app | No | The sandbox runs Linux containers and a Chromium browser |
| Infrastructure as code (CDK, Terraform and the like) | No | The sandbox cannot deploy it |

## What a Good Fit Looks Like

A project fits well when four things are true.

**It boots with Docker Compose.** The manifest's `app.build` and `app.start`
are `docker compose` commands. The build may fetch packages, but only from
the hosts you list in `egress.build`.

**It has a way in.** A command line app needs only the shell tool. For a web app, the manifest names an `app.health`
URL that returns 2xx once the app is ready. It also names an `app.base_url`,
the origin the browser and HTTP tools may reach, and optionally
`app.extra_origins`, such as a separate API service on the sandbox network. The
[target lock](../reference/glossary.md#target-lock) refuses every other
origin. A page can also receive a reply from a [fake file](../how-to/fake-outside-calls.md) without reaching the real host.

**It runs with no secrets and no internet.** Once the app starts, nothing in
the sandbox can reach outside it. So a payment provider, email service or
cloud API can use a fake file or a service in your compose file. Tools such as
LocalStack, MinIO or a stub server fill that role. A feature that only works
against the live service cannot be shown working.

**Its changes show up on a [surface](../reference/glossary.md#surface).**
Each [criterion](../reference/glossary.md#criterion) targets the `ui`, the
`api` or the `cli`. A change a user or client can see fits. A refactor with
no visible effect ends `not_applicable` with reason `library_internal`.

Your machine needs Docker, on Linux or on a Mac. A Mac cannot reach the
app's container addresses, so there `fcx` runs `fc-runner` in the release
image, on the same network as the app
([Run on a Mac](../how-to/run-on-a-mac.md)). Run `fcx doctor` to check the
machine and boot your app once
([Check your setup](../how-to/check-your-setup-with-fcx-doctor.md)).

## Not Supported Yet

| If you need to… | What to do today |
|---|---|
| Route a host to a local emulator | Run the emulator as a Compose service. Set `AWS_ENDPOINT_URL` or the equivalent in the app. |
| Record traffic or import a HAR | Let a run [draft fakes](../how-to/fake-outside-calls.md#review-a-draft) and review them. |
| Ignore a host | Add a small fake that returns the status the app expects. |
| Use a magic link, a hosted sign-in page or a UI login that follows redirects | Use a [minted token or the `token` login](../how-to/sign-in.md). |
| Let the agent choose the next reply or check replies against OpenAPI | Put the expected replies in order in the fake file and check the schema in your own tests. |
| Make a gate reject synthesised answers | Set `dependencies.synthesise: false`. |
| Have `fcx init` write seeds or fakes | Seed the app in `setup` and let a run draft the fakes. |

## Out of Scope

The [gateway](../reference/glossary.md#gateway) speaks HTTP. For SMTP, Kafka
or a hosted Postgres database, run a local substitute in Compose.
Test gRPC and binary protocols with a client that understands them.

Run mobile and desktop tests on their target platforms. On Windows, use WSL2
with Linux containers. There is no native Windows runner.

### Infrastructure as Code

CDK apps, CloudFormation and SAM templates, Terraform, Pulumi, Helm charts and
Kubernetes manifests describe cloud resources. Proving such a change works
means deploying it to a real account and checking what came up. The sandbox
holds no cloud credentials and cannot reach a cloud API, by design. Giving it
those credentials would hand the change's code the keys to your account.

So a change that touches only infrastructure ends `not_applicable` with
reason `infra_only`, and no container starts.

A change that is part app and part infrastructure still runs. The criteria
cover only the app part, such as a new route called over HTTP. The model
sees the names of the infrastructure files but not their diff. The result carries an
`infra_not_verified` warning that names them, so you know what still needs
another check.

Check infrastructure changes where the credentials already live. Your own
pipeline can run `cdk diff`, `terraform plan` or a policy checker against a
real account.

## When a Project Cannot Boot

A run on a project that cannot boot ends `not_runnable` and names its reason,
such as `boot_failed` with the step that failed. It never ends `verified` by
guessing. See [evidence and verdicts](evidence-and-verdicts.md) for how each
[verdict](../reference/glossary.md#verdict) is decided.

## Next

- [Write a manifest](../how-to/write-a-manifest.md) describes how to boot
  your app.
- [How a run works](how-a-run-works.md) walks through a run, stage by stage.
- The [manifest reference](../reference/manifest.md) lists every key named
  on this page.
