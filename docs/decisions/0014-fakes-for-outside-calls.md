---
description: How an app's calls to outside services are answered inside the sandbox by fake files, model-written answers or refusal, and how sign-in works with no real provider.
---

# 0014: Fakes for Outside Calls

- **Status:** accepted
- **Date:** 2026-12-17

## Context

The [sandbox](../reference/glossary.md#sandbox) has no secrets and no route
out ([0005](0005-sandbox-has-no-secrets-and-closed-egress.md)). Real apps
call outside services all the same: a payment API, object storage, a model
API, a sign-in provider. In the sandbox such a call fails with a DNS error.
Nothing says why, and the [criterion](../reference/glossary.md#criterion) that needed it ends `unverified` or
`failed` for a reason the reviewer cannot see.

Trying `fcx` on a real app (icarus-ai) showed this on day one. Its backend
calls Bedrock, S3 and Cognito. ADR 0005 already said the manifest "must point
them at stubs". In practice each team would have to find, build and wire
its own fakes, so most would give up.

Three other shapes were weighed and turned down:

- **Real services through a broker.** Live calls with keys the runner holds.
  It breaks the closed sandbox, puts a real key one bug away from a hostile
  change, and makes runs depend on outside state.
- **A policy per host.** Local twins, recorded traffic, model presets, ignore
  rules and refusal, each chosen per host in the manifest. It covered every
  case and asked every user to learn six policies first.
- **Emulators only.** The AWS Emulator, Azurite and the gcloud emulators are
  good where they exist. They cover one cloud each and none of the SaaS APIs
  apps call.

## Decision

**One gateway answers every outside HTTP(S) call.** `fc-gateway` is a
hardened static helper container on the run network, started like the build
proxy. It has no route out. The frozen compose model gives every service
proxy variables that point at it and a CA made for this run. The app keeps
calling the real hostnames, with no code change. The CA's private key never
leaves the gateway.

**It answers in a fixed order:**

1. A **fake file** the team committed, `fc/fakes/<host>.yml`: a short list
   of request and response pairs.
2. A **synthesised answer**: a model writes the response the app's code is
   built to accept. It is saved as a draft fake file in the run folder.
   Committing the draft means the next run answers from the file.
3. Otherwise a fast, clear **refusal**.

The user configures nothing to start. One optional manifest key,
`dependencies.synthesise`, defaults to `true`; `false` refuses instead of
synthesising.

**Synthesis stays out of the sandbox.** The gateway holds no key, so it
parks a call it cannot answer. `fc-runner` picks the call up over a path
guarded by a random token, makes the model call as a durable step, and hands
the answer back. The app cannot reach that path, so it cannot set answers or
rewrite the call log. The model sees, all [redacted](../reference/glossary.md#redaction) and with the app's own
content in a new `DEPS` [marker family](../reference/glossary.md#marker-family):

- the request, and the earlier calls to the same host in this attempt;
- the code that reads the response, found from the files that name the host
  or path, starting with the diff;
- the criterion being exercised;
- the app's seed and fixture files.

The answer is checked against a schema in `schemas/model/`. A bad answer
becomes a refusal. Answers are cached per request shape, and a per-run cap
bounds the spend; the cap is a default to tune. Only JSON and text are
synthesised.

**Model APIs use the same path.** When the app calls OpenAI, Anthropic or
Bedrock, the model answers the app's real prompt. Small encoders, written as
code, wrap the reply in each vendor's wire format, streaming included.

**No real credential enters the run.** Nothing leaves the sandbox, so a real
key would be useless. Apps that refuse to start without one get placeholder
values for well-known SDK variables, and for the app's own variables from
its `.env.example`. The gateway accepts any key and checks no signature.
Placeholders are redacted like seeded passwords.

**Sign-in is code, never synthesised.** An app checks a token's signature
against its provider's keys, so a plausible token fails. For an OIDC or JWT
provider, the gateway answers the discovery document, the JWKS and the token
endpoint, and Cognito's `InitiateAuth`, with a key pair made for this run.
`fcx` mints a token for each test user with the claims in `auth.users`. An
app with its own sessions can print them from a setup command instead (a
`token` login). Either token can go straight into the browser when the UI
cannot be filled in.

**Fake files come from the head.** A change that adds a call brings its
answers with it. The manifest still comes from the base
([0004](0004-manifest-and-feature-map-from-base.md)), so a change cannot turn
synthesis on for its own run. The report lists every fake file used and
flags those the change touched.

**The [verdict](../reference/glossary.md#verdict) rules do not change.** A refused or synthesised call shows in
the evidence like any other: a broken page or a 5xx already fails the
criterion. The gateway's call log is a `network` evidence item for each
criterion attempt. The run warns `dependency_refused` or
`dependency_synthesised` and names the hosts. A criterion that used a
synthesised answer is marked, as an
[assumed criterion](../reference/glossary.md#assumed-criterion) is, so a reviewer can
discount it.

**The browser gets the same answers.** The target lock's route handler
fulfils a request to a faked host from the gateway. Every other origin is
still aborted. This widens what the browser may load, never where a request
can go: nothing leaves the run network.

## Consequences

- The amendment to [0005](0005-sandbox-has-no-secrets-and-closed-egress.md)
  records the gateway and the browser branch. Closed egress is unchanged.
- A synthesised answer is the weakest evidence the run holds: the model wrote
  the world it is then judged in. The report says so on every criterion that
  used one.
- A client that ignores proxy variables, pins certificates or calls a
  loopback address the app hard-coded is not caught. `fcx doctor` names the
  handshake failures it sees.
- Contract 3.0: `password_env` becomes optional, and the warnings and the
  login modes gain values.
- Some things are left out until a user needs them. They are routing a host
  to a local emulator for you, a recording tool, and ignore rules. Magic-link
  and hosted sign-in pages, OpenAPI checks, and a gate setting that stops
  synthesised answers counting wait too.
  [What it works with](../explanation/what-it-works-with.md) lists each with
  its workaround.
- Out of scope for the first release: outside services that are not HTTP,
  gRPC and other binary APIs.

## Sources

- The icarus-ai trial, 2026-12-17: its compose file, `backend/src/icarus`
  settings and the boot failures.
- AWS Emulator announcement, November 2026:
  <https://aws.amazon.com/about-aws/whats-new/2026/11/aws-emulator-now-available/>
- OpenID Connect Discovery 1.0, section 4, and RFC 7517 (JSON Web Key).
