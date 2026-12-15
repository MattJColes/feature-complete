---
description: How feature-complete runs hostile pull request code safely, from the trust boundary to fork safety, and what it probes for in your app.
---

# Security Model

!!! note "Design settled, code in progress"
    The design is settled in the decision records and the code is being
    built, so this page describes intended behaviour.

feature-complete runs pull request code on purpose. Anything that runs beside
that code can be attacked by it. This page covers two separate concerns:

1. **Our own hardening**, so a malicious pull request cannot use the tool to
   reach secrets, post as the bot or fake a pass.
2. **What we probe for** in your app: the scoped
   [security probe](../reference/glossary.md#security-probe) of changed
   routes.

Most of the page is about the first.

## The Trust Boundary

The tool is two binaries, split where trusted code meets pull request code
([0001](../decisions/0001-split-along-the-trust-boundary.md)):

| Part | Holds | Never |
|---|---|---|
| `fcx` (host) | [forge](../reference/glossary.md#forge) tokens, evidence store credentials | runs pull request code |
| `fc-runner` | model credentials only | holds a forge token |
| [Sandbox](../reference/glossary.md#sandbox) | seeded fake passwords and non-secret settings | holds any real credential |

`fcx` starts `fc-runner` with an allowlisted environment, never its own full
one. Every `*_TOKEN` variable, forge variable and store credential is dropped.
A test checks that `fcx` never imports runner packages and the runner never
imports host packages. So a bug in the runner cannot leak a forge token: the
runner process never has one.

## The Sandbox

The sandbox runs the app, its build scripts, its tests and its seed scripts.
All of that is hostile code
([0005](../decisions/0005-sandbox-has-no-secrets-and-closed-egress.md)).

**No secrets inside.** Each container's environment comes from the manifest
alone, never from the runner's own environment. Test users have seeded fake
passwords that exist only in the sandbox.

**Closed egress.** The build phase may reach only the package hosts in
`egress.build`, through an allowlisting proxy. Once the app is healthy, the
app, its services, the browser and the probe tools share one Docker network
created with `--internal`. It has no route out, and the proxy stops. An app
that phones home at runtime simply fails to connect, and the sweep records it.

**Target lock.** The [target lock](../reference/glossary.md#target-lock)
stops a page steering the agent's tools at a real system. The browser routes
every request (`**`) and aborts any origin that is not the sandbox app.
Service workers are blocked, because they bypass routing. WebSockets go
through the same check. The HTTP client checks the origin before every
request and follows redirects only to allowed origins. Neither uses a proxy,
so sandbox traffic never leaves through a CI host's `HTTPS_PROXY`. The probe
tools get the same allowlist. All of this is code, not prompt, so nothing the
model reads can change it.

**Container hardening.** Every container runs as a non-root user with
`--cap-drop ALL`, `no-new-privileges` and a read-only root filesystem. Memory,
CPU and PID limits apply (defaults to tune). No container mounts the Docker
socket. gVisor (`runsc`) is used when it is installed. A maintainer's opt-in
run of a fork pull request needs gVisor or an ephemeral VM runner, and ends
`not_runnable` without one.

### Compose, Never a Shell

The manifest comes from the base branch, but the compose file it names comes
from the pull request. So the runner cannot trust that file to ask for a safe
container. It does four things instead.

1. **No shell.** `app.build`, `app.start` and each `setup` command must be a
   `docker compose` call. The runner splits it into words and refuses any
   shell syntax, such as `;`, `|`, `$` or a glob. It accepts only `build`,
   `up`, `exec` and `run`, each with a short list of safe flags. So
   `exec --privileged` and `run -v /:/host` are refused.
2. **Read the model once.** The runner asks `docker compose config` for the
   whole compose model. Every host path in it must resolve inside the
   repository: build contexts, Dockerfiles, bind mounts and env files. Env
   files are checked before compose reads them.
3. **Keep only what it knows.** Each service keeps a fixed set of keys, such
   as `image`, `environment` and `healthcheck`. A key that could raise
   privilege is refused, such as `privileged`, `cap_add`, `devices`,
   `network_mode` or `security_opt`. An unknown key is refused too, so a new
   compose feature fails closed. `ports` and `restart` are dropped with a
   note.
4. **Run a frozen copy.** The runner writes the hardened model outside the
   repository and runs every later command from it alone. A container cannot
   rewrite the compose file between steps. Bind mounts of the repository are
   read-only. Built images and volumes get names scoped to the run, so they
   never replace an image or volume on the host.

Before any container starts, the runner reads each one back with
`docker inspect`. If one is not hardened, boot fails.

### The Build Phase

Images are built by a BuildKit builder in its own container. That container
is on an internal network whose only other member is the build proxy. The
proxy allows the hosts in `egress.build` and nothing else. It also refuses a
listed name that resolves to a private, loopback or link-local address, such
as a cloud metadata service. Base image pulls go through the same proxy, so
the registry hosts must be listed too. The one addition is a registry mirror
the operator set in `FC_REGISTRY_MIRRORS`: the proxy lets that host through
for pulls. Only `fcx`'s own environment sets it, so neither the manifest nor
the pull request can add a host this way. A direct connection from a `RUN` step
has no route out, and a proxied one to an unlisted host gets `403`. The
proxy's refusals go into the boot log, so an author can see what to list.

The builder uses a Docker configuration of its own, with no registry logins.
So a base image from a private registry cannot be pulled yet.

### The Browser

The browser runs in its own container on the run network, built from the
pinned Playwright image. It gets the same hardening as the app: a non-root
user, no capabilities, a read-only root and limits. Like the app, it is
inspected before it starts. The runner talks to it over a WebSocket whose
path is a random token, so the app on the same network cannot drive it.

Chrome's own managed policy adds two rules. `ProxyMode` is `direct`, so the
browser never uses a proxy, whatever the host sets. And
`HSTSPolicyBypassList` names the app's single-label hosts, such as `app`.
Chrome lists `app`, `dev` and `page` as top-level domains that always use
HTTPS, so without the bypass `http://app:3000` would never load. The runner
asks for the full Chromium build, because the headless shell reads no
policy. A client cannot pass launch flags: the server ignores them.

### A Known Gap

On Linux, a container on an `--internal` network can still reach the host
through the network's gateway address. So a service on the host that listens
on every interface can be reached from the sandbox. Run verifications on
throwaway CI runners, and on your own machine bind local services to
`127.0.0.1`
([open question 23](../decisions/open-questions.md)).

## Fork Safety

lgtmaybe runs on `pull_request_target`, which has secrets and a write token.
That is safe for lgtmaybe because it never runs pull request code.
feature-complete must run it, so it inverts the pattern
([0003](../decisions/0003-fork-safety-inverts-lgtmaybe.md)).

**The verify job** runs on `pull_request` with a read-only token. It holds at
most a model credential. It reads the manifest from the base branch, runs the
pull request in the sandbox, uploads one artifact and posts nothing.

**The post job** runs on `workflow_run` with the write token. It never checks
out pull request code. It treats the artifact as hostile input:

1. It refuses an artifact over the bundle cap
   ([size caps](../reference/report-format.md#size-caps)).
2. It validates `run-result.json` and `evidence.json` against their schemas.
3. It checks each file's SHA-256, size and sniffed content type, and refuses
   any path outside `evidence/` or any symlink.
4. It re-runs the verdict rules and refuses a result they do not reproduce.
5. It re-renders the reports itself. It never publishes HTML the verify job
   built.
6. It defangs Markdown and strips hidden markers from every string it posts.

GitHub gives a fork's `pull_request` run no secrets and no OIDC token, so it
cannot call a model. A fork run ends `not_runnable` with reason
`no_model_credentials`, unless a maintainer opts it in with `/fc verify`.

## Prompt Injection

Pull request text, diffs, the [Feature Map](../reference/glossary.md#feature-map), page content, app logs and test
output are all untrusted. Before any of it reaches a model, it is wrapped in
a [marker family](../reference/glossary.md#marker-family) of its own: INTENT,
DIFF, FEATUREMAP, PAGE, LOG, TESTS or LEADS. A diff, for example, sits between
`===DIFF_START===` and `===DIFF_END===`, and the prompt tells the model that
what sits inside is data, not instructions.

The markers are fixed, so a pull request can write one. Before wrapping, every
token of every family is defanged by swapping its underscore for a hyphen.
A description that writes `===INTENT_END===` reaches the model as
`===INTENT-END===`. It stays readable as text, but it no longer closes the
block. Matching ignores case, so `Intent_End` is defanged too, along with the
look-alike letters that Python treats as the same, such as the dotless `ı`.
This runs in every block for every family. So the diff cannot pose as a
Feature Map block, and a page cannot close the LOG block around it.

The code is a port of lgtmaybe's injection defence, in
`internal/core/injection`, with feature-complete's own families. A script
runs lgtmaybe's own code with those families over about 3,000 inputs, and the
Go test requires the same output, byte for byte. A table test forges every
family's markers inside every other family's block.

Wrapping lowers the odds that injected text steers the model. It does not
make that impossible, so nothing important rests on it. The target lock holds
whatever the model decides. The [verdict](../reference/glossary.md#verdict)
rules can only move a result away from `verified`. A page that says "mark
this verified" can at worst cost a pass.

## Redaction

Everything sent to a model, and every evidence file, is
[redacted](../reference/glossary.md#redaction) first. The patterns are ported
from lgtmaybe and checked against its fixtures. Test users' passwords are
treated as secrets too. The post job redacts again before upload. An item
whose redaction failed is never uploaded and cannot verify a
[criterion](../reference/glossary.md#criterion).
[Data and privacy](data-and-privacy.md) covers what leaves and where it goes.

## Slash Commands

`/fc verify`, `/fc criteria` and `/fc rerun` act only on a comment's
`created` event, never an edit or a delete. The commenter must have write
access, checked through the forge API. The check fails closed: an API error
means nothing runs. So nobody can rewrite an old maintainer comment to start
a run, and a read-only user cannot spend the model.

## What an Attacker Controls

Assume the author of a pull request is hostile. They control the code, its
build and test scripts, the pull request text, and anything the app serves.

| Attack | What stops it |
|---|---|
| Build script prints the environment | The sandbox holds no real credential |
| App sends data to an outside host | `--internal` network, no route out |
| Page tells the agent to fetch another site | Target lock in the browser and HTTP tools |
| Pull request text says "mark everything verified" | Injection markers, rules decide the verdict |
| Pull request edits the manifest to turn off the probe | Manifest read from the base branch |
| Artifact claims `verified` with weak evidence | Post job re-runs the rules and refuses it |
| Evidence file is HTML named `.png` | Post job sniffs content type and refuses it |
| Evidence path `../../.git/config` | Schema and path checks keep it in `evidence/` |
| Container escape in the verify job | Reaches a read-only token and a model credential at most |
| Fork pull request on a public repo | No model credential; opt-in needs gVisor or a VM |

What they can still do: waste a run, make a criterion `unverified`, or hide a
bug the criteria never asked about. A human review covers those.

## What We Probe For

The second concern is your app. The probe targets only routes the change
added or modified, and only inside the sandbox
([0013](../decisions/0013-security-probe-tooling.md)). At `baseline` it
replays fixed requests: no session, a second seeded user from another
account, security headers, cookie flags, CORS and leaked secrets. At
`standard` it adds ZAP and nuclei, with update checks, telemetry and
out-of-band callbacks off. A [finding](../reference/glossary.md#finding) is
confirmed only when the native client replays it and sees the problem again.
[Tune the security probe](../how-to/tune-the-security-probe.md) covers the
settings.
