# Phase 2 Tasks: CI and GitHub

One task per pull request, in order. Each builds on the one before. Each
task names its side (`fcx`, `fc-runner` or `shared`), the spec requirements
it implements, its inputs, its outputs, its acceptance test and the docs
pages it completes. The acceptance test is the red step: write it first and
watch it fail. A task is done when its test passes, its docs pages are
written, and `openspec validate --specs` still passes.

Numbering carries on from the MVP's tasks 1 to 24, so "task N" names one
task across the project. Requirements marked "(delta)" are in this change's
`specs/` folder until it is archived. Fold each into its living spec in the
task that builds it, and add the requirement's anchor there.

The post job comes first because it holds the write token and parses
hostile data (ADR 0003). Nothing posts until tasks 25 to 27 let it trust
nothing.

## 25. Artifact Validator

- **Side:** fcx (`internal/host/artifact`)
- **Spec:** sandbox-hardening, "The post job treats the artifact as hostile"; run-contract, "Paths in the contract stay inside the run directory", "Contract versions are checked on both sides"; evidence-delivery, "Size caps drop media, never fail the run"; ADR 0003 steps 1 to 3
- **Inputs:** `examples/report/` as a bundle; hostile variants built in the test (a PNG that is HTML, a `..` path, a symlink out of `evidence/`, a file whose sum differs from the index, an index item with no file, and a bundle over a cap the test lowers).
- **Outputs:** `Open(dir) (*Bundle, error)`: checks the bundle cap before reading, validates `run-result.json` and `evidence/evidence.json` against their schemas and the contract major, opens files only through an `os.Root`, refuses links, checks every file's SHA-256 and size against the index, sniffs each file's type from its bytes and compares it with `media_type`, and refuses files the index does not list. Every refusal names the item and the check. Go fuzz targets for the result, the index and the sniffer.
- **Acceptance test:** `artifact_test.go` is a table with one row per hostile variant, each refused with its reason; the sample report opens with no error; `go test -fuzz` runs each target for a short time in CI with its corpus checked in.
- **Docs:** `docs/explanation/security-model.md` (the post job section).

- [x] 25.1 Red: hostile bundle table and fuzz targets
- [x] 25.2 Green
- [x] 25.3 Docs

## 26. Attempt Windows and Shared Runtime Facts

- **Side:** shared (`internal/contract`, `internal/core/evidencefacts`, `internal/runner/stages/verdict`)
- **Spec:** verdict-and-gating, "The post job re-derives the facts the rules read" (delta), "The verdict stage gathers the facts the rules read"; run-contract, "Contract versions are checked on both sides"
- **Inputs:** `internal/runner/stages/verdict/runtimeerrors.go` and the trace and HAR readers in `internal/runner/browser`; `examples/report/report.json`.
- **Outputs:** an optional `attempt_windows` array (`number`, `started_at`, `finished_at`) on each criterion result in `schemas/run-result.schema.json`; `contract.Version` becomes `4.1`; the runner writes the windows. The pure readers for trace page errors, HAR 5xx responses and http exchange statuses move to `internal/core/evidencefacts`, taking a reader, a size limit and the sandbox origin. The runner's verdict stage calls them from there, so the rules see the same facts on both sides.
- **Acceptance test:** the runner's verdict stage tests pass unchanged against the moved readers; a 4.1 result with windows round-trips through the validator; `fcx` 4.0 test fixtures still load (minor bump); a trace with a `pageError` read through `evidencefacts` gives the same answer the runner gave; a zip over its limit is refused, not read.
- **Docs:** `docs/reference/run-contract.md` (versioning: 4.1), `docs/reference/verdict-rules.md` (where the facts come from).

- [x] 26.1 Red: window round-trip and moved-reader tests
- [x] 26.2 Green: schema, runner, `evidencefacts`
- [x] 26.3 Docs; regenerate the examples and check `scripts/validate_examples.py`

