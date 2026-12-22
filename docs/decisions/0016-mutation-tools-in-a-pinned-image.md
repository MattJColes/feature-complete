---
description: Why gremlins, mutmut and Stryker ship in their own image pinned by digest, and how fc-runner installs them with no network.
---

# 0016: Mutation Tools in a Pinned Image

- **Status:** accepted
- **Date:** 2026-12-21

## Context

The mutation check runs gremlins for Go, mutmut for Python and Stryker for
TypeScript and JavaScript against the pull request's tests. The run phase
has no network, and the build allowlist in `egress.build` belongs to the
app ([0005](0005-sandbox-has-no-secrets-and-closed-egress.md)). Fetching
the tools during a run would add package hosts to every repository's
allowlist and let the version float.

The spike in `spikes/mutation-tools/` found three constraints. gremlins
v0.9.2 needs Go 1.27 to build. mutmut's wheels are compiled, so they differ
by Python version and architecture. Stryker's test runner plugins load the
app's own test runner, so Stryker has to be installed into the app's tree.

## Decision

**The tools ship in their own image.** `Dockerfile.mutation-tools` builds
`ghcr.io/mattjcoles/feature-complete-mutation-tools`. It holds:

- a static gremlins binary, which runs against any Go version;
- a mutmut wheelhouse for each Python version from 3.10 to 3.14, fetched by
  the hashes in one lock per version;
- an npm cache for Stryker and its Vitest and Jest runners. `npm ci` checks
  every package against the committed lock. The image ships that lock and
  the package manifest with its overrides.

`images/mutation-tools/VERSIONS` lists the versions. A test holds the
runner's constants to it.

**The image is published before `fc-runner` pins it.** The
`mutation-tools` workflow builds and tests the image on each pull request
that changes it. On `main` it pushes the image for amd64 and arm64 and
attests it. A pull request then pins the digest in
`internal/core/buildinfo.MutationToolsImage`. So the image is not part of
the GoReleaser release: the release would need the digest before the image
exists.

**`fc-runner` installs the tools with no network.** When a run triggers the
mutation check, `fc-runner` pulls the image by digest, checks the pulled
image carries that digest, and copies its `/tools` into a volume named for
the digest. It does this in a container with no network, no capabilities
and a read-only root. The mutation container mounts the volume read-only.
mutmut's wheels for the app's Python version are unpacked into the
writable volume and go at the end of `sys.path`. They need no pip, which
many images leave out, and the app's own pytest wins. Stryker uses
`npm ci --offline` with the same lock and a scratch copy of the cache.
It installs in a fresh folder under the app's `node_modules` so npm leaves
the app's packages in place and the plugins can load Jest or Vitest.

**A missing or wrong image skips the check.** No pin, a failed pull or a
different digest each skip the mutation check with a reason. No tool runs.

## Consequences

- A tool bump is a pull request to `images/mutation-tools/`, a publish on
  `main`, then a pull request to move the pin.
- The image is about 105 MB uncompressed, and it is pulled only when a run
  triggers the check.
- An app on a Python version outside 3.10 to 3.14 skips Python with a
  reason. If the offline install fails, the check skips TypeScript and
  JavaScript with npm's reason.
- A new GHCR package starts private. A maintainer makes it public once, as
  for the release image.
