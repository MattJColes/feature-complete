# Historical brief for the initial specification

> This work is complete. For current instructions, read [AGENTS.md](../AGENTS.md).

You are writing the specification and documentation for a new open-source tool called **feature-complete**, in a new repository named `feature-complete`, with its docs site hosted at `https://feature-complete.coles.codes/`.

> **Repo:** <https://github.com/MattJColes/feature-complete> already exists with starter files: `README.md`, `LICENSE` (MIT), `.gitignore`, `.gitattributes`, `.editorconfig`, `SECURITY.md`, `CONTRIBUTING.md`, a stub `AGENTS.md` and `plan/` (this prompt and the phase plan). Keep the README's pitch and update it as the specs firm up. Replace the stub `AGENTS.md` with the full one. Tick items off in `plan/README.md` as you finish them.
>
> **Name:** `feature-complete` is the working name. If the user gives you a different name, use it everywhere: repo, package names, CLI binary, marker family, config file name, bot name and docs subdomain (`<name>.coles.codes`).
 Your job in this session is to produce the specs, schemas, examples, decision records, task plan and one small verification spike. Do not build the product. Every claim about another tool's API must come from its source or docs, read during this session, not from memory.

## 1. What feature-complete Is

feature-complete proves a pull request does what it says by running it. For each PR it:

1. Reads the intent (title, body, linked issues, commits, diff) and restates it as numbered acceptance criteria in Given/When/Then form, each tagged with a surface (ui, api, cli) and a risk level. Criteria it had to infer are marked `assumed`. They post first as a sticky comment that the author can correct.
2. Boots the app from the PR head inside an isolated sandbox, using a repo manifest (`.feature-complete.yml`).
3. Drives the running app against each criterion through tools (Playwright browser, HTTP client, shell inside the sandbox), and runs a baseline sweep on touched pages and endpoints: console errors, 4xx and 5xx responses, server log errors, axe accessibility violations, and a base vs head visual comparison at desktop and mobile widths.
4. Audits the PR's tests: maps them to criteria, runs the suite, then reverts the source changes while keeping the new tests and runs them against base. A new test that still passes on base is not testing the change.
5. Runs a lightweight security probe scoped to routes and endpoints the PR added or changed, only against the sandbox it booted.
6. Produces an evidence-backed verdict (`verified`, `partially_verified`, `failed`, `not_runnable`) and posts it to GitHub, GitLab or the terminal, with photos, videos and data as proof.

It sits on the "verification" layer of Lauren Tan's (poteto) trust pyramid: codebase, static analysis, verification, prose, human review, with cost rising toward the bottom. Its sibling tool **lgtmaybe** (an LLM diff reviewer by the same author) covers static analysis and the prose read of the diff, and deliberately never runs PR code. feature-complete is the runtime half.

Lauren Tan's principles that the design must embody:

- **Verification is infrastructure.** "Done" means evidence, not a green compile or the agent saying it checked.
- **Build the lever.** The manifest plus `fc drive` give humans and agents the same repeatable way to boot and operate the app.
- **Give the agent a map of reality.** A per-repo Feature Map (`.feature-complete/feature-map.md`) lists user-facing features, how to reach them, which test user sees them and known traps. It is refreshed from main.
- **Context engineering is the human's job.** The agent restates intent before testing, and the author can correct it.
- **Plan by touching reality.** Plans come from a snapshot of the running app, not only the diff.
- **Parallelism comes after trust.** One agent per PR first. Parallel workers per criterion come later.

## 2. Read These First

Read before writing anything. Take notes on what you will reuse, with file paths.

