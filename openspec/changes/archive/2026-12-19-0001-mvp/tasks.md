# MVP Tasks

One task per pull request, in order. Each task names its side (`fc`,
`fc-runner` or `shared`), the spec requirements it implements, its inputs,
its outputs, and its acceptance test. The acceptance test is the red step:
write it first and watch it fail. A task is done when its test passes, its
docs pages lose their `TODO(task-N)` markers, and
`openspec validate --specs` still passes.

Docs pages marked `TODO(task-N)` are completed by task N. Boot and exercise
with evidence work before anything is posted anywhere; posting is Phase 2.

## 1. Go Module and the Trust Boundary

- **Side:** shared
- **Spec:** run-contract, "fc writes one request and starts the runner"; AGENTS.md, Architecture
- **Inputs:** the package layout in `ARCHITECTURE.md`.
- **Outputs:** `go.mod` (module `github.com/MattJColes/feature-complete`, `go 1.26.0`), `cmd/fc` and `cmd/fc-runner` that print their version, empty packages for every directory in the layout, `.golangci.yml`, a `go` job in `ci.yml`.
- **Acceptance test:** `tests/boundary_test.go` runs `go list -deps` on both commands and fails if `cmd/fc` reaches `internal/runner/...` or `cmd/fc-runner` reaches `internal/host/...`. Red: add a deliberate bad import, see it fail, remove it.
- **Docs:** `docs/how-to/install-the-cli.md` (build from source section).

- [x] 1.1 Red: boundary test fails on a planted import
- [x] 1.2 Green: module, commands and layout; CI runs `go vet`, `go test ./...`, golangci-lint
- [x] 1.3 Docs: build from source

## 2. Contract Types and Schema Validation

- **Side:** shared (`internal/contract`)
- **Spec:** run-contract, all requirements
- **Inputs:** `schemas/*.schema.json`, `examples/contract/`, `examples/report/`.
- **Outputs:** Go types for request, event, result, criterion, finding and evidence index; the schemas embedded with `go:embed`; `Validate(kind, bytes)` using an RE2-compatible JSON Schema validator; `CheckVersion(contract_version)`.
- **Acceptance test:** `internal/contract/contract_test.go` round-trips every example through the Go types and the validator with no diff, refuses a result with `contract_version` 2.0, and refuses an evidence path with `..`.
- **Docs:** `docs/reference/run-contract.md` (versioning section links the Go package).

- [x] 2.1 Red: round-trip and refusal tests over the examples
- [x] 2.2 Green: types, embed, validator choice recorded in the package doc
- [x] 2.3 Add `contract` to the reference page

## 3. Redaction Port

- **Side:** shared (`internal/core/redact`)
- **Spec:** evidence-delivery, "Text evidence is redacted twice"
- **Inputs:** lgtmaybe `src/lgtmaybe/engine/redact.py` and `tests/engine/test_redact.py` at commit `700e63c`.
- **Outputs:** `testdata/lgtmaybe/redact/` fixtures (input, expected output) generated once from lgtmaybe; `Redact(text, extraSecrets)` in Go, with a scanner where lgtmaybe uses atomic groups.
- **Acceptance test:** `redact_test.go` runs every fixture and requires byte-identical output; extra secrets (test user passwords) are redacted wherever they appear.
- **Docs:** `docs/explanation/data-and-privacy.md` (redaction section).

- [x] 3.1 Red: fixture parity test with no implementation
- [x] 3.2 Green: patterns and scanner
- [x] 3.3 Docs

## 4. Injection Defence Port

- **Side:** shared (`internal/core/injection`)
- **Spec:** intent-and-criteria, "Pull request text reaches the model only inside markers"; feature-map, "The map is read from the base branch and treated as untrusted"
- **Inputs:** lgtmaybe `engine/injection.py` and its tests.
- **Outputs:** `Wrap(family, text)` and `Neutralise(text)` for the families INTENT, DIFF, FEATUREMAP, PAGE, LOG, TESTS, LEADS.
- **Acceptance test:** a table test that forges each family's markers inside every other family's block and finds them neutralised; a fixture parity test with lgtmaybe for shared behaviour.
- **Docs:** `docs/explanation/security-model.md` (prompt injection section).

