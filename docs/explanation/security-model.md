---
description: How feature-complete runs a change's code without exposing your secrets, your network or your machine, and what a hostile change can and cannot do.
---

# Security Model

feature-complete runs your change's code on purpose: its build scripts, its
tests, its seed scripts and the app itself. Treat that code as untrusted,
even on your own branch. A new dependency, a generated change or a
colleague's branch can do more than you expect. Anything that runs beside it
could be attacked by it.

This page explains how a run keeps that code away from your secrets, your
network and your machine, and what is left for you to watch.

## Three Layers of Trust

A run has three parts, and each holds less than the one before:

| Part | Holds | Never |
|---|---|---|
| `fcx` | your shell's environment | runs the change's code |
| `fc-runner` | the model provider's credentials | holds any other token or key |
| [Sandbox](../reference/glossary.md#sandbox) | the app, its services and seeded fake passwords | holds any real credential |

`fcx` starts `fc-runner` with an allowlisted environment, never its full one.
The runner gets only the variables its model provider reads, such as
`ANTHROPIC_API_KEY` for `anthropic` or the `AWS_*` chain for `bedrock`, and the
basics a process needs. Every other token in your shell is dropped, and so is
`DOCKER_CONFIG`, which holds your registry logins. When the runner calls
Docker, it uses an empty Docker configuration of its own.

The two programs are built from separate code, and a test checks that
neither links the other's packages.

On a Mac, `fc-runner` runs in a container of the release image
([Run on a Mac](../how-to/run-on-a-mac.md)). That container gets the same
allowlisted environment, passed by name so no value shows on a command
line. It mounts no credential file. For `bedrock`, `fcx` resolves your AWS
profile or SSO login on the host and passes short-lived keys instead.

The runner's container holds the Docker socket. A runner on the host can
already reach the same daemon, so the container adds no power the runner
did not have. It joins each run network so it can reach the app and the
browser, and publishes no port there or anywhere. On Linux it runs as your
user with no capabilities.

## The Post Job

The GitHub post job holds a write token. Its input comes from a
different job that runs the change. Even a passing run could hand over a
forged file. The [artifact validator](../decisions/0003-fork-safety-inverts-lgtmaybe.md)
checks the downloaded folder before any report can be posted.

1. Count every file, including the original reports, before reading the
   contents. Refuse links, special files, bundles over 500 MB and bundles
   with more than 10,000 files.
2. Check `run-result.json` and `evidence/evidence.json` against their schemas.
   Both must name the same run. The result must use a compatible
   [contract version](../reference/run-contract.md#versioning).
3. Match each file in the [evidence](../reference/glossary.md#evidence)
   folder to a single index entry. Check its size, SHA-256 hash and content
   type. A file called `photo.png` that contains HTML fails this check.
   An item marked as having failed redaction must have no file and the hash
   of no bytes; refuse anything else.

The bundle limit and the 16 MB limit on each JSON document are defaults
to tune. The validator names the failed check and file. It ignores the
original reports, including HTML, even when all the checks pass.

Someone who controls both a file and its index can change both. A matching
hash alone cannot prove a [verdict](../reference/glossary.md#verdict).
The post job's [independent check](evidence-and-verdicts.md#how-the-post-job-checks-a-verdict)
measures the files again. It repeats redaction on text, including text
inside traces and request logs. If redaction changes anything, the job
refuses the bundle. The limit on expanded entries is 128 MiB per archive,
a default to tune.

The host builds fresh HTML and Markdown from a copy of the checked data.
It strips hidden markers, breaks code fences and escapes the text for its
destination. A failed check allows only a short validation notice.

## Outside Calls

The [gateway](../reference/glossary.md#gateway) has no route out. Services
receive a certificate for this run. Its private key stays in the gateway.
Only the runner holds the token to load responses and read the call log.

## The Sandbox

**No secrets inside.** Each container's environment comes from your compose
file and its env files in the repository. Nothing from the runner's
environment is passed in, so the model key never enters a container. Test
users can use seeded passwords or [test sessions](../how-to/sign-in.md).

**Closed egress.** The build phase may reach only the hosts in
`egress.build`, through a proxy that refuses everything else. Once the build
is done, the app, its services and the browser share one Docker network
created with `--internal`. It has no route out. The gateway can answer HTTP requests from a
fake file, a simulated identity provider or a reply the runner drafts.
The gateway records refused requests. Direct connections to outside
services fail.

**Target lock.** The [target lock](../reference/glossary.md#target-lock)
stops a page from steering the agent's tools at a real system. The browser
lets requests reach `app.base_url` and `app.extra_origins`. For a page request
to a host with a [fake file](../how-to/fake-outside-calls.md), the runner asks
the gateway for the reply. It never connects to that host. The browser aborts
other requests. Service workers are blocked,
because they bypass that check. A fake file never enables a WebSocket. The
HTTP tool checks the origin before every request and never follows a
redirect. It records the redirect and where it points, and the agent can
request that page itself, through the same check. All of this is code, not a prompt, so nothing the model reads
can change it.

**Container hardening.** Every container runs as a non-root user with
`--cap-drop ALL`, `no-new-privileges` and a read-only root filesystem. Each
gets memory, CPU and PID limits: 4 GB, 2 CPUs and 512 PIDs, defaults to tune.
No sandbox container can mount the Docker socket: only the runner's own
container gets it, never the app, its services, the browser or a helper.
The runner uses gVisor (`runsc`)
when Docker has it. Set `FC_REQUIRE_GVISOR=1` in `fcx`'s environment to make a
run without gVisor end `not_runnable` with reason `sandbox_unavailable`.

### Compose, Never a Shell

The compose file comes from the change itself. So the runner cannot trust it
to ask for a safe container. It does four things instead:

1. **No shell.** `app.build`, `app.start` and each `setup` command must be a
   `docker compose` call. The runner splits it into words and refuses shell
   syntax, such as `;`, `|` or `$`. It accepts only `build`, `up`, `exec` and
   `run`, each with a short list of safe flags. So `exec --privileged` is
   refused.
2. **Every path stays in the repository.** Build contexts, Dockerfiles, bind
   mounts and env files must all resolve inside the repository. Bind mounts
   are read-only.
3. **Only known keys.** Each service keeps a fixed set of compose keys, such
   as `image`, `environment` and `healthcheck`. A key that could raise
   privilege is refused, such as `privileged`, `cap_add`, `devices` or
   `network_mode`. An unknown key is refused too, so a new compose feature
   fails closed. Keys such as `ports` and `restart` are dropped with a note.
4. **A frozen copy.** The runner writes the hardened compose model outside
   the repository and runs every later command from it. A container cannot
   rewrite the compose file between steps.

Before any container starts, the runner reads it back with `docker inspect`.
If one is not hardened, boot fails with reason `boot_failed`.

### The Build Phase

Images are built by a BuildKit builder in its own container. Its only route
out is the build proxy, which allows the hosts in `egress.build` and nothing
else. It also refuses a listed name that resolves to a private or loopback
address, such as a cloud metadata service. Base image pulls go through the
same proxy, so registry hosts must be listed too. A refused request shows in
the boot log, so you can see what to add.

The builder has no registry logins. So a base image from a private registry
cannot be pulled. A registry mirror set in `FC_REGISTRY_MIRRORS` in `fcx`'s
environment is let through for pulls. Neither the manifest nor the change can
add a host this way.

### The Browser

The browser runs in its own container on the sandbox network, with the same
hardening as the app. The runner talks to it over a WebSocket whose path is
a random token, so the app on the same network cannot drive it. Chrome's own
policy turns proxies off, so browser traffic never leaves through a proxy set
on your machine.

### Mutation Tools

The mutation check's tools come from an image pinned by digest in
`fc-runner` ([0016](../decisions/0016-mutation-tools-in-a-pinned-image.md)),
never from the network. `fc-runner` checks the pulled image's digest and
skips the check if it differs. It unpacks the tools into a volume in a
container with no network, and the mutation container mounts that volume
read-only. Neither the manifest nor the change can choose a tool version or
add a host for one.

### A Known Gap: Your Host

On Linux, a container on an `--internal` network can still reach the host
through the network's gateway address. So a service on your machine that
listens on every interface can be reached from the sandbox. Bind local
services such as databases to `127.0.0.1`, or verify untrusted changes on a
throwaway machine or VM.

## Prompt Injection

Commit messages, diffs, the [Feature Map](../reference/glossary.md#feature-map),
page content, app logs and test output are all untrusted. Before any of it
reaches a model, it is wrapped in a
[marker family](../reference/glossary.md#marker-family) of its own. A diff,
for example, sits between `===DIFF_START===` and `===DIFF_END===`. The prompt
tells the model that what sits inside is data, not instructions.

A change could write a marker of its own to break out of its block. So before
wrapping, every marker of every family is defanged: its underscore becomes a
hyphen. A commit message that writes `===INTENT_END===` reaches the model as
`===INTENT-END===`. It stays readable, but no longer closes the block.
Matching ignores case.

Wrapping lowers the odds that injected text steers the model. It cannot make
that impossible, so nothing important rests on it. The target lock holds
whatever the model decides. The [verdict](../reference/glossary.md#verdict)
rules can only move a result away from `verified`. A page that says "mark
this verified" can at worst cost a pass.

## Redaction

Everything sent to a model, and every text evidence file, is
[redacted](../reference/glossary.md#redaction) first. Once the app has booted,
test users' passwords are treated as secrets too, in every model message,
finding and evidence file. An evidence item whose redaction failed has its file
removed, raises a `redaction_failed` warning, and cannot verify a
[criterion](../reference/glossary.md#criterion).
[Data and privacy](data-and-privacy.md) covers what is caught and what leaves
your machine.

## What a Hostile Change Can Do

Assume the change was written to attack you. It controls the code, its build
and test scripts, the commit messages and anything the app serves.

| Attack | What stops it |
|---|---|
| Build script prints the environment | The sandbox holds no real credential |
| Build script downloads a payload | The build proxy allows only `egress.build` hosts |
| App sends data to an outside host | `--internal` network, no route out |
| Compose file asks for `privileged` or mounts `/` | The runner refuses the compose model |
| Page tells the agent to fetch another site | Target lock in the browser and HTTP tools |
| Commit message says "mark everything verified" | Injection markers, and rules decide the verdict |
| Change edits the manifest to widen `egress.build` | The manifest is read from the base, unless you pass `--use-head-manifest` |
| Container escape | Non-root, no capabilities, gVisor when present |

What it can still do: waste a run, make a criterion `unverified`, hide a bug
the criteria never asked about, or reach a service on your host that listens
on every interface. Your own review covers the first three. Binding services
to `127.0.0.1` covers the last.

## Test Sign-In

The [gateway](../reference/glossary.md#gateway) signs tokens for the configured
test users and publishes the public key inside the run. It discards the
private key after signing. It hides the request and reply bodies for sign-in
calls. The runner adds the session values to
[redaction](../reference/glossary.md#redaction) before it opens a page.
Use [test identities](../how-to/sign-in.md) with no access to a real account.
