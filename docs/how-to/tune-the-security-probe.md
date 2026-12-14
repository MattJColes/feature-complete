---
description: Choose the security probe level, give it what it needs to test cross-user access, and keep it off routes it must not touch.
---

# Tune the Security Probe

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This page is for a maintainer who wants the
[security probe](../reference/glossary.md#security-probe) to find real
problems in changed routes without noise. At the end you have picked a
level, set up two test users for cross-user checks, and excluded the routes
the probe must never touch. The probe is planned for Phase 3
([ADR 0013](../decisions/0013-security-probe-tooling.md)).

## Before You Start

- A working [manifest](../reference/glossary.md#manifest). See
  [Write a manifest](write-a-manifest.md).
- Seeded test users in at least two accounts, if your app has accounts.

## Steps

1. **Know the scope.** The probe tests only routes and endpoints the change
   adds or modifies. It finds them from the diff, the OpenAPI document and
   the HAR of the exercise stage. Every probe request goes to the
   [sandbox](../reference/glossary.md#sandbox) only, through the same
   [target lock](../reference/glossary.md#target-lock) as the HTTP tool.

2. **Pick a level.** Set `security.level` in the manifest:

    | Level | What runs |
    |---|---|
    | `off` | nothing; the report says the probe did not run |
    | `baseline` | native Go checks (the default) |
    | `standard` | baseline, plus ZAP and nuclei |

3. **Know what baseline checks.** Each check is a fixed replay with no model
   judgement. It checks each changed route for a missing auth check, access
   to another user's data, security headers and cookie flags, CORS that
   reflects any origin, and secrets or stack traces in responses.

4. **Give it two users.** The cross-user check repeats a request as a
   second seeded user from another account. Add both to `auth.users` with
   different roles. TODO(phase-3): how the probe picks the second user.

5. **Point it at your API description.** Set `surfaces.api.openapi` to the
   path of your OpenAPI document. It seeds both the API tool and the probe.

6. **Exclude routes.** List route globs the probe must never touch under
   `security.exclude_paths`. The report lists each excluded route.

    ```yaml
    security:
      level: baseline
      exclude_paths: [/admin/billing/*]
    ```

7. **Turn on standard when you need depth.** `standard` adds ZAP 2.17.1 and
   nuclei v3.11.1, each a container pinned by digest on the internal
   network. ZAP runs with no spider. nuclei runs only fuzzing templates
   against the changed requests, with update checks and out-of-band
   callbacks off. Templates that need a callback are skipped. The images
   are pulled only at this level. TODO(phase-3): how to set nuclei's rate
   limit and timeout, which ADR 0013 says come from the manifest.

8. **Read the results.** A probe finding is confirmed only when the native
   client replays the request and sees the issue again. The exchange is then
   recorded as evidence. Anything else stays at `info` and never affects the
   gate. `gate.fail_on` sets the lowest confirmed severity that fails a run.
   TODO(phase-3): a sample confirmed finding and its evidence.

## Check It Worked

- The report's security line names the level that ran.
- Excluded routes are listed, and no probe request reached them.
- Unconfirmed scanner alerts appear at `info` and the
  [verdict](../reference/glossary.md#verdict) does not change.
- TODO(phase-3): the report line for a clean baseline run.

## Related

- [Security model](../explanation/security-model.md)
- [Manifest reference](../reference/manifest.md)
- [Read a report](read-a-report.md)
- [Upload findings as SARIF](upload-findings-as-sarif.md)
