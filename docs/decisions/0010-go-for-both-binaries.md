---
description: Why fcx and fc-runner are both written in Go, what that costs against the product spec's Python and TypeScript plan, and what it buys.
---

# 0010: Go for Both Binaries

- **Status:** accepted
- **Date:** 2026-12-14
- **Decided by:** the maintainer, during the specification pass

## Context

The product spec and the original brief planned two languages:

- `fcx` in Python 3.11+, importing lgtmaybe as a library;
- `fc-runner` in TypeScript on Node 22+, using Pi Durable for the agent loop
  and pi-ai for model access.

During the specification pass the maintainer asked to build the project in
Go. Four options were weighed:

| Option | Keeps | Loses |
|---|---|---|
| All Go, two binaries | one toolchain, static binaries, Docker and gVisor libraries in the same language | lgtmaybe import, Pi Durable, pi-ai |
| Go host, TypeScript runner | Pi Durable, native Playwright | lgtmaybe import; still two toolchains |
| Python host, Go runner | lgtmaybe import | Pi Durable |
| Python and TypeScript (spec) | everything planned | nothing; two toolchains |

## Decision

All Go. One module, `github.com/MattJColes/feature-complete`, two binaries in
`cmd/fcx` and `cmd/fc-runner`. The trust boundary stays a process boundary
([0001](0001-split-along-the-trust-boundary.md)).

Each lost piece has a replacement:

| Planned | Replacement | Record |
|---|---|---|
| lgtmaybe as a library | Go ports with shared fixtures | [0002](0002-reuse-lgtmaybe-by-porting.md) |
| Pi Durable | DBOS Transact Go on SQLite behind `Runtime` | [0007](0007-durability.md) |
| pi-ai | official Go SDKs behind a `ModelClient` port | [0011](0011-model-access.md) |
| Playwright for Node | playwright-go | [0012](0012-browser-automation.md) |
| Click | Cobra | this record |

The docs tooling stays Python (MkDocs Material and the ported gate scripts,
run with `uv`), because it is copied from lgtmaybe and never ships to users.

**CLI library.** Cobra (`github.com/spf13/cobra`). It generates shell
completion and a command tree the docs generator can walk. Before code
existed, the CLI surface lived in `docs/cli-surface.yml`. Since MVP task 23 a
Go test dumps the Cobra tree to `docs/cli-tree.json`, and
`docs/generate_reference.py` turns it into the CLI reference. Commands not
built yet stay in `docs/cli-planned.yml`.

**Minimum Go version.** 1.26, set by DBOS v1.10.0 and openai-go v4.8.0.

## Consequences

- Distribution gets simpler: GoReleaser builds both binaries for Linux, macOS
  and Windows, the Homebrew formula is a binary install, and the container
  image needs no Python. PyPI is replaced by GitHub Releases and Homebrew
  ([distribution spec](https://github.com/MattJColes/feature-complete/blob/main/openspec/specs/distribution/spec.md)).
- Reuse of lgtmaybe costs more: every reused module is ported and tested.
- The ChatGPT subscription provider has no Go client, so it is dropped
  ([0011](0011-model-access.md)).
- Node is still present at run time, inside playwright-go's driver. It never
  runs fcx's own logic.
- The product spec's "Built on" column is out of date. The spec doc is the
  maintainer's to update; `docs/decisions/open-questions.md` lists the
  differences.

## Sources

- Product spec, "Architecture and Runtime" (Claude doc, revision 24).
- DBOS Go `go.mod` (`go 1.26.0`) at v1.10.0.
- openai-go `go.mod` (`go 1.26.0`) at v4.8.0.
- Cobra: <https://github.com/spf13/cobra>