- [x] 4.1 Red: forged marker table test
- [x] 4.2 Green
- [x] 4.3 Docs

## 5. Verdict Rules v1

- **Side:** shared (`internal/core/verdict`)
- **Spec:** verdict-and-gating, all requirements
- **Inputs:** ADR 0009; `examples/report/`; `scripts/validate_examples.py` (the Python reference model).
- **Outputs:** `ValidEvidence`, `Sufficient`, `CriterionRule`, `RunRule`, `Gate` as pure functions; each result carries its rule ID.
- **Acceptance test:** a table test with one row per rule C1 to C8 and V1 to V6 and per gate row, plus a test that the sample report's statuses and verdict come out unchanged. Rows include "a model-sourced item never counts" and "a photo before the attempt window does not count".
- **Docs:** `docs/reference/verdict-rules.md`, `docs/reference/exit-codes.md` (point at the package).

- [x] 5.1 Red: rule table and sample report test
- [x] 5.2 Green
- [x] 5.3 Docs

## 6. Manifest Loading from the Base Branch

- **Side:** fc (`internal/host/config`)
- **Spec:** manifest-and-boot, "The manifest is read from the base branch in CI", "A missing or invalid manifest is not runnable"; cli-and-local, "Configuration layers and no stored secrets"
- **Inputs:** a git repo fixture with a manifest on base and a changed one on head.
- **Outputs:** `LoadManifest(repo, baseSHA, useHead bool)` returning the manifest, `config_changed`, and schema errors; config layering; `fc config` with the stored-secret refusal.
- **Acceptance test:** with the fixture, the base copy is used and `config_changed` is true; `useHead` is refused when `CI=true`; a manifest with an unknown key fails with the schema error; `fc config set model.api_key x` exits 3.
- **Docs:** `docs/how-to/write-a-manifest.md`, `docs/reference/manifest.md` (generator reads the schema; already generated).

- [x] 6.1 Red: fixture tests
- [x] 6.2 Green
- [x] 6.3 Docs: manifest how-to steps 1 to 4

## 7. Local Forge and the Run Key