1. **The product spec.** "feature-complete: Product Spec" (the user will paste it or link it). It is the source of truth for scope. Where this prompt and the spec disagree, the spec wins. Record any disagreement in `docs/decisions/open-questions.md`.
2. **lgtmaybe** at `https://github.com/MattJColes/lgtmaybe`. Clone it and read, at minimum:
   - `AGENTS.md`: non-negotiables, settled decisions, security rules, conventions, living specs. Mirror its structure for feature-complete's own `AGENTS.md`.
   - `ARCHITECTURE.md` and `docs/explanation/architecture.md`: ports and adapters, the composition root.
   - `src/lgtmaybe/core/ports.py`: `ReviewGateway` and the `Supports*` capability protocols.
   - `src/lgtmaybe/core/forge.py`: `Forge`, `PRLocator`, `parse_pr_url`, token env vars.
   - `src/lgtmaybe/core/comment.py`: fence defanging, hidden marker families, watermarks.
   - `src/lgtmaybe/core/models.py`: `ReviewFinding`, `Severity`, `ReviewConfig`.
   - `src/lgtmaybe/github/rest_gateway.py`, `src/lgtmaybe/gitlab/gateway.py`, plus the Gitea and Azure DevOps adapters.
   - `src/lgtmaybe/cli/commands.py` and `cli/__init__.py`: the `action`, `gitlab-ci`, `azure-pipelines` and `comment` entrypoints, and `execute_comment`'s permission gate.
   - `src/lgtmaybe/cli/slash.py`, `cli/render.py` (human, json, agent, sarif) and `cli/mcp_server.py`.
   - `src/lgtmaybe/config/` and `src/lgtmaybe/providers/credentials.py`, `providers/federation.py`.
   - `src/lgtmaybe/engine/injection.py` and `engine/redact.py`.
   - `services/github_app_identity/` and `scripts/github-app-identity.py`.
   - `action.yml`, `Dockerfile`, `.github/workflows/release-please.yml`, `release.yml`, `homebrew.yml`.
   - `openspec/config.yaml`, two or three specs under `openspec/specs/` with their `anchors.yml`, and `tests/specs/`.
