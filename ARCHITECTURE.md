# Architecture

A map of **feature-complete**: the two binaries, the Go package layout, the
ports, and how one run flows from a pull request to a posted verdict. For the
reasons behind each choice, read the ADRs in
[`docs/decisions/`](docs/decisions/). For the rules you must not break, read
[`AGENTS.md`](AGENTS.md). Per-capability behaviour lives in
[`openspec/specs/`](openspec/specs/).

The MVP is built: `fcx verify` runs locally end to end. Posting to forges,
CI, evidence stores and the security probe are later phases. The layout
below still lists their packages, so the trust boundaries stay clear before
they are built.

## Design in One Breath

Two binaries from one Go module, split where trusted code meets pull request
code. `fcx` is the host: it reads the pull request, holds the code host
tokens and posts. `fc-runner` is the sandbox side: it runs the agent loop,
boots the app in containers, drives it and records evidence. They share pure
code (verdict rules, redaction, rendering, the contract types) and nothing
else.

```mermaid
flowchart LR
  subgraph Host["fcx (holds forge tokens)"]
    CLI[CLI / CI entrypoint]
    Forge[Forge adapters<br/>GitHub, GitLab, Gitea, Azure DevOps, local]
    Post[Validate, re-run rules,<br/>render, post]
    Store[Evidence store adapters]
  end
  subgraph Runner["fc-runner (model creds only)"]
    Durable[Durable runtime<br/>DBOS on SQLite]
    Agent[Agent loop + tools]
    Capture[Evidence capture<br/>video, photo, trace, HAR, logs]
  end
  subgraph Sandbox["Sandbox (no secrets, no egress)"]
    App[App + services]
    Browser[Playwright server]
  end
  CLI -->|run-request.json| Durable
  Durable --> Agent
  Agent -->|browser, HTTP, shell| Sandbox
  Agent --> Capture
  Durable -->|NDJSON events| CLI
  Durable -->|run-result.json + evidence/| Post
  Forge --> CLI
  Post --> Store
  Post --> Forge
```

## Project Layout

```
feature-complete/
├── cmd/
│   ├── fc/                    # host binary: main.go only
│   └── fc-runner/             # runner binary: main.go only
├── internal/
│   ├── contract/              # Go types for run-request, run-event, run-result,
│   │                          #   criterion, finding, evidence; schema embed + validation
│   ├── core/                  # pure, imported by both sides, no I/O
│   │   ├── buildinfo/         #   release version stamped by the go command
│   │   ├── verdict/           #   verdict rules v2 (C1-C8, V1-V6) and the gate
│   │   ├── redact/            #   secret redaction, ported from lgtmaybe
│   │   ├── injection/         #   untrusted block wrapping, marker families
│   │   ├── comment/           #   markers, watermarks, defang, code spans
│   │   ├── featuremap/        #   Feature Map parsing; the entries for a criterion
│   │   └── render/            #   report.md, report.json, report.html, SARIF, terminal
│   ├── host/                  # fcx only
│   │   ├── cli/               #   Cobra commands: verify, doctor, criteria, post, mcp
│   │   ├── config/            #   defaults, user file, repo manifest, flags
│   │   ├── forge/             #   Forge, PRLocator, ReviewGateway-style port, Supports*
│   │   ├── github/            #   REST adapter, check runs, sticky comment
│   │   ├── gitlab/            #   REST adapter, uploads, commit status
│   │   ├── gitea/             #   REST adapter
│   │   ├── azuredevops/       #   REST adapter
│   │   ├── local/             #   git worktree as a forge with no posting
│   │   ├── slash/             #   /fc verify, /fc criteria, /fc rerun; write gate
│   │   ├── federation/        #   CI OIDC to AWS, GCP, Azure for stores
│   │   ├── evidencestore/     #   EvidenceStore port; s3, gcs, azblob, branch, artifact
│   │   ├── artifact/          #   post-side validation of the runner's output
│   │   ├── launch/            #   starts fc-runner with the allowlisted env
│   │   └── mcp/               #   fcx mcp: verify_changes over stdio
│   └── runner/                # fc-runner only
│       ├── app/               #   wiring: reads the request, starts the workflow
│       ├── runtime/           #   Runtime interface; runtime/dbos is the only adapter
│       ├── model/             #   ModelClient port; anthropic, openai, genai adapters
│       ├── agent/             #   the tool loop, attempts with a sandbox epoch, ui recording
│       ├── stages/            #   intent, boot, exercise, sweep, testaudit, probe, verdict
│       ├── tools/             #   browser, http, shell, check; replay class per tool
│       ├── sandbox/           #   Docker driver: build proxy, internal network, hardening
│       ├── browser/           #   playwright-go client, target lock, axe injection
│       ├── capture/           #   evidence writer, ffmpeg transcode, evidence.json
│       └── probe/             #   baseline checks; zap and nuclei drivers
├── schemas/                   # JSON Schema 2020-12, the contract's source of truth;
│                              #   schemas.go embeds them for internal/contract
│   └── model/                 #   schemas of model replies, sent with each call
├── openspec/                  # living specs and the MVP change
├── docs/                      # MkDocs site and ADRs
├── examples/                  # manifests, Feature Map, workflows, sample report
├── spikes/durable-evidence/   # the durability and evidence spike
├── scripts/                   # doc readability, example validation
└── testdata/lgtmaybe/         # fixtures copied from lgtmaybe for parity tests
```