- **Side:** fc (`internal/host/local`, `internal/host/forge`)
- **Spec:** cli-and-local, "fc verify runs a whole verification of a local change"; durability, "A run is one durable workflow keyed by the run key"
- **Inputs:** git repo fixtures: one commit ahead, uncommitted edits, a new untracked file.
- **Outputs:** the `Gateway` port and `Supports*` interfaces (ported from lgtmaybe `core/ports.py`); a local gateway that builds PR context from git with lgtmaybe's base resolution order; `RunKey()` with `repo_id` from the root commit and `worktree_digest` over tracked changes and untracked, non-ignored files.
- **Acceptance test:** each fixture gives the expected base, file list and run key; adding an untracked file changes the digest (the spike's finding 8).
- **Docs:** `docs/how-to/verify-before-you-push.md`.

- [x] 7.1 Red: fixture tests
- [x] 7.2 Green
- [x] 7.3 Docs

## 8. Launching the Runner

- **Side:** fc (`internal/host/launch`)
- **Spec:** run-contract, "fc writes one request and starts the runner", "The runner streams NDJSON events on stdout", "Contract versions are checked on both sides"; sandbox-hardening, "The runner and sandbox hold no forge secrets"
- **Inputs:** a fake `fc-runner` built in the test that echoes its environment and replays `examples/contract/run-events.ndjson`.
- **Outputs:** `Launch(ctx, request) (Result, error)`: writes the request, starts the runner with the allowlisted environment, reads events, validates each line, reads the result.
- **Acceptance test:** with `model.provider: anthropic` and `GITHUB_TOKEN`, `AWS_SECRET_ACCESS_KEY` and `ANTHROPIC_API_KEY` set, the fake runner sees only `ANTHROPIC_API_KEY`; with `model.provider: bedrock` it sees the `AWS_*` variables, `AWS_SESSION_TOKEN` included, and still no `GITHUB_TOKEN`; a non-JSON stdout line fails the run with a clear error; a runner that exits non-zero with no result gives `not_runnable`, reason `sandbox_unavailable`.
- **Docs:** `docs/explanation/how-a-run-works.md` (process diagram).

- [x] 8.1 Red: allowlist, stream and exit tests
- [x] 8.2 Green
- [x] 8.3 Docs

## 9. Durable Runtime on DBOS

- **Side:** fc-runner (`internal/runner/runtime`, `internal/runner/runtime/dbos`)
- **Spec:** durability, all requirements
- **Inputs:** `spikes/durable-evidence/` (code and FINDINGS.md).
- **Outputs:** the `Runtime` interface (`Start`, `Step`, `ChildRun`, `Usage`, `Close`), an in-memory implementation for unit tests, and the DBOS adapter: explicit `ApplicationVersion`, 5 recovery attempts, status lookup before start, `/r/<n>` on a version change, the two-step unsafe tool pattern with a per-boot epoch.
- **Acceptance test:** a test that runs a three-step workflow in a child process, kills it with SIGKILL inside step 2, relaunches, and sees steps 1 and 3 run once and step 2 twice (safe) or `interrupted` (unsafe); a version-change test that finishes under `/r/1` within 5 seconds instead of hanging.
- **Docs:** `docs/explanation/how-a-run-works.md` (durability section).

- [x] 9.1 Red: kill and resume tests, version change test
- [x] 9.2 Green: in-memory runtime, then the DBOS adapter
- [x] 9.3 Docs

## 10. Sandbox: Build, Network, Hardening and Boot

- **Side:** fc-runner (`internal/runner/sandbox`)
- **Spec:** manifest-and-boot, "Boot runs build, start, health and setup in order", "Test users log in with seeded fake passwords"; sandbox-hardening, "Egress is limited to the build allowlist, then closed", "Containers run with least privilege", "gVisor is used when available"
- **Inputs:** `testdata/apps/invoices/` (a small Go web app with a form, a JSON API, seeded users, a compose file and a deliberately broken variant).
- **Outputs:** a Docker driver: build through an allowlist proxy, an `--internal` run network, hardening flags, health polling, setup commands, `boot_failed` results with the failing step and its output, reading `password_env` from the app container.
- **Acceptance test:** the invoices app boots and answers health; from inside the app container a request to `example.com` fails; `docker inspect` shows non-root, `CapDrop: ALL`, read-only root, and the limits; the broken variant ends `boot_failed` naming `setup[1]`.
- **Docs:** `docs/explanation/security-model.md` (sandbox section), `docs/how-to/harden-runners-for-public-repos.md` (local section).

- [x] 10.1 Red: boot, egress, inspect and failure tests (skipped without Docker, required in CI)
- [x] 10.2 Green
- [x] 10.3 Docs

## 11. Browser, Target Lock and Recording

- **Side:** fc-runner (`internal/runner/browser`)
- **Spec:** exercise-and-evidence, "The agent gets a fixed tool set locked to the sandbox", "Each criterion runs as its own attempt"; ADR 0012
- **Inputs:** the booted invoices app from task 10.
- **Outputs:** playwright-go (`github.com/mxschmitt/playwright-go` v0.6401.0) against a Playwright server container on the internal network via `BrowserType.Connect` (the host-browser path was dropped, see ADR 0012); one context per attempt with video, a `.zip` HAR, and tracing without sources; no proxy (a managed Chrome policy, since the server ignores client launch flags); route-based origin lock, service workers blocked, WebSockets routed; per-role login storage state.
- **Acceptance test:** a page that links to an outside origin and opens a WebSocket to one gets `blocked_origin` for both; an attempt yields a non-empty WebM, `trace.zip` with one or more actions, and a HAR zip with bodies; `Video.SaveAs` works over `Connect`.
- **Docs:** `docs/how-to/open-a-trace.md`.

- [x] 11.1 Red: target lock and recording tests
- [x] 11.2 Green: server container path (the host path was dropped, see ADR 0012)
- [x] 11.3 Docs

## 12. Evidence Capture and Transcoding

- **Side:** fc-runner (`internal/runner/capture`)
- **Spec:** exercise-and-evidence, "UI evidence is a photo after the last action and a recording", "Every evidence item is indexed with its hash"; evidence-delivery, "Size caps drop media, never fail the run"
- **Inputs:** the recordings from task 11.
- **Outputs:** an evidence writer that writes once, hashes, sizes, redacts text kinds and appends to `evidence.json`; ffmpeg MP4 and GIF, WebP fallback; caps with `dropped`; removal of files no finished step recorded.
- **Acceptance test:** a WebM becomes an MP4 that `ffprobe` reports as H.264 `yuv420p` with `faststart`, and a GIF under 5 MB; a 7 MB GIF falls back to WebP; an oversized trace lands in `dropped`; every index entry's hash matches its file; the index validates against the schema.
- **Docs:** `docs/reference/evidence-index.md`, `docs/reference/report-format.md` (size caps).

- [x] 12.1 Red
- [x] 12.2 Green
- [x] 12.3 Docs

## 13. Model Client

- **Side:** fc-runner (`internal/runner/model`)
- **Spec:** ADR 0011; intent-and-criteria, "Criteria are Given/When/Then with surface, risk and source" (structured output)
- **Inputs:** recorded request and response fixtures for anthropic, bedrock, openai, openrouter and ollama.
- **Outputs:** `ModelClient.Complete(ctx, Request) (Response, error)` with tool calls and JSON schema output; adapters on anthropic-sdk-go and openai-go; the credential resolver ported from lgtmaybe; usage reporting.
- **Acceptance test:** each fixture replays through its adapter to the same internal response; a response that fails its schema is retried once then errors; a missing credential names the variable to set.
- **Docs:** `docs/how-to/choose-a-model.md`, `docs/how-to/verify-with-anthropic.md`, `docs/how-to/verify-with-openai.md`, `docs/how-to/verify-with-openrouter.md`, `docs/how-to/run-models-locally.md`.

- [x] 13.1 Red: fixture replay tests
- [x] 13.2 Green: anthropic first, then openai-compatible routes
- [x] 13.3 Docs

## 14. Intake and Intent

- **Side:** fc-runner (`internal/runner/stages/intent`)
- **Spec:** intent-and-criteria, "Intake classifies the change before anything boots", "Criteria are Given/When/Then with surface, risk and source", "lgtmaybe findings can be leads"
- **Inputs:** five recorded pull requests (docs only, config only, UI feature, API change, vague description) with scripted model responses.
- **Outputs:** path-rule classification with a triage model fallback; criteria generation with the Feature Map and leads; `criteria_proposed` event.
- **Acceptance test:** the docs-only change ends `not_applicable` with no container started; the vague description yields at least one `assumed` criterion; a `cli` criterion with `surfaces.cli: false` is dropped and named.
- **Docs:** `docs/explanation/evidence-and-verdicts.md` (criteria section).

- [x] 14.1 Red
- [x] 14.2 Green
- [x] 14.3 Docs

## 15. Exercise Loop and Tools

- **Side:** fc-runner (`internal/runner/agent`, `internal/runner/tools`)
- **Spec:** exercise-and-evidence, "Each criterion runs as its own attempt", "API and CLI evidence is the exchange or the transcript"; durability, "Tools declare a replay class", "A stale sandbox restarts the attempt"
- **Inputs:** the invoices app; a scripted model that drives each tool.
- **Outputs:** the per-criterion loop with `max_turns`; `browser`, `http`, `shell` and `check` tools with replay classes; attempts as child workflows with a sandbox epoch.
- **Acceptance test:** a scripted UI criterion produces a proposal and sufficient evidence; an API criterion produces an exchange item; killing the runner mid-submit and resuming gives `interrupted` and one submission; an attempt from an old epoch restarts as attempt 2.
- **Docs:** `docs/how-to/write-a-feature-map.md` (how the agent uses it).

- [x] 15.1 Red
- [x] 15.2 Green
- [x] 15.3 Docs

## 16. Baseline Sweep and Visual Comparison

- **Side:** fc-runner (`internal/runner/stages/sweep`)
- **Spec:** exercise-and-evidence, "The baseline sweep checks every touched page", "Visual comparison photographs base and head"; cost-and-budget, "Builds and base photos are cached"
- **Inputs:** an invoices app variant with a console error, a 500 on one endpoint, an unlabelled button and a layout change.
- **Outputs:** console, failed request, server log and axe collection per touched page and viewport; base and head photos with a diff; findings anchored to routes; base photo cache.
- **Acceptance test:** each seeded problem appears as one finding citing its evidence; a second run on the same base reuses cached base photos.
- **Docs:** `docs/how-to/read-a-report.md` (sweep section).

- [x] 16.1 Red
- [x] 16.2 Green
- [x] 16.3 Docs

## 17. Test Audit and Revert Check

- **Side:** fc-runner (`internal/runner/stages/testaudit`)
- **Spec:** test-audit, all requirements
- **Inputs:** an invoices app change with three new tests, one of which passes without the change, and one change whose tests need a new helper.
- **Outputs:** suite run in the sandbox, new test discovery, the revert tree, findings, `test_result` items.
- **Acceptance test:** the passing-without-change test gets a `revert-check-pass` finding; the helper case skips the revert check with a reason; a mock-everything test gets a `low` finding.
- **Docs:** `docs/explanation/evidence-and-verdicts.md` (test audit section).

- [x] 17.1 Red
- [x] 17.2 Green
- [x] 17.3 Docs

## 18. Verdict Stage, Budgets and the Result

- **Side:** fc-runner (`internal/runner/stages/verdict`)
- **Spec:** verdict-and-gating, "Run rules V1 to V6 decide the verdict"; cost-and-budget, "Budgets stop the run cleanly", "Model tiers send cheap work to a cheap model"; run-contract, "The runner writes one result and an evidence index"
- **Inputs:** outputs of tasks 14 to 17.
- **Outputs:** the run workflow wiring every stage; budget tracking and `budget` events; `run-result.json`.
- **Acceptance test:** a run with `max_usd` reached after criterion 3 of 5 marks 4 and 5 `not_attempted` and warns `budget_exhausted`; every result validates; a boot failure still writes a result and exits 0.
- **Docs:** `docs/how-to/set-budgets-and-triggers.md` (budgets section).

- [x] 18.1 Red
- [x] 18.2 Green
- [x] 18.3 Docs

## 19. Rendering

- **Side:** shared (`internal/core/render`)
- **Spec:** evidence-delivery, "report.html is one offline file rendered by fc", "The Markdown summary follows a fixed shape"; cli-and-local, "Output formats"
- **Inputs:** `examples/report/` and its mock `report.html`.
- **Outputs:** `report.md`, `report.html` (`html/template`), JSON, `agent`, `human` and SARIF 2.1.0 renderers, with lgtmaybe's SARIF fingerprint keys.
- **Acceptance test:** golden files from the sample report for each format; `report.html` loads in Playwright with no network requests and no console errors; a `<script>` in reasoning renders as text; SARIF validates against the 2.1.0 schema.
- **Docs:** `docs/reference/report-format.md`, `docs/how-to/read-a-report.md`, `docs/how-to/upload-findings-as-sarif.md`.

- [x] 19.1 Red: goldens and the offline test
- [x] 19.2 Green
- [x] 19.3 Docs

## 20. fc verify End to End

- **Side:** fc (`internal/host/cli`)
- **Spec:** cli-and-local, "fc verify runs a whole verification of a local change", "Exit codes follow the gate"
- **Inputs:** tasks 1 to 19; `testdata/apps/invoices/` with a branch that adds CSV export and ignores the date filter.
- **Outputs:** the Cobra `verify` command wiring config, local forge, launch and rendering; exit codes 0 to 3; `fc doctor`'s boot, health, setup, login and photo checks, through the same request and launch path.
- **Acceptance test:** an end-to-end test (CI, Docker required, scripted model) that runs `fc verify` on the seeded branch and gets `failed`, exit 1, criterion 2 `failed` by C2 with a failed check, and a `report.html` whose evidence opens.
- **Docs:** `docs/tutorial/verify-your-first-change.md`, `docs/how-to/verify-before-you-push.md`, `docs/reference/cli.md` (switch the generator to the Cobra tree), `docs/how-to/check-your-setup-with-fcx-doctor.md` and `docs/how-to/write-a-manifest.md` (the boot checks).

- [x] 20.1 Red: the end-to-end test
- [x] 20.2 Green
- [x] 20.3 Docs: the tutorial works start to finish

## 21. fc init and fc doctor

- **Side:** fc
- **Spec:** manifest-and-boot, "fc init drafts a manifest from what the repo has", "fc doctor proves the manifest works"
- **Inputs:** repo fixtures for Next.js, FastAPI and Rails layouts; the invoices app.
- **Outputs:** `fc init` detection and drafting; `fc doctor` checks with fixes.
- **Acceptance test:** each fixture drafts a manifest that validates and matches its example in `examples/manifests/` on build, start and tests; `fc doctor` passes on the invoices app and fails with "start Docker" when the socket is missing.
- **Docs:** `docs/how-to/write-a-manifest.md`, `docs/how-to/check-your-setup-with-fcx-doctor.md`.

- [x] 21.1 Red
- [x] 21.2 Green
- [x] 21.3 Docs

## 22. Feature Map Lint and fc map init

- **Side:** fc (lint, command), fc-runner (crawl)
- **Spec:** feature-map, "The map follows the feature entry contract", "fc map init drafts a map by crawling"
- **Inputs:** `examples/feature-map.md`; the invoices app.
- **Outputs:** a map linter; `fc map init` crawl that never submits forms.
- **Acceptance test:** the example map lints clean; removing a `Gotchas` section gives one warning; a crawl of the invoices app drafts entries for its pages and the app's submission count stays 0.
- **Docs:** `docs/how-to/write-a-feature-map.md`.

- [x] 22.1 Red
- [x] 22.2 Green
- [x] 22.3 Docs

## 23. fc report, fc criteria and fc drive

- **Side:** fc
- **Spec:** cli-and-local, "Supporting commands exist for the manifest and map"
- **Inputs:** a finished run folder.
- **Outputs:** `fc report <dir>` re-render; `fc criteria` (intent only); `fc drive` (boot and open a headed browser with the target lock). `fc drive` stays hidden: it checks the display, the manifest and `--role`, then stops, because where its headed browser runs is open question 25.
- **Acceptance test:** `fc report` on the sample report reproduces the golden files; `fc criteria` on the seeded CSV-export branch prints the two criteria its description states and starts no container. This line first said five, the sample report's count; the seeded branch states two, and the scripted model returns those two.
- **Docs:** `docs/reference/cli.md` (regenerated, now from the Cobra tree).

- [x] 23.1 Red
- [x] 23.2 Green
- [x] 23.3 Docs

## 24. First Release Build

- **Side:** shared
- **Spec:** distribution, "GoReleaser builds both binaries for every platform", "The image carries everything a run needs"
- **Inputs:** tasks 1 to 23.
- **Outputs:** `.goreleaser.yaml`, the `Dockerfile` with the pinned Playwright driver, its Node and ffmpeg (Chromium 1248 runs from the pinned browser image and axe is embedded in `fc-runner`); `release.yml` called by release-please; Homebrew cask generation.
- **Acceptance test:** `goreleaser release --snapshot --clean` builds every target in CI; the image runs `fc doctor --no-boot` against the invoices app with networking limited to the sandbox and makes no request to npm or nodejs.org. Doctor skips the boot in the image because booting from it needs `fc-runner` on the run network (open question 10, phase 2); `TestDoctorPassesOnTheInvoicesApp` proves the boot from the host.
- **Docs:** `docs/how-to/install-the-cli.md`, `docs/how-to/releasing.md`.

- [x] 24.1 Red: snapshot build and offline image test
- [x] 24.2 Green
- [x] 24.3 Docs

## Later Phases (Planned, Not Part of This Change)

Each gets its own change folder when it starts.

- **Phase 2, CI and GitHub:** GitHub gateway port with sticky comment and
  check run; the post job and artifact validator; the composite Action;
  evidence stores (artifact, branch, S3 and R2, GCS, Azure Blob); slash
  commands; the GitHub App identity; CI state caching. Gate: catches a seeded
  bug that passes CI and lgtmaybe.
- **Phase 3, security and GitLab:** baseline probe, then ZAP and nuclei at
  `standard`; GitLab gateway with uploads and the CI template; `fc map
  refresh` in CI; Gitea and Azure DevOps posting. Gate: low false positives on
  real team pull requests.
- **Phase 4, scale:** parallel criteria, remote sandboxes, CLI and worker
  surfaces, fix suggestions.