## 27. Re-check, Re-render and Defang

- **Side:** fcx (`internal/host/artifact`, `internal/core/render`)
- **Spec:** verdict-and-gating, "The post job re-runs the rules", "The post job re-derives the facts the rules read" (delta), "The gate maps the verdict to exit codes and statuses"; forge-posting, "Every posted string is defanged"; evidence-delivery, "Text evidence is redacted twice", "report.html is one offline file rendered by fcx"
- **Inputs:** an opened `Bundle` from task 25; gate settings passed in by the caller (task 31 reads them from the base branch).
- **Outputs:** `Recheck(bundle, gate) (*Trusted, error)`: measures files, builds attempts from `attempt_windows`, decides runtime errors with `evidencefacts`, re-runs C1 to C8, V1 to V6 and the gate, and refuses any status, rule, verdict or gate field that differs, and any unknown `rules_version`. Redaction runs again over every text item; an item it changes is refused. `Trusted` renders `report.md` and `report.html` and a short validation notice for a refusal, with every string passed through `DefangFences`, `StripMarkers` and `Prose`.
- **Acceptance test:** the sample report re-checks with no change; table rows for a tampered verdict, a tampered `check_conclusion`, a hidden page error under a C7 claim, a result with no `attempt_windows`, and `rules_version` 9 are each refused with a notice; a `<!-- fc-run:... -->` marker and a fenced block in `reasoning` come out inert; the rendered `report.html` matches the golden file.
- **Docs:** `docs/explanation/security-model.md` (re-checking), `docs/explanation/evidence-and-verdicts.md` (the post job's re-check).

- [x] 27.1 Red
- [x] 27.2 Green
- [x] 27.3 Docs

## 28. GitHub Forge Adapter

- **Side:** fcx (`internal/host/github`, `internal/host/forge/locator.go`)
- **Spec:** forge-posting, "Forges are adapters behind lgtmaybe's port", "Markers use the fc- family", "Re-runs are idempotent per head SHA"; slash-commands, "Only new comments from writers are obeyed" (the write check only)
- **Inputs:** lgtmaybe `src/lgtmaybe/github/rest_gateway.py` and `core/forge.py` at commit `700e63c`, and their tests; recorded GitHub REST responses served by `httptest`.
- **Outputs:** `PRLocator` and `ParsePRURL`; a GitHub `Gateway` with `PRContext` (title, body, commits, files and the diff through the API), `UpsertStickyComment` keyed by marker and authored-by check, `SetCheckRun` (create or update by name `feature-complete` and head SHA, with `details_url`), `PostInlineFindings` de-duplicated by the two hidden IDs, and `HasRepoWrite`. Retries on secondary rate limits and pagination, as lgtmaybe's. The marker family and check name are parameters (ADR 0002). A scheduled `lgtmaybe-drift.yml` that diffs `testdata/lgtmaybe/` against lgtmaybe's `main` and opens an issue when they move.
- **Acceptance test:** recorded fixtures cover each method; a second `UpsertStickyComment` edits, never adds; a comment with an lgtmaybe marker is never touched; a second `SetCheckRun` at one head updates one check run; inline findings posted twice give one comment each; `HasRepoWrite` returns false on an API error (fail closed); parity rows from lgtmaybe's gateway tests where behaviour is shared.
- **Docs:** `docs/explanation/relation-to-lgtmaybe.md` (what is ported for GitHub).

- [x] 28.1 Red: fixture tests, parity rows
- [x] 28.2 Green
- [x] 28.3 Drift workflow and docs

## 29. fcx verify --pr, --post and --leads

- **Side:** fcx (`internal/host/cli`)
- **Spec:** cli-and-local, "fcx verify --pr verifies a remote pull request locally"; intent-and-criteria, "Criteria post early and the author can correct them" (delta), "lgtmaybe findings can be leads" (the `fcx` side)
- **Inputs:** tasks 27 and 28; the invoices app pushed to a fixture forge served by `httptest`; an lgtmaybe `--format agent` output file.
- **Outputs:** `--pr <url or number>` builds the `PRContext` through the adapter with the developer's token, clones base and head into the run folder, and runs the same pipeline. The run key is the pull request's. `--post` posts the criteria on `criteria_proposed`, then the re-checked summary and check run, through the same path the post job uses. `--leads <file>` fills the request's `leads`. The hidden flags become visible.
- **Acceptance test:** `fcx verify --pr 1` against the fake forge writes a report and posts nothing; with `--post` the fake records one criteria comment before the result and one summary and check run after; a second run at the same head edits both; `--leads` with one runtime lead adds one `assumed` criterion (scripted model).
- **Docs:** `docs/how-to/verify-before-you-push.md` (a teammate's pull request), `docs/reference/cli.md` (regenerated).

- [x] 29.1 Red
- [x] 29.2 Green
- [x] 29.3 Docs

## 30. fcx github verify

- **Side:** fcx (`internal/host/cli`, `internal/host/github`)
- **Spec:** ADR 0003 (the verify job); manifest-and-boot, "The manifest is read from the base branch in CI"; cost-and-budget, "CI runs only on a trigger"; sandbox-hardening, "The runner and sandbox hold no forge secrets"
- **Inputs:** recorded `pull_request` event payloads (labelled, unlabelled with a matching path, a fork with no model key, a head that edits the manifest); the base and head checkouts in the run folder.
- **Outputs:** `fcx github verify --base-path --head-path --output`. It reads the event from `GITHUB_EVENT_PATH`, the change through the API with the job's read-only token, and the merge base from the compare API, and refuses a base checkout at any other commit. Triggers come from the base manifest; with none matching it exits 0 and writes nothing. A fork run with no model credential writes a `not_runnable` result with `no_model_credentials`. `--use-head-manifest` exits 3. The output folder holds `run-result.json`, `report.*` and `evidence/`, not the durable state. The token never reaches `fc-runner`. Removes the command's entry from `docs/cli-planned.yml`.
- **Acceptance test:** each payload gives the expected outcome with a fake runner; the runner's environment never holds `GITHUB_TOKEN`; a base checkout at the base tip, not the merge base, exits 3 naming both SHAs; the edited-manifest payload runs with the base manifest and warns `config_changed`.
- **Docs:** `docs/how-to/verify-pull-requests-in-github-actions.md` (new; the verify half), `docs/reference/cli.md` (regenerated).

- [x] 30.1 Red
- [x] 30.2 Green
- [x] 30.3 Docs

## 31. fcx github post: Check Run and Sticky Summary

- **Side:** fcx (`internal/host/cli`, `internal/host/github`)
- **Spec:** forge-posting, "The post job takes its target and gate from trusted sources" (delta), "A pull request that edits the verify workflow gets no verdict" (delta), "Each host gets the richest delivery it supports", "Re-runs are idempotent per head SHA"; verdict-and-gating, "The gate maps the verdict to exit codes and statuses"; evidence-delivery, "The Markdown summary follows a fixed shape"; intent-and-criteria, "Criteria post early and the author can correct them" (delta, the CI case)
- **Inputs:** tasks 25 to 30; recorded `workflow_run` payloads for a same-repo run, a fork run, a run whose pull request edits `fc-verify.yml`, a skipped run and a failed run with no artifact.
- **Outputs:** `fcx github post --input --run-id --head-sha`. It finds the pull request from the event and the API (never the artifact), reads `gate` from the base branch's manifest through the API, opens and re-checks the bundle, then sets the `feature-complete` check run and upserts the `fc-summary` comment with the criteria table, the findings and a link to the post run's `fc-report` artifact (no inline media yet). Inline findings go on their lines. A refusal posts the validation notice and sets the check run to `action_required`. A pull request that edits the run's workflow file or `.github/actions/` gets the untrusted notice instead of a verdict. Removes the entry from `docs/cli-planned.yml`; `examples/github/post.yml` gains a `concurrency` group per pull request and the `fc-report` upload.
- **Acceptance test:** against the fake GitHub API: the same-repo payload gives one check run with the gate's conclusion and one summary; running it twice changes nothing; the workflow-edit payload posts no verdict; a run key for another pull request is refused; a skipped run posts nothing and exits 0; a failed run with no artifact sets `action_required`; no posted string shows a cost.
- **Docs:** `docs/how-to/verify-pull-requests-in-github-actions.md` (the post half), `docs/how-to/read-a-report.md` (on a pull request), `docs/reference/exit-codes.md` (check conclusions).

- [x] 31.1 Red
- [x] 31.2 Green
- [x] 31.3 Docs

## 32. Evidence Stores: Port, Artifact and Branch, with Inline Media

- **Side:** fcx (`internal/host/evidencestore`, `internal/core/render`)
- **Spec:** evidence-delivery, "Evidence stores are adapters behind one port", "The Markdown summary follows a fixed shape" (delta), "Evidence expires" (the branch prune), "Text evidence is redacted twice"; ADR 0008
- **Inputs:** a trusted bundle from task 27; a bare git remote standing in for the repo.
- **Outputs:** the `EvidenceStore` port returning `MediaURL` (`url`, `expires_at`, `access`) and a `memstore` fake; the `artifact` store (no URLs); the `branch` store, which pushes one folder per run to the orphan `fc-evidence` branch, prunes folders past `ttl_days` in the same push and is refused on private repos. The summary gains the inline evidence block: previews and photos per criterion with alt text, within 10 MB a file, and a text link to the bundle. A bucket store on a private repo with no `private_repo_ack` falls back to `artifact` and warns.
- **Acceptance test:** the branch store against the bare remote gives one folder per run and drops an expired one in the same commit; it is refused when the repo is private; the summary with `memstore` URLs matches its golden file and every image has alt text; with `artifact` the summary has no images and still reads correctly; an 11 MB GIF is left out of the comment with a note.
- **Docs:** `docs/how-to/choose-an-evidence-store.md` (new; artifact and branch), `docs/explanation/data-and-privacy.md` (who can open a link).

- [x] 32.1 Red
- [x] 32.2 Green
- [x] 32.3 Docs

## 33. S3 and R2 Stores with AWS Federation

- **Side:** fcx (`internal/host/evidencestore/s3`, `internal/host/federation`, `internal/host/doctor`)
- **Spec:** evidence-delivery, "Evidence stores are adapters behind one port", "Evidence expires"; ADR 0008; open question 12
- **Inputs:** lgtmaybe `src/lgtmaybe/providers/federation.py`; a local S3-compatible server in a test container.
- **Outputs:** the S3 adapter (R2 through `endpoint` with an API token held by the post job only), writing to `<prefix>/<256-bit token>/<sha256>.<ext>` with no listing; keyless AWS web identity from the CI OIDC token; an `fcx doctor` check that the bucket has a lifecycle rule of `ttl_days` for the prefix.
- **Acceptance test:** an upload lands at a capability path and its URL serves the file; listing the prefix is refused; doctor fails on a bucket with no expiry rule and prints the command to add one; no signed URL is ever produced.
- **Docs:** `docs/how-to/choose-an-evidence-store.md` (S3 and R2), `docs/how-to/check-your-setup-with-fcx-doctor.md` (the lifecycle check).

- [x] 33.1 Red
- [x] 33.2 Green
- [x] 33.3 Docs

## 34. GCS and Azure Blob Stores with Keyless Federation

- **Side:** fcx (`internal/host/evidencestore/gcs`, `internal/host/evidencestore/azblob`, `internal/host/federation`)
- **Spec:** evidence-delivery, "Evidence stores are adapters behind one port", "Evidence expires"; ADR 0008; open question 13
- **Inputs:** task 33; the GCS and Azure Blob emulators in test containers.
- **Outputs:** both adapters with the same capability paths and doctor's lifecycle check; GCP workload identity federation and Azure Entra workload identity from the CI OIDC token. For Azure, the federated token file and `AZURE_FEDERATED_TOKEN_FILE`, as open question 13's default says.
- **Acceptance test:** the same table as task 33 against each emulator; the Azure credential chain picks up the token file.
- **Docs:** `docs/how-to/choose-an-evidence-store.md` (GCS and Azure Blob).

- [x] 34.1 Red
- [x] 34.2 Green
- [x] 34.3 Docs

## 35. fc-runner in the Release Image on the Run Network

- **Side:** fc-runner (`internal/runner/sandbox`), shared (`Dockerfile`)
- **Spec:** distribution, "The image carries everything a run needs"; sandbox-hardening, "Egress is limited to the build allowlist, then closed"; open question 10 (Linux side)
- **Inputs:** the release image from MVP task 24; the invoices app.
- **Outputs:** when `fc-runner` runs in a container, it connects that container to each run network and disconnects it on cleanup. The container opens no port. Paths it hands Docker resolve on the host, because the workspace is mounted at its host path. `fcx doctor` in the image boots again; the `--no-boot` note in `releasing.md` goes.
- **Acceptance test:** `tests/image_docker_test.go` runs `fcx doctor` in the image against the invoices app with the Docker socket and the workspace mounted at its host path, and it passes; a probe from the app container finds no open port on the runner container; after the run no network or container labelled with the run is left.
- **Docs:** `docs/how-to/releasing.md` (step 6), `docs/explanation/how-a-run-works.md` (where the runner runs).

- [x] 35.1 Red
- [x] 35.2 Green
- [x] 35.3 Docs

## 36. The Composite Action and Its Release Tag

- **Side:** shared (`action.yml`, `.github/workflows/release.yml`, `.github/workflows/action-e2e.yml`)
- **Spec:** distribution, "CI integrations wrap the same CLI" (delta), "Releases come from conventional commits"
- **Inputs:** lgtmaybe `action.yml` and its release tag step; tasks 30, 31 and 35.
- **Outputs:** `action.yml` with `command` (`verify`, `post`, `comment`) and the inputs the commands take, the OIDC exchange for keyless Bedrock, Vertex and Azure models, and one `docker run` of the image at the Action's own version with an allowlisted environment and the workspace at its runner path. `release.yml` moves `vX` and adds `vX.Y.Z` after the image is pushed. `examples/github/verify.yml` and `post.yml` lose "Planned: not usable yet". `action-e2e.yml` runs both jobs on a labelled pull request in this repo against `testdata/apps/invoices`.
- **Acceptance test:** `tests/test_action.py` checks `action.yml` passes only allowlisted variables to the container, runs nothing but the image, and pins every action by full SHA; `tests/test_release_workflows.py` checks the major tag moves after the image is pushed; the labelled end-to-end run gives a `feature-complete` check run on its pull request (closes open question 14).
- **Docs:** `docs/how-to/verify-pull-requests-in-github-actions.md` (the Action's inputs), `docs/how-to/releasing.md` (step 7, the Action tag).

- [x] 36.1 Red
- [x] 36.2 Green
- [x] 36.3 Docs

## 37. Durable Resume Across CI Re-runs

- **Side:** shared (`examples/github/verify.yml`, `internal/host/cli`)
- **Spec:** durability, "CI retries resume through cached state" (delta), "A resumed run says so", "A stale sandbox restarts the attempt"
- **Inputs:** task 36; the spike's kill-and-resume findings.
- **Outputs:** the verify example restores the newest save for the same event, pull request, head and workflow run with `actions/cache/restore`, and saves the run folder's `.fc/state/` and `evidence/` with `actions/cache/save` under `if: always()` and a key ending in `run_attempt`. The post example restores nothing. `fcx github verify` checks the input digest before launch and prints the runner's recovery-limit line. The summary shows `resumed` when the run was resumed.
- **Acceptance test:** in `action-e2e.yml`, a job killed by its own `timeout-minutes` during criterion 2, then re-run, emits `run_resumed`, replays intent and criterion 1 with its evidence, boots again, and posts one summary; `tests/test_workflows.py` checks the save step runs on every exit and the post example has no cache step.
- **Docs:** `docs/how-to/verify-pull-requests-in-github-actions.md` (re-runs), `docs/explanation/how-a-run-works.md` (durability in CI), `docs/how-to/troubleshoot-a-run.md` (a run past its recovery limit).

- [x] 37.1 Red
- [x] 37.2 Green (live interruption at criterion 9, SQLite process test at criterion 2)
- [x] 37.3 Docs

## 38. Test Audit and Revert Check in CI

- **Side:** fcx (`internal/host/cli`), shared (the post job's rendering)
- **Spec:** test-audit, "The suite runs inside the sandbox", "The revert check runs new tests without the change", "Weak test patterns are flagged"
- **Inputs:** the revert check built in MVP task 17 (`internal/runner/stages/testaudit`); task 30's merge base; an invoices change whose new test passes without it.
- **Outputs:** nothing new in the audit itself. `fcx github verify` passes the merge-base checkout as `workspace.base_dir`, so the revert tree is base plus the head's new tests in CI too. The post job posts `revert-check-pass` and weak-test findings inline on the test's line, and the summary's tests line names them. A revert tree that does not build is reported as skipped with its reason.
- **Acceptance test:** in `action-e2e.yml`, the seeded change gets an inline `revert-check-pass` finding on the test's line and the tests line says one new test passes without the change; with a shallow head checkout and no base, the check is skipped with a reason, not failed.
- **Docs:** `docs/explanation/evidence-and-verdicts.md` (the revert check on a pull request).

- [x] 38.1 Red
- [x] 38.2 Green
- [x] 38.3 Docs

## 39. /fc verify and the Fork Opt-in

- **Side:** fcx (`internal/host/slash`, `internal/host/cli`, `internal/host/github`)
- **Spec:** slash-commands, "Only new comments from writers are obeyed", "/fc verify starts a run, even when triage would skip"; sandbox-hardening, "gVisor is used when available and required for forks"; forge-posting, "The post job takes its target and gate from trusted sources" (delta, dispatched runs); open question 1
- **Inputs:** lgtmaybe `cli/slash.py` and `execute_comment`; recorded `issue_comment` payloads (created by a writer, edited, created by a reader, on a fork's pull request).
- **Outputs:** `ParseCommand` for `/fc verify`; `fcx github comment` on `created` events only, with the write check through `HasRepoWrite`, fail closed. It dispatches the verify workflow on `workflow_dispatch` with the pull request number and head SHA, and replies on the pull request. `examples/github/comment.yml`; the verify example gains `workflow_dispatch` inputs, a `run-name` from them, a checkout of `refs/pull/<n>/head` that ends `not_runnable` if the head moved, and a pinned `runsc` install for forks; the post example accepts dispatched runs. Removes the entry from `docs/cli-planned.yml`.
- **Acceptance test:** the edited comment and the reader's comment dispatch nothing (the reader gets a reply); an API error dispatches nothing; the writer's comment dispatches once with the right inputs; a dispatched fork run without `runsc` ends `not_runnable` naming gVisor; a fuzz target covers `ParseCommand`.
- **Docs:** `docs/how-to/verify-fork-pull-requests.md` (new), `docs/how-to/harden-runners-for-public-repos.md` (new; ADR 0003 asks for it with this path).

- [x] 39.1 Red
- [x] 39.2 Green
- [x] 39.3 Docs

## 40. The feature-complete[bot] Identity and the gh --attach Probe

- **Side:** fcx (`internal/host/github`), shared (`services/github-app-identity/`)
- **Spec:** forge-posting, "Each host gets the richest delivery it supports"; evidence-delivery, "Evidence stores are adapters behind one port"; open questions 3 and 16
- **Inputs:** lgtmaybe `services/github_app_identity/` and `scripts/github-app-identity.py`.
- **Outputs:** a broker that swaps the post job's OIDC token for a `feature-complete[bot]` installation token, with the audience `https://feature-complete.coles.codes/github-app-identity`; an Action input to use it, with `GITHUB_TOKEN` still the default. A recorded probe of `gh --attach` with an installation token on a private repo. If it works, an `attach` store becomes the private-repo default and ADR 0008 and open question 3 are updated. If not, the questions close with the finding.
- **Acceptance test:** the broker refuses a token for another audience or repo; a post with the bot identity shows `feature-complete[bot]` as the author; the probe's outcome is recorded in `open-questions.md` with the CLI version tested.
- **Docs:** `docs/how-to/verify-pull-requests-in-github-actions.md` (the bot identity), `docs/decisions/open-questions.md`.

- [x] 40.1 Red
- [ ] 40.2 Green (deferred beyond 1.0 under [#279](https://github.com/MattJColes/feature-complete/issues/279). The live bot and private attachment check needs an installed App, a hosted broker and an authorised private test repository.)
- [x] 40.3 Docs and the open questions

## 41. Dogfooding on This Repo

- **Side:** shared (`.github/workflows/fc-verify.yml`, `fc-post.yml`, `fc-comment.yml`)
- **Spec:** every requirement above, end to end; open question 14
- **Inputs:** tasks 25 to 40, from a release of the Action pinned by SHA.
- **Outputs:** the three workflows on this repo, copied from `examples/github/`, verifying labelled pull requests that change `testdata/apps/` against a base-branch manifest for the invoices app; `demo.yml` stays the smoke test it is. A dogfood record in `plan/dogfood.md`: runs, verdicts, false results and fixes, as for the MVP.
- **Acceptance test:** a labelled pull request with the CSV export bug gets a `failed` check run and one sticky summary with evidence that opens; a re-run of its post job changes nothing; a pull request that edits `fc-verify.yml` gets the untrusted notice; `/fc verify` from a writer starts a run.
- **Docs:** `docs/tutorial/verify-your-first-change.md` (a closing section: the same run on a pull request).

- [x] 41.1 Red: the labelled pull requests, before the workflows exist
- [x] 41.2 Green: the workflows
- [x] 41.3 Dogfood record and docs

## 42. Phase 2 Gate: Seeded Bugs That Pass CI and lgtmaybe

- **Side:** shared (process; the cases live in `MattJColes/feature-complete-bench`)
- **Spec:** the Phase 2 gate in `plan/README.md`; verdict-and-gating, "Run rules V1 to V6 decide the verdict"
- **Inputs:** `MattJColes/feature-complete-bench`, created by the maintainer. Each case is an app with a base branch and one pull request. 10 seeded cases (defaults to tune) whose bug the app's own tests miss and whose description claims the broken behaviour. 5 controls that are correct. Each runs CI, a pinned lgtmaybe release, and the Action's verify and post jobs.
- **Outputs:** `plan/phase-2-gate.md`: per case, the app's CI conclusion, lgtmaybe's check conclusion, the `feature-complete` verdict, the deciding criterion and rule, the evidence link and the model. Only cases where CI and lgtmaybe both pass count toward the mark.
- **Acceptance test:** the record shows at least 8 of 10 counted seeded cases `failed` with a failed criterion whose evidence opens from the pull request, and no control `failed` (both marks are defaults to tune). A miss is studied and written up, never tuned away case by case.
- **Docs:** `plan/README.md` (gate met, with a link to the record).

- [x] 42.1 Red: cases and controls in the bench repo, record template
- [x] 42.2 Green: ten eligible seeds caught and no failed controls on v0.19.5
- [x] 42.3 Record and plan update
