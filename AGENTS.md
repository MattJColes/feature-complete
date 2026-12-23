# AGENTS.md

Guidance for agents working in **feature-complete**, a tool that proves a pull
request works by running it. Read this before writing code. It records
decisions that are **made, not options**: what you must not break, and where
to look. For how a feature behaves, follow its pointer (`docs/explanation/`,
`ARCHITECTURE.md`, `openspec/specs/` or `docs/decisions/`).

## Finding work

Follow the [Phase 4 tasks](openspec/changes/0007-phase-4-scale/tasks.md)
from task 81, one task per pull request. Keep routine tests, review and CI
on each change. Track complex, human-led and paid checks in
[final acceptance](plan/README.md#final-acceptance). Keep paid benchmarking
paused until that stage and an approved budget. Earlier gates stay recorded
in the [plan](plan/README.md).

## What This Is

feature-complete reads what a pull request says it does and restates it as
numbered Given/When/Then acceptance criteria. It boots the app from the
pull request head in a sandbox with no secrets and no way out, then drives
each criterion through a real browser, HTTP and a shell. It audits the pull
request's tests with a revert check, counts sweep responses that need
redaction, and posts a verdict backed by videos, photos, traces and data
to GitHub, GitLab, Gitea, Azure DevOps or the terminal.

It is the runtime companion to [lgtmaybe](https://github.com/MattJColes/lgtmaybe).
lgtmaybe reads the diff. feature-complete runs it.

**The wedge:** evidence. Every verdict links to proof a reviewer can open, and
a rule, not the model, decides whether that proof is enough.

**Supported Go:** 1.26 and later (DBOS Transact Go needs it). CI runs Linux
and macOS; the runner's sandbox needs Linux containers.

## Non-Negotiables

- **Never run pull request code outside the sandbox.** No `go run`, `npm
  install`, `make` or test command from the pull request head runs on the CI
  runner or your machine. It runs in a container started by `fc-runner`.
- **The sandbox and `fc-runner` hold no secrets.** `fcx` holds code host
  tokens and store credentials. `fc-runner` holds model credentials only. The
  sandbox holds nothing. `fcx` starts `fc-runner` with an allowlisted
  environment, never the full one ([0001](docs/decisions/0001-split-along-the-trust-boundary.md)).
- **Evidence or it did not happen.** A criterion is `verified` only when
  [`internal/core/verdict`](docs/decisions/0009-verdict-rules.md) finds valid
  evidence of the required kinds. The model can propose; the rules can only
  move a result away from `verified`, never towards it.
- **TDD, always: red, green, refactor.** Write the task's acceptance test
  first, watch it fail, write the least code that passes, then refactor. A
  diff that adds code without a test is rejected.
- **Structured output only.** Every model call returns JSON checked against a
  schema in `schemas/`. Never parse prose.
- **Errors surface; never swallow them.** A failed run exits non-zero with a
  reason, and a posted result says what failed. `not_runnable` always names
  its reason.

## Key Decisions (Do Not Relitigate)

Each one has an ADR in [`docs/decisions/`](docs/decisions/).

- **Language:** Go for both binaries, one module
  ([0010](docs/decisions/0010-go-for-both-binaries.md)). **Licence:** MIT.
- **Two binaries split on the trust boundary:** `fcx` (host) and `fc-runner`
  (sandbox side), talking through `run-request.json`, NDJSON events and
  `run-result.json` ([0001](docs/decisions/0001-split-along-the-trust-boundary.md)).
- **lgtmaybe is ported, never imported.** Its forge gateways, redaction,
  injection defence, comment markers, slash gate, renderers, config and
  credential chain are ported to Go with fixture parity tests
  ([0002](docs/decisions/0002-reuse-lgtmaybe-by-porting.md)).
- **Fork safety inverts lgtmaybe.** The verify job runs on `pull_request`
  with a read-only token and posts nothing. The post job runs on
  `workflow_run`, never checks out pull request code, validates the artifact
  and re-runs the verdict rules ([0003](docs/decisions/0003-fork-safety-inverts-lgtmaybe.md)).
- **Manifest and Feature Map come from the base branch,** read with `git show
  <base>:<path>`. A pull request that edits them gets a `config_changed`
  warning, not the new config ([0004](docs/decisions/0004-manifest-and-feature-map-from-base.md)).
- **Closed egress.** The build phase goes through an allowlist proxy; the run
  phase is on a Docker `--internal` network. Browser and HTTP tools are locked
  to the sandbox origin in code ([0005](docs/decisions/0005-sandbox-has-no-secrets-and-closed-egress.md)).
- **Verdict from rules over evidence,** five verdicts: `verified`,
  `partially_verified`, `failed`, `not_runnable`, `not_applicable`
  ([0006](docs/decisions/0006-verdict-from-rules-over-evidence.md),
  [0009](docs/decisions/0009-verdict-rules.md)).
- **Durability:** DBOS Transact Go on SQLite behind a `Runtime` interface,
  keyed by the [run key](docs/reference/glossary.md#run-key). Tools are
  replay-safe or not; an unsafe call that was interrupted is never repeated
  blind ([0007](docs/decisions/0007-durability.md)).
- **Evidence stores** are ports with a capability URL scheme, never signed
  URLs. Private GitHub repos default to artifact only
  ([0008](docs/decisions/0008-evidence-stores.md)).
- **Models** through official Go SDKs behind one `ModelClient` port, keyless
  for Bedrock, Vertex and Azure ([0011](docs/decisions/0011-model-access.md)).
- **Browser:** playwright-go against a Playwright server container; ffmpeg
  makes the MP4 and the preview ([0012](docs/decisions/0012-browser-automation.md)).
- **Security probe:** `off` skips the passive count and its warning. Both
  `baseline` (default) and `standard` currently count sweep responses with
  redaction matches and emit `probe_tool_missing`. Exclusions affect only
  this count. Always redact evidence. The [planned sandbox probe](docs/decisions/0013-security-probe-tooling.md)
  uses native Go checks for access control, headers, cookies, CORS and
  exposed data at `baseline`. `standard` adds ZAP and nuclei.
- **Outside calls** go to a gateway in the run network that answers from
  committed fake files, then with model-written answers, then refuses. No
  real credential enters the run; sign-in uses tokens minted per run
  ([0014](docs/decisions/0014-fakes-for-outside-calls.md)).
- **On macOS** `fc-runner` runs in the release image and joins each run
  network ([0015](docs/decisions/0015-runner-in-a-container-on-macos.md)).
- **Mutation tools** (gremlins, mutmut, Stryker) ship in their own image,
  pinned by digest in `fc-runner` and installed with no network
  ([0016](docs/decisions/0016-mutation-tools-in-a-pinned-image.md)).
- **CLI:** Cobra. **Posted output names the model, never a cost.**

Open questions and their defaults live in
[`docs/decisions/open-questions.md`](docs/decisions/open-questions.md). Work
from the default; do not block on the question.

## Architecture

Detail: [`ARCHITECTURE.md`](ARCHITECTURE.md) and
[`docs/explanation/how-a-run-works.md`](docs/explanation/how-a-run-works.md).

- `cmd/fcx` and `cmd/fc-runner` are thin; wiring lives in
  `internal/host/cli` and `internal/runner/app`.
- `internal/host/...` may import `internal/core/...` and
  `internal/contract/...`, never `internal/runner/...`. The reverse holds for
  the runner. `tests/boundary_test.go` checks both with `go list -deps`.
- **Ports and adapters.** Forges (`internal/host/forge`), evidence stores
  (`internal/host/evidencestore`), models (`internal/runner/model`), the
  durable runtime (`internal/runner/runtime`) and the sandbox
  (`internal/runner/sandbox`) are interfaces. Adapters implement them; tests
  use fakes. **Never overload "provider" for a code host:** a model has a
  provider, a code host is a [forge](docs/reference/glossary.md#forge).
- **Optional capabilities are `Supports*` interfaces** the host probes for and
  skips when absent: `SupportsStickyComment`, `SupportsEvidenceUpload`,
  `SupportsInlineFindings`, `SupportsCheckRun`, `SupportsRiskMarker`.
  Declare only what the host can serve.
- **The run is a pipeline of stages:** intent, boot, sweep, exercise, test audit,
  verdict. Each stage is a durable step or child workflow;
  each criterion attempt is a child workflow.
- **The contract is versioned.** `contract_version` is `MAJOR.MINOR`. A new
  optional field is a minor bump; anything else is major. `fcx` rejects a
  result from a different major.
- **Deliberately skipped** (do not add without a written reason): plugin
  framework, event bus, a second durable backend.

## Security Rules

Two concerns: our own hardening, so a malicious pull request cannot subvert
us, and what we probe for in the app.

- Pull request text, diffs, commit messages, the app's own output, page
  content, logs and test output are untrusted everywhere they flow.
- **Injection defence** (`internal/core/injection`): every untrusted block
  gets its own [marker family](docs/reference/glossary.md#marker-family)
  (INTENT, DIFF, FEATUREMAP, PAGE, LOG, TESTS, LEADS), and forged markers of
  every family are neutralised in every block. A new untrusted block gets a
  new family and a test.
- **Redaction before egress** (`internal/core/redact`): everything sent to a
  model and every evidence file is redacted first. Parity with lgtmaybe is
  held by the shared fixtures in `testdata/lgtmaybe/redact/`. An evidence item
  whose redaction failed cannot verify a criterion.
- **Target lock:** the browser routes `**` and refuses any origin that is not
  the sandbox app; service workers are blocked; WebSockets are routed; the
  HTTP client checks the origin before every request. The probe tools get the
  same allowlist.
- **Container hardening:** non-root, `--cap-drop ALL`, `no-new-privileges`,
  read-only root filesystem, memory, CPU and PID limits, gVisor when present
  and required for opted-in forks.
- **The post job trusts nothing from the verify job.** It checks the
  artifact's schema, SHA-256 sums, sizes, content types and paths, re-runs the
  verdict rules, re-renders the report and defangs Markdown. It never
  publishes HTML the runner built.
- **Slash commands:** `created` events only, from a user with write access,
  checked fail-closed.
- **Tests are mandatory** for redaction, injection, the verdict rules, the
  artifact validator and the target lock. Each has a table test in its
  package.

## Conventions

- **Conventional commits** (`feat:`, `fix:`, `docs:`, `spec:`, `chore:`,
  `ci:`, `deps:`, `spike:`), checked by `commitlint.yml` so release-please can
  version. The allowed types live in `commitlint.config.cjs`.
- **Workflows** pin every action by full commit SHA with a version comment,
  set top-level `permissions`, and check out with `persist-credentials:
  false`. `tests/test_workflows.py` checks all three; Dependabot moves the
  pins.
- **Go:** `gofmt`, `go vet` and `golangci-lint` clean. Errors are wrapped with
  `%w`. No package-level mutable state. Context first in every signature that
  does I/O.
- **Docs** are Diátaxis (tutorial, how-to, reference, explanation), built with
  MkDocs Material and deployed by `docs.yml`. `mkdocs build --strict` fails on
  a broken link or anchor.
- **Generated docs: regenerate, never hand-edit.** `docs/reference/manifest.md`
  comes from `schemas/manifest.schema.json`, `docs/reference/cli.md` from
  the Cobra tree (dumped to `docs/cli-tree.json` by
  `FC_UPDATE_GOLDEN=1 go test ./internal/host/cli -run TestCLITreeIsCurrent`)
  and `docs/cli-planned.yml`, and `docs/llms.txt` and
  `docs/llms-full.txt` from the nav. Run `uv run python docs/generate_reference.py`
  and `uv run python docs/generate_llms_txt.py`; freshness tests fail when
  you forget.
- **Docs prose** follows
  [`docs/how-to/write-docs.md`](docs/how-to/write-docs.md): written for an
  engineer new to the project, short sentences, project terms linked to the
  glossary, Australian spelling, no em dashes. `tests/docs/test_readability.py`
  gates it, and its `NOT_YET_PASSING` list can only shrink.
- **Schemas and examples agree.** `scripts/validate_examples.py` validates
  every file in `examples/` against its schema in CI.
- **Numbers:** a cap, timeout or budget we have not measured is a default to
  tune and says so. Never present it as measured.

## Living Specs (OpenSpec)

`openspec/specs/<capability>/spec.md` are the living domain specs.
For routine fixes, start with a failing test. Use a short plan for work with
several steps. Write a proposal when a new contract, trust boundary or
migration needs agreement before implementation. Fold lasting decisions
into the relevant living specs and archive completed changes.

Treat `openspec/changes/archive/` and the original `plan/spec-prompt.md` as
history. Read them only to investigate past decisions. Check discrepancies
against the current task, schemas, tests and code before changing behaviour.

- Each requirement's first line contains SHALL or MUST (the validator reads
  only that line), and each has at least one `#### Scenario:` in WHEN/THEN
  form. Keep requirement text within 500 characters and the whole section
  under 40 lines. Move edge cases into scenarios.
- **Anchors.** As in lgtmaybe, a requirement is bound to its code by an
  `<!-- anchor: <id> -->` comment in its section and an ast-grep rule (Go
  grammar) under that id in the capability's `anchors.yml`.
  `tests/specs/test_anchors.py` checks the ids match and each rule matches
  exactly one place. A requirement gets its anchor in the task that builds
  it; one whose code does not exist yet has none.
- `npx -y @fission-ai/openspec@2.4.1 validate --all --strict` must stay green.
- At the end of a task, update the requirement sections your change made
  stale, as targeted edits. Most tasks need no spec change.
