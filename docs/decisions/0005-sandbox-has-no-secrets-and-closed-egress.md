---
description: Why the sandbox holds no secrets, why its network closes once the app is up, and how the tools refuse every host but the sandbox's.
---

# 0005: The Sandbox Has No Secrets and Closed Egress

- **Status:** accepted; amended by [0014](0014-fakes-for-outside-calls.md)
- **Date:** 2026-12-14

## Context

The [sandbox](../reference/glossary.md#sandbox) runs hostile code: the app,
its build scripts, its tests and its seed scripts. A prompt injection in a
page or a response can also try to steer the agent's tools at a real system.

## Decision

**No secrets inside.** The sandbox containers get only what the manifest
declares: seeded test user passwords (fakes that exist only in the sandbox)
and non-secret environment values. Model keys, code host tokens and cloud
credentials stay with `fcx` and `fc-runner` outside the containers.
`fc-runner` builds each container's environment from the manifest alone,
never from its own environment.

**Two network phases.**

1. **Build.** The build container may reach the package registries the
   manifest lists under `egress.build`, through an allowlisting proxy that
   `fc-runner` starts. Nothing else.
2. **Run.** Once the health check passes, the app, its services, the browser
   and the probes share one Docker network created with `--internal`, which
   has no route out. The build proxy is stopped.

**Target lock.** The browser and HTTP tools hold one allowed origin: the
manifest's `app.base_url`, plus any `app.extra_origins` on the same internal
network. Every other request is refused before it leaves the tool:

- Browser: a `context.route("**")` handler aborts any request whose origin is
  not allowed. Service workers are blocked (`serviceWorkers: "block"`),
  because they bypass routing. WebSockets go through `routeWebSocket` and the
  same check.
- HTTP tool: the URL is parsed and resolved, and the request is refused
  unless the origin matches. It does not follow redirects: it records the 3xx
  and its `Location`, and the agent requests the target itself, through the
  same check. (It followed redirects to allowed origins until 2026-12-17,
  which hid every 3xx from the evidence.)
- Neither tool uses a proxy. Chromium gets `--no-proxy-server` and the HTTP
  client has no proxy function, because CI hosts often set `HTTPS_PROXY` and
  sandbox traffic must never leave through it (found by the spike).
- Shell tool: runs each command in a fresh container of the service
  `surfaces.cli.container` names (the app service by default), never inside a
  running one. The container has the same hardening, the run network and the
  shared volumes, has no route out, and is removed when the command ends.

The lock is enforced in code, not in the prompt. Nothing the model reads can
change it.

**Container hardening.** Non-root users, `--cap-drop=ALL`, `no-new-privileges`,
and a read-only root filesystem with tmpfs for scratch paths. Memory, CPU and
PID limits are fixed defaults to tune: 4 GB, 2 CPUs and 512 PIDs, per the
sandbox-hardening spec. Manifest keys to raise them, under fixed ceilings,
can come later. gVisor
(`--runtime=runsc`) is an option for every container and a requirement for
fork runs ([0003](0003-fork-safety-inverts-lgtmaybe.md)).

## Consequences

- Apps that call third-party APIs at runtime would see those calls fail.
  Since [0014](0014-fakes-for-outside-calls.md), a gateway inside the run
  network answers them from fake files or with model-written answers, or
  refuses them and names the host. Nothing leaves the sandbox. The browser's
  route handler fulfils requests to faked hosts from that gateway; every
  other origin is still aborted.
- The two-phase network means a build that downloads at start-up (not build
  time) fails. That is reported as a boot failure with the refused host named.
- The browser's route handler sees every request, which costs a little speed.
  The [spike](https://github.com/MattJColes/feature-complete/blob/main/spikes/durable-evidence/FINDINGS.md) measures nothing
  about speed; that stays to tune.

## Sources

- Product spec, "Security Model" (Claude doc, revision 24).
- Docker docs, internal networks: <https://docs.docker.com/reference/cli/docker/network/create/#internal>
- Playwright `BrowserContext.route` (service workers bypass it) and
  `serviceWorkers` option, v1.66.0: `docs/src/api/class-browsercontext.md`,
  `docs/src/api/params.md` in <https://github.com/microsoft/playwright>.
- Playwright `routeWebSocket`, since 1.48: `docs/src/api/class-websocketroute.md`.
- gVisor: <https://gvisor.dev/docs/user_guide/quick_start/docker/>
