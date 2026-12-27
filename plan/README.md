# Plan

**Phase 4 implementation is archived.** The [final acceptance](#final-acceptance)
checklist remains open. Earlier gates retain their recorded outcomes.
A merged feature does not count as a successful benchmark.

The [original specification brief](spec-prompt.md) is historical.
Use the [living specs](../openspec/specs/) for current requirements.

## Phase 0: Repository and Specification

- [x] Create the repository, MIT licence
- [x] Starter files: README, `.gitignore`, `.gitattributes`, `.editorconfig`,
      `SECURITY.md`, `CONTRIBUTING.md`, stub `AGENTS.md`
- [x] Run the specification pass in [`spec-prompt.md`](spec-prompt.md):
      `AGENTS.md`, `ARCHITECTURE.md`, ADRs, OpenSpec capability specs, JSON
      schemas, examples, MVP `tasks.md`
- [x] Docs site scaffold: MkDocs Material, Diátaxis pages, generated
      reference pages, readability and freshness gates, `docs.yml` deploy
- [x] Durable evidence spike, in Go after the language change: DBOS
      crash and resume, playwright-go video, trace and HAR capture
      ([`spikes/durable-evidence/FINDINGS.md`](../spikes/durable-evidence/FINDINGS.md))
- [x] Repo tooling: CI for specs, docs and Go, commitlint, release-please,
      Dependabot (Go modules, uv, GitHub Actions, Docker), CodeQL,
      dependency review, Scorecard, govulncheck, lgtmaybe dogfood review

**Gate:** specs validate, `mkdocs build --strict` passes, the spike's
findings are folded into the specs.

## Phase 1: CLI MVP

`fcx verify` on a local diff of a web app with an HTTP API: intent, boot,
exercise, video, photo, trace and HAR capture, `report.html`, exit codes.

**Gate:** boots and verifies your own repos locally.

The MVP task list is done. Runs against a real model, and what they found,
are in [`dogfood.md`](dogfood.md).

Tasks 43 to 47 added support for outside calls and running on a Mac.
See ADR [0014](../docs/decisions/0014-fakes-for-outside-calls.md) and ADR
[0015](../docs/decisions/0015-runner-in-a-container-on-macos.md).

## Phase 2: CI and GitHub

GitHub Action and check run, sticky PR summary with inline media, durable
resume in CI, test revert check.

**Gate:** catches seeded bugs that pass CI and lgtmaybe.

The change proposal is
[`openspec/changes/0002-ci-and-github/`](../openspec/changes/0002-ci-and-github/proposal.md),
and its [task list](../openspec/changes/0002-ci-and-github/tasks.md)
carries on from MVP task 24, one task per pull request. The gate runs its
cases in `MattJColes/feature-complete-bench`. The [gate record](phase-2-gate.md)
shows the gate passed on 19 December 2026. All ten eligible seeds failed
for the planted reason. None of the five controls failed.

## Phase 3: Security and GitLab

Scoped security probe, GitLab MR adapter with uploaded media, Feature Map
refresh, base vs head visuals.

**Gate:** low false positives on real team PRs.
The [v0.23.0 benchmark](phase-3-gate.md#combined-results-on-v0230)
covered 101 changes. Ten correct changes had complete proof. Two were
wrongly failed (20%), above the 10% limit. The gate remains open.

The test audit's forward check (task 58, issue 186) landed while the gate
was open, ahead of its queued slot. Gate runs on later releases audit
edited and deleted tests too. It adds findings but never changes a
verdict, so it does not move the false failure rate the gate measures.

The [Phase 3 tasks](../openspec/changes/0004-security-and-gitlab/tasks.md)
continue from task 47. See the [proposal](../openspec/changes/0004-security-and-gitlab/proposal.md)
for the GitLab trust boundary.

The [remaining Phase 3 work](../openspec/changes/0006-security-probe/tasks.md)
stays tracked separately. Task 75 belongs to final acceptance. Phase 4
can proceed while the team gate remains open.

## Phase 4: Scale

The [implementation record](../openspec/changes/archive/2026-12-24-0007-phase-4-scale/tasks.md)
covers tasks 81 to 89. These changes still need the combined release checks below.

- [Serial recovery](https://github.com/MattJColes/feature-complete/pull/256),
  [app isolation](https://github.com/MattJColes/feature-complete/pull/257),
  [bounded batches](https://github.com/MattJColes/feature-complete/pull/258)
  and [manifest configuration](https://github.com/MattJColes/feature-complete/pull/259).
  Runs stay serial by default.
- [CLI evidence](https://github.com/MattJColes/feature-complete/pull/260)
  and [worker completion](https://github.com/MattJColes/feature-complete/pull/261).
- [Remote Docker placement](https://github.com/MattJColes/feature-complete/pull/262)
  with a trusted SSH alias and a shared workspace.
- [Interactive drive](https://github.com/MattJColes/feature-complete/pull/263)
  for one local VNC viewer.
- [Advisory test fixes](https://github.com/MattJColes/feature-complete/pull/264)
  beside the cited evidence.

The [mutation testing change](../openspec/changes/archive/2026-12-22-0005-mutation-testing/proposal.md)
adds a check on changed lines for changes lgtmaybe rates as risky. Its
[tasks](../openspec/changes/archive/2026-12-22-0005-mutation-testing/tasks.md)
are done and archived. fcx 0.24.1 is the first release with the whole
check, and its first stored bench run is in feature-complete-bench.

### Checks during implementation

Keep failing tests first, focused regressions, routine integration fixtures,
race checks, lint, spec validation, review and required CI on each PR.
Use saved observations or deterministic fixtures for regressions. For model
smoke tests, local OMP with Swift-Qwen4-35B-A3B can take synthetic prompts.
Keep private evidence and credentials out of prompts. Local results do not
count towards the team gate.

## Route to 1.0

**Hold** until the release owner records a decision on [#266](https://github.com/MattJColes/feature-complete/issues/266).
Start with advisory use. Keep the product verdict optional in branch protection.
Merge each reviewed fix after its checks pass. Close a card only when its
acceptance evidence is linked, including any independent review.

| Order | Cards and work | Evidence needed to move on |
| --- | --- | --- |
| 1. Scope | #270 owners, compatibility and support matrix, then #277 passive security reporting and disposition of tasks 68 to 80 | Link the signed-off decisions. Use the [defaults](../docs/decisions/open-questions.md) for development. Never count an unavailable check as clean. |
| 2. Correctness | Start #271 Docker reproduction now. After scope, replay stated and inferred promises (#272), propose criterion and attempt outcome checks before changing the contract (#273), then replay the first blockers at fixed budgets (#274). Check both partial policies across reports and exits (#275). | Record Linux and Mac results, paired wrong and right outcomes per surface, independent omission counts and the change in completion, calls and time. |
| 3. Candidate | After #271, rehearse install, upgrade and rollback (#284) and recovery under load (#281). Check privacy and expiry (#276), App identity or explicit deferral (#279) and offline model fixtures (#283). After #275, test live delivery (#280) and independent review (#282). | Use the same revision and digests for every supported combination. Link redacted proof, environment, skips and blockers on each card. |
| 4. Launch preparation | Reconcile onboarding with #277 and run a fresh-user trial (#285). Verify protection and recovery with an admin (#286). Name support and rollback owners and rehearse a patch and withdrawal (#292). | Record the public install path, required job results, response targets and rollback rehearsal before the release decision. |
| 5. Evaluation and release | Prepare #289 after scope. Freeze cohorts, reviewers, model, limits and retry policy before scoring. Run #290 last with explicit budget approval. Require owner approval on #266 before #291 publication. | Verify provenance and public installs. Pause on skew or lost evidence. Record #292 decisions at launch, 24 hours and seven days. |

Keep the controlled, [team](phase-3-gate.md#scoring) and held-out cohorts
separate. Require at least eight of ten eligible seeds caught, zero failed
controls and at most 10% false failures among at least ten correct completed
changes. Report partials and independently adjudicable results over all 101
team heads. Require fewer than 20% partials (at most 20), at least 80%
adjudicable (at least 81) and zero confirmed false verifications across
all cohorts. Report counts and 95% Wilson intervals for each rate. Preserve
first completions and retry history. A changed
candidate needs fresh scoring and affected acceptance checks.

### Release scope and compatibility (#270)

MattJColes, as repository maintainer, owns scope, engineering, distribution,
evaluation, support and rollback. Independent review stays separate. Record
the reviewer's name before unblinding any results. These are qualification
targets. No combination has passed 1.0 acceptance yet.

| Status | Combinations |
| --- | --- |
| Target | Linux amd64 with local Docker, serial web and HTTP runs, CLI or same-repository GitHub Actions with the default token, local reports or GitHub artifacts. Qualify Anthropic API key access with `claude-sonnet-5-5` for both roles. |
| Preview | macOS, arm64, remote Docker, parallel runs, CLI and worker targets, interactive drive, mutation and suggestions, GitLab and other forge adapters, external stores, other models and keyless access. Exercise these where the cards require it and report gaps. |
| Deferred | Windows, hosted runners, opt-in fork execution, App identity and private attachments (40.2), active probes and comparisons (68 to 80 of 0006). Keep the team re-score in #290. No active probe result is available. |

Keep the feature-complete name and `fcx` command. Adopt the
[documented defaults](../docs/decisions/open-questions.md) for 1.0 within
this scope. Forks without credentials remain `not_runnable`. Private GitHub
media stays artifact only. Use the browser pinned by playwright-go. Mark
assumed criteria and count them. Keep partial exit 1 by default and allow
exit 0 with a neutral check via `gate.partial: pass`. Keep checks advisory
until a team explicitly opts into enforcement.

Within 1.x preserve CLI flags, exit meanings, manifest keys and defaults,
Action inputs, JSON fields and report links. Announce deprecations in
release notes with a migration at least one minor release before removal
in a new major. Add optional contract fields in a minor and bump the
contract major for other changes. Pair host and runner versions. Keep the
original binaries to resume saved runs. Export reports before upgrading,
start fresh runs on the new version and retain old reports for rollback.
Preview modes carry no stability promise.

### Repository checks on 27 December 2026

The maintainer chose PR-only changes to `main` with zero required approvals.
GitHub requires `check` and `commitlint` from GitHub Actions, including for
admins. The product verdict remains advisory. Force pushes and branch
deletion are disabled. Private vulnerability reporting is enabled.
[Protection evidence and recovery work](https://github.com/MattJColes/feature-complete/issues/286).

The repository About section now lists the description, homepage and five
topics. The custom domain points to Pages. HTTP redirects to HTTPS, the
docs root returns 200 and Pages enforces HTTPS. The Pages API did not
confirm account-level domain verification. Keep that check open under
[#285](https://github.com/MattJColes/feature-complete/issues/285).

## Final acceptance

See the [load registration, support policy and withdrawal drill](release-rehearsal.md).

Run this checklist after all planned features are implemented. Add any new
complex, paid or human-led checks here as they arise. Record the candidate
revision, environment, result and evidence link for each check. Leave
blocked or unrun checks open. A green PR alone cannot close these gates.

### Account settings and decisions

- [x] Repo description, homepage and topics (Settings, About)
- [x] Private vulnerability reporting enabled. Verified through the GitHub repository API on 24 December 2026.
- [x] Branch protection on `main`: PRs only, require the `check` status
      (from `ci.yml`) and `commitlint`
- [ ] Docs domain ([steps](../docs/how-to/set-up-the-docs-domain.md)):
      `CNAME` record for `feature-complete` on `coles.codes`,
      custom domain and Enforce HTTPS in Pages settings, domain verified on
      the GitHub account
- [ ] Decide the open questions in the spec, including the final name. Each
      has a default in
      [`docs/decisions/open-questions.md`](../docs/decisions/open-questions.md);
      work proceeds on the defaults

### Combined release and benchmarks

- [ ] Complete the [task 40.2 bot identity and attachment check](../openspec/changes/0002-ci-and-github/tasks.md) with the required account access.
- [ ] Exercise the combined release on representative CLI, worker and web apps. Compare serial and parallel runs under load, interrupt and resume a remote run, and check isolation, budgets, evidence and cleanup.
- [ ] Complete the human walkthrough of headed drive, media, forge delivery and suggested fixes. Record any unresolved discrepancies.
- [ ] Complete outstanding complex verification in the [earlier task list](../openspec/changes/0006-security-probe/tasks.md). Keep incomplete implementation and missing evidence explicit.
- [ ] Run paid benchmarks last, only with an approved budget. Register the candidate and cases before spending. Finish tasks 75 and 80 where applicable. Follow the [team scoring rules](phase-3-gate.md#scoring) on one checksummed release, preserve the 101 heads, first completions and infrastructure retries, and report incomplete runs separately. Record the decision in the gate record without pooling releases or substituting diagnostics.