`tests/boundary_test.go` holds the import rule: `go list -deps ./cmd/fcx`
contains no `internal/runner/...` package, and `./cmd/fc-runner` contains no
`internal/host/...` package. `internal/core/...` and `internal/contract/...`
link neither side. Each command must also link its own side, so the rule can
never pass by testing nothing.

## Ports

| Port | Package | Adapters | Fake for tests |
|---|---|---|---|
| `Gateway` (PR context, summary, issue comment) | `internal/host/forge` | github, gitlab, gitea, azuredevops, local | `forgetest.Fake` |
| `SupportsStickyComment` | `internal/host/forge` | github, gitlab, gitea, azuredevops | yes |
| `SupportsEvidenceUpload` | `internal/host/forge` | gitlab | yes |
| `SupportsInlineFindings` | `internal/host/forge` | github, gitlab | yes |
| `SupportsCheckRun` | `internal/host/forge` | github (check run), gitlab, gitea, azuredevops (commit status) | yes |
| `EvidenceStore` | `internal/host/evidencestore` | s3 (and R2), gcs, azblob, branch, artifact | `memstore` |
| `ModelClient` | `internal/runner/model` | anthropic (direct, Bedrock, Vertex), openai (direct, Azure, compatible routes), genai | scripted fake |
| `Runtime` | `internal/runner/runtime` | dbos | in-memory runtime |
| `Sandbox` | `internal/runner/sandbox` | docker | process fake |
| `Browser` | `internal/runner/browser` | playwright-go | recorded fake |

## One Run, Step by Step

1. **Resolve.** `fcx verify` or a CI entrypoint builds a `PRLocator`, fetches
   the pull request context through the forge, and reads the manifest and
   Feature Map from the base branch. No manifest means `not_runnable`.
2. **Triage.** Docs-only, config-only, infrastructure-only or
   library-internal changes end as `not_applicable` without booting anything.
3. **Request.** `fcx` writes `run-request.json` (criteria seed, manifest,
   budgets, model choice, the [run key](docs/reference/glossary.md#run-key))
   and starts `fc-runner` with an allowlisted environment.
4. **Intent.** The runner turns the pull request into numbered criteria,
   each tagged `ui`, `api` or `cli`, with a risk and a `stated` or `assumed`
   source. The criteria event lets `fcx` post them before the rest finishes.
5. **Boot.** The sandbox driver builds the head image through the build
   proxy, then starts the app and its services on an internal network with a
   Playwright server beside it. It waits for `app.health`.
6. **Exercise.** For each criterion, a child workflow runs the agent loop
   with browser, HTTP and shell tools. Every tool call writes evidence.
   Then the baseline sweep checks touched pages for console errors, 4xx and
   5xx responses, server log errors, axe violations and visual change against
   base.
7. **Test audit.** Run the suite on the head, then revert the source change
   and keep the new tests. A new test that still passes is flagged.
8. **Security probe.** At `baseline` or `standard`, probe new and changed
   routes inside the sandbox only.
9. **Verdict.** The runner proposes per-criterion results; the rules in
   `internal/core/verdict` check evidence and decide. The runner writes
   `run-result.json` and `evidence/evidence.json`.
10. **Post.** `fcx` validates the output, re-runs the rules, renders the
    reports, uploads evidence to the store, and posts the sticky summary,
    inline findings and check run. The exit code follows the gate.

In CI, steps 1 to 9 run in the verify job and step 10 in the post job, which
never checks out pull request code
([0003](docs/decisions/0003-fork-safety-inverts-lgtmaybe.md)).

## Durability

The run is one DBOS workflow keyed by the run key. Stages are steps; each
criterion attempt is a child workflow with its own ID and a sandbox epoch.
After a crash, relaunching with the same request resumes: finished steps
return their recorded output, replay-safe tools run again, and an unsafe tool
whose intent row exists without a result returns `interrupted` instead of
running twice. Sandbox state is not durable, so a resumed attempt with a
stale epoch reboots the sandbox and starts the attempt again.
[0007](docs/decisions/0007-durability.md) has the detail;
[`spikes/durable-evidence/`](spikes/durable-evidence/) proves it.

## Distribution

GoReleaser builds both binaries for Linux, macOS and Windows (the runner's
sandbox works on Linux and on Docker Desktop through the release image).
Releases go to GitHub Releases, a GHCR image with the browser, ffmpeg and
probe tools, a Homebrew formula in `MattJColes/tap`, a composite GitHub
Action and a GitLab CI template. See the distribution spec in
[`openspec/specs/distribution/spec.md`](openspec/specs/distribution/spec.md).