3. **Pi Durable**: `https://github.com/earendil-works/pi/tree/main/packages/durable` (README and design documents). Confirm the current API for `Harness.open`, `openNodeSqliteStorage`, `defineTask`, `defineTool` (including `replay: "safe"`), `ExecutionEnv`, `harness.resume()`, `requestId` idempotency, `harness.usage()`, `settings.restartLimit` and `maxTurns`. It is marked experimental and its API changes between releases, so record the exact version you read.
4. **pstack** (Lauren Tan's skills): `https://github.com/cursor/plugins/tree/main/pstack`. Read the verification skill playbooks (`create-verification-skill`, `maintain-verification-skill`) and the Feature Map format.
5. Current docs for anything in Section 6 marked **verify**.

## 3. Architecture Decisions Already Made

Treat these as settled. Write each up as an ADR in `docs/decisions/` with context, decision and consequences. Do not relitigate them.

1. **Split along the trust boundary, two languages.**
   - `fc`, a **Python 3.11+** host shell, depends on lgtmaybe as a library. It owns the CLI, config, PR context, posting, check runs, slash commands, OIDC and WIF federation, bot identity and evidence upload. It holds code host tokens. It never runs PR code.
   - `fc-runner`, a **TypeScript (Node 22+)** runner on Pi Durable, owns the agent loop, sandbox driver, tools and evidence capture. It holds no code host tokens. It gets model credentials as ambient env minted by the shell.
   - They talk through a **versioned JSON contract**: `run-request.json` in, NDJSON progress events on stdout, `run-result.json` plus an evidence folder out.
2. **Reuse lgtmaybe, don't rebuild.** Import its forge, gateways, comment rendering, renderers, config and federation where they fit. Copy a pattern only where lgtmaybe's assumptions differ. If the imported surface grows, plan the extraction of a shared package (`forgekit` or similar) instead of pinning to lgtmaybe internals. The ADR must list each reused module, and whether it is imported, extended, ported or copied.
3. **Fork safety inverts lgtmaybe's.** lgtmaybe triggers on `pull_request_target` because it never runs PR code. feature-complete runs PR code, so the verify job uses `pull_request` with a read-only token and no secrets. Posting happens in a separate `workflow_run` job that never checks out PR code and only reads the uploaded `run-result.json` and evidence artifact. Treat that artifact as untrusted input too: validate it against the schema, defang it and cap its sizes.
4. **The manifest and Feature Map come from the base branch**, never the PR head. A PR that changes them gets a warning and runs with the base versions.
5. **The sandbox has no secrets and closed egress** once the app is up. The browser and HTTP tools refuse any host except the sandbox's.
6. **The verdict comes from rules over recorded evidence.** The model proposes per-criterion results. A rule layer downgrades any `verified` with no attached evidence to `unverified`, and the model can never upgrade a result the rules have failed. Specify these rules precisely.
7. **Durability.** One Pi Durable conversation per run, keyed `repo + PR number + head SHA` as the submission `requestId`. One task per pipeline stage, checkpointed. Read-only tools are `replay: "safe"`. Side-effecting tools are not. The SQLite store is cached between CI attempts. Pi Durable sits behind an internal `Runtime` interface so it can be swapped.

## 4. Evidence: Photos, Videos and Data

This is a first-class requirement. Every criterion result links to proof a reviewer can watch, look at or query. Specify the following:

| Kind | Captured | Format |
| --- | --- | --- |
| Video | One recording per criterion of the agent driving the UI, plus a short preview | MP4 (H.264) transcoded from Playwright's recording; GIF or animated WebP preview under 5 MB |
| Photos | Before and after screenshots of each touched page at desktop and mobile widths; element close-ups for failures; base vs head pairs with a visual diff overlay | PNG |
| Traces | Playwright trace per criterion | `trace.zip` |
| Network | Every request and response per criterion and per test user; request/response transcripts for API and security findings | HAR, JSON |
| Logs | App, service, browser console and boot logs, trimmed to the run window | Text |
| Tests | Suite results, revert-check results, changed-line coverage | JUnit XML, JSON |
| Metrics | Boot time, load and response times, status code counts, axe violations | CSV, JSON |
| Index | Every evidence file with criterion id, kind, SHA-256, size, capture time, redaction status | `evidence.json` |

Outputs per run:

- `report.html`: a self-contained offline evidence viewer (criteria table, embedded photos, video players, data tables, links to traces). Specify its sections and produce a static mock in `examples/report/report.html` built from fake evidence.
- `report.md` for comments, `report.json` for machines, `results.sarif` for code scanning, and the `evidence/` folder.

Delivery, via a new `SupportsEvidenceUpload` port on the host side:

- **CLI:** `fc verify --open` opens `report.html`.
- **GitLab:** upload media through the project uploads API so it renders inline in the MR note. Expose `report.html` from job artifacts. **Verify** both mechanisms against current GitLab docs.
- **GitHub:** **verify** whether any supported API exists for comment attachments. If not, specify pluggable evidence stores: an orphan `fc-evidence` branch (public repos only), and S3, R2, GCS and Azure Blob (private repos) with keyless OIDC auth reused from lgtmaybe's federation. The full bundle always ships as a workflow artifact. Specify URL lifetime, access control for private repos, and what renders when a viewer cannot reach the store.
- **Gitea, Azure DevOps:** summary comment with links to the bundle.

Hygiene: HAR, logs, transcripts and response bodies pass through lgtmaybe's redaction patterns (ported to TypeScript, with a shared fixture test both languages run) before anything leaves the sandbox. Only seeded test data appears on screen. Specify size caps per file and per run, and a retention TTL for object stores.

## 5. Deliverables

Create these in the new `feature-complete` repo. Keep the prose plain and direct, in Australian spelling, with no em dashes, matching lgtmaybe's docs style guide (`docs/how-to/write-docs.md`).

```
feature-complete/
├── README.md                     # one-screen pitch, how it relates to lgtmaybe, status: spec
├── AGENTS.md                     # mirrors lgtmaybe's sections: What This Is, Non-Negotiables,
│                                 #   Key Decisions, Architecture, Security Rules, Conventions, Living Specs
├── ARCHITECTURE.md               # two-package layout, ports, data flow diagram (ASCII or Mermaid)
├── docs/decisions/               # ADRs 0001-0007 from Section 3, plus evidence-store and
│                                 #   verdict-rules ADRs; open-questions.md
├── openspec/
│   ├── config.yaml
│   ├── specs/<capability>/spec.md
│   └── changes/0001-mvp/{proposal.md,tasks.md}
├── schemas/                      # JSON Schema (draft 2020-12)
│   ├── manifest.schema.json      # .feature-complete.yml
│   ├── run-request.schema.json
│   ├── run-event.schema.json     # NDJSON progress events
│   ├── run-result.schema.json
│   ├── criterion.schema.json
│   ├── finding.schema.json       # compatible with lgtmaybe's ReviewFinding; runtime findings
│   │                             #   may anchor to a route or criterion instead of file+line
│   └── evidence.schema.json
├── mkdocs.yml                    # docs site, see Section 5a
├── overrides/                    # Material theme overrides, copied from lgtmaybe's shape
├── includes/abbreviations.md     # acronym tooltips
├── docs/                         # Diátaxis docs site, see Section 5a
├── scripts/doc_readability.py    # readability gate, ported from lgtmaybe
├── .github/workflows/docs.yml    # strict build on PRs, GitHub Pages deploy on main
├── examples/
│   ├── manifests/                # Next.js + Postgres; FastAPI + Postgres + Redis; Rails
│   ├── feature-map.md            # sample Feature Map
│   ├── github/verify.yml         # pull_request job: runs fc-runner, uploads artifact
│   ├── github/post.yml           # workflow_run job: fc posts results, never checks out PR code
│   ├── gitlab/.gitlab-ci.yml
│   └── report/                   # report.md, report.json, static report.html mock, fake evidence
└── spikes/pi-durable-evidence/   # throwaway spike, see Section 7
```

### 5a. Documentation Site

The docs must be as detailed as lgtmaybe's and built and hosted the same way. Clone lgtmaybe's setup, don't approximate it. Read these first: `mkdocs.yml`, `.github/workflows/docs.yml`, `docs/CNAME`, `docs/how-to/write-docs.md`, `docs/generate_reference.py`, `docs/generate_llms_txt.py`, `docs/whats_new.py`, `docs/redirects.py`, `docs/javascripts/goatcounter.js`, `includes/abbreviations.md`, `overrides/`, `scripts/doc_readability.py`, and the tests in `tests/docs/`.

**Build and hosting (copy exactly, swapping names):**

- MkDocs with Material (`mkdocs-material>=9.5` in a `docs` dependency group), `custom_dir: overrides`, light and dark palettes, the same `features`, `markdown_extensions` (including Mermaid fences, admonitions, tabbed blocks, abbreviations via `pymdownx.snippets` auto-append) and `validation: anchors: warn`.
- `site_url: https://feature-complete.coles.codes/`, `repo_url`, `edit_uri: edit/main/docs/`.
- `docs/CNAME` containing `feature-complete.coles.codes`.
- `.github/workflows/docs.yml` identical in shape to lgtmaybe's: `mkdocs build --strict` on PRs touching docs (never deploy), build and deploy to GitHub Pages on `main` with `actions/upload-pages-artifact` and `actions/deploy-pages`, actions pinned by SHA, `pages` concurrency group, rebuild when `CHANGELOG.md` changes.
- Hooks: `whats_new.py` (homepage What's New and Changelog page from `CHANGELOG.md`) and `redirects.py` (old URLs keep working after renames).
- Cookieless GoatCounter analytics using lgtmaybe's `goatcounter.js` pattern. Flag in `open-questions.md` whether to reuse the `colescodes` GoatCounter site or create a separate one, since sharing it mixes both sites' page paths.
- Logo, favicon, Apple touch icon and an Open Graph card in `docs/assets/`, using placeholders until the user supplies artwork.
- Write `docs/how-to/set-up-the-docs-domain.md` (maintainer page) covering the manual steps you cannot do: a DNS `CNAME` record for `feature-complete` on `coles.codes` pointing at the GitHub Pages host, setting the custom domain and Enforce HTTPS in the repo's Pages settings, and verifying the domain on the GitHub account to prevent takeover. **Verify** each step against GitHub's current Pages docs and mirror however lgtmaybe's domain is set up.

**Generated pages and gates (port each, with its freshness test):**

- `docs/reference/manifest.md` generated from `schemas/manifest.schema.json` (lgtmaybe generates its config reference from `ReviewConfig`; here the schema is the source).
- `docs/reference/cli.md` generated from the Click command tree.
- `docs/llms.txt` and `docs/llms-full.txt` generated for LLM agents.
- `scripts/doc_readability.py` and `tests/docs/test_readability.py` with lgtmaybe's limits, and an empty `NOT_YET_PASSING` list that may only shrink.
- `docs/how-to/write-docs.md` adapted from lgtmaybe's: written for an engineer new to the project, short sentences, glossary links for project terms, show before you explain, Australian spelling, no em dashes.

**Information architecture (Diátaxis):**

| Section | Pages |
| --- | --- |
| Home | What it does in one screen, a sample report screenshot and video preview, how it pairs with lgtmaybe, What's New |
| Tutorial | Getting started: verify your first change locally, from install to opening `report.html` |
| How-to: install and run | Install the CLI; Write a `.feature-complete.yml`; Generate a Feature Map; Check your setup with `fc doctor`; Verify before you push; Use as a GitHub Action; Post as `feature-complete[bot]`; Verify on GitLab; Verify on Gitea; Verify on Azure DevOps |
| How-to: models | Choose a verify model; one page per provider and auth route, mirroring lgtmaybe's (API key, keyless Bedrock OIDC, Vertex WIF, Azure, local and OpenAI-compatible) |
| How-to: evidence | Store evidence in S3, R2, GCS or Azure Blob; Use the `fc-evidence` branch for public repos; Read a report; Open a Playwright trace |
| How-to: configure and extend | Tune the security probe; Set budgets and triggers; Run alongside lgtmaybe; Harden runners for public repos; Use from a coding agent (MCP); Upload findings as SARIF |
| How-to: maintainers | Releasing; Write the docs; Set up the docs domain |
| Reference | Manifest (generated); CLI (generated); Run contract; Evidence index format; Report format; Verdict rules; Exit codes; Glossary (criterion, assumed criterion, evidence, verdict, revert check, baseline sweep, Feature Map, sandbox, run key, evidence store); Changelog |
| Explanation | Why run the code (the trust pyramid and Lauren Tan's principles); How a run works; Evidence and the verdict rules; Security model; Data and privacy; Trust and cost; How it relates to lgtmaybe |

In this session, write the Explanation pages and the Reference pages for contracts and formats in full, because the specs give you everything they need. Write the Tutorial and every How-to page as a real outline: title, `description` front matter, the reader's goal, numbered steps with placeholder commands marked `TODO(task-N)` pointing at the `tasks.md` task that will make them true. Every MVP task in `tasks.md` must name the docs pages it completes, and a task is not done until they are.

### OpenSpec Capabilities

Follow lgtmaybe's OpenSpec conventions exactly. Each requirement leads with a SHALL or MUST line, has at least one `#### Scenario:` in WHEN/THEN form, and sections stay under 40 lines. Leave ast-grep anchors out until code exists, but write each requirement so one could be anchored later, and note that in `AGENTS.md`. `npx -y @fission-ai/openspec@latest validate --specs` must pass.

Write at least these capabilities:

| Capability | Covers |
| --- | --- |
| `cli-and-local` | `fc verify`, `criteria`, `drive`, `map init/refresh`, `init`, `doctor`, `report`, `mcp`; flags; exit codes 0/1/2; output formats |
| `run-contract` | Request, events, result, versioning and compatibility rules between `fc` and `fc-runner` |
| `manifest-and-boot` | Manifest fields, base-branch sourcing, build, services, setup, health check, test users, boot failure handling, `fc init` detection, `fc doctor` |
| `feature-map` | Format, generation by crawling, refresh on main, how stages consume it |
| `intent-and-criteria` | Intake, change classification and skip rules, criteria generation, `assumed` marking, sticky comment, author edits |
| `exercise-and-evidence` | Tool set, per-criterion loop, baseline sweep, UX comparison, every evidence kind in Section 4 |
| `evidence-delivery` | `report.html`, store adapters, upload port, size caps, redaction, retention |
| `test-audit` | Mapping tests to criteria, revert check, flags for snapshot-only or mock-everything tests |
| `security-probe` | `baseline` and `standard` levels, target lock to the sandbox host, proof requirements, `unconfirmed` handling |
| `verdict-and-gating` | Rule layer, statuses, check run and commit status, branch protection usage |
| `forge-posting` | GitHub, GitLab, Gitea, Azure DevOps via lgtmaybe gateways; `fc-` marker family; idempotent re-runs per head SHA |
| `slash-commands` | `/fc verify`, `/fc criteria`, `/fc rerun <n>`; `created`-only; push-permission gate ported from `execute_comment` |
| `durability` | Run key, task-per-stage, replay safety per tool, resume on CI retry, restart limit |
| `sandbox-hardening` | Network, egress, capabilities, non-root, resource limits, gVisor/Firecracker option, untrusted artifact handling in the post job |
| `cost-and-budget` | Triggers (label, slash, paths), triage, `max_minutes`, `max_usd`, model tiers, image and screenshot caching |
| `distribution` | PyPI for `fc`, npm or a bundled binary for `fc-runner`, GHCR image with both, composite Action, GitLab template, Homebrew tap, release-please; modelled on lgtmaybe's pipeline |

### `tasks.md` for the MVP

The MVP is a CLI that verifies a local diff of a web app with an HTTP API, end to end, on the author's own repos, with `report.html` and full media evidence. GitHub posting is Phase 2, the security probe and GitLab are Phase 3, parallel workers are Phase 4.

Write tasks in lgtmaybe's TDD style. Every task states its **inputs**, **outputs** and **acceptance test** (the red step), the capability spec sections it implements, and which side it lives on (`fc` or `fc-runner`). Order them so the boot and exercise loop with evidence capture works before anything is posted anywhere. Size each task for one PR.

## 6. Things You Must Verify, Not Assume

For each item, record what you found and the source URL in the relevant ADR. If you cannot confirm it, say so and list it in `open-questions.md`.

1. Current Pi Durable API names and signatures listed in Section 2, and whether a custom `ExecutionEnv` can route `bash`, `read` and `write` into a Docker container.
2. Whether pi-ai supports keyless Bedrock, Vertex and Azure from ambient credentials, matching lgtmaybe's nine providers. List the gaps.
3. Playwright video recording options (`recordVideo` size, codec, per-context lifecycle) and trace capture, in the current version.
4. GitHub: whether any supported API exists for uploading comment attachments.
5. GitLab: the project uploads API and how uploaded video renders in MR notes; `artifacts:expose_as` for HTML reports.
6. Which lgtmaybe modules are importable as a stable public surface versus internal, and what pinning strategy that implies.
7. ZAP and nuclei: which scans can be scoped to a list of routes or an OpenAPI subset.

## 7. Verification Spike

Prove the riskiest assumption by touching reality, as Lauren Tan's principles ask. In `spikes/pi-durable-evidence/`, build the smallest throwaway TypeScript program that:

1. Opens a Pi Durable harness on SQLite storage.
2. Starts a tiny sample web app (a single-page form and one JSON endpoint) in a Docker container on an internal network.
3. Runs one task with two tools: a replay-safe `screenshot` tool and a non-replay-safe `submit_form` tool, both driving Playwright against the container, with video recording on.
4. Kills the process mid-run, reopens the storage, calls `resume()`, and shows the run completing with the same `requestId`.
5. Writes `evidence.json`, an MP4, a GIF preview, PNGs, a HAR and a trace.

Write `spikes/pi-durable-evidence/FINDINGS.md`: what worked, what broke, exact package versions, and any change it forces on the specs. Update the affected specs. A model call is optional; a scripted fake model is fine if the API allows it.

## 8. How to Work

- Read first (Section 2), then draft `AGENTS.md`, `ARCHITECTURE.md` and the ADRs, then the schemas, then the capability specs, then examples, then `tasks.md`, then the docs site (Section 5a), then the spike, then revise specs and docs from the spike findings.
- Keep a running `docs/decisions/open-questions.md`. Pick a sensible default for each question, state it, and move on rather than stopping.
- Schemas and specs must agree. Validate every example file against its schema with a small script, and commit that script.
- Do not invent numbers (timings, costs, limits) and present them as measured. Proposed limits are marked as defaults to tune.
- Commit in small conventional commits (`docs:`, `spec:`, `chore:`), as lgtmaybe's release-please and commitlint expect.

## 9. Done When

- [ ] Every file in Section 5 exists and `openspec validate --specs` passes.
- [ ] `uv run --group docs mkdocs build --strict` passes, the readability, generated-reference and llms.txt freshness tests pass, and every page in the Section 5a table exists (full or outlined as specified).
- [ ] `docs/CNAME`, `site_url` and the domain setup how-to all name the same subdomain.
- [ ] Every example validates against its schema via the committed script.
- [ ] Every ADR names its sources; every Section 6 item is resolved or listed as open.
- [ ] The lgtmaybe reuse table names real module paths you opened, each marked import, extend, port or copy.
- [ ] The spike ran, `FINDINGS.md` records the result, and the specs reflect it.
- [ ] `tasks.md` gives an ordered MVP plan where each task has inputs, outputs, an acceptance test and a spec reference.
- [ ] A final summary lists what was decided, what changed from the product spec and the top five open questions.
