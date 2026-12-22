# Plan

Where feature-complete stands and what happens next. Each phase starts only
once the previous gate is met, so trust in single runs comes before CI,
security depth and parallelism.

The [original specification brief](spec-prompt.md) is historical.
Use the [living specs](../openspec/specs/) for current requirements.

## Phase 0: Repository and Specification

- [x] Create the repository, MIT licence
- [x] Starter files: README, `.gitignore`, `.gitattributes`, `.editorconfig`,
      `SECURITY.md`, `CONTRIBUTING.md`, stub `AGENTS.md`
- [ ] Repo description, homepage and topics (Settings, About)
- [ ] Turn on private vulnerability reporting (Settings, Security)
- [ ] Branch protection on `main`: PRs only, require the `check` status
      (from `ci.yml`) and `commitlint`
- [x] Run the specification pass in [`spec-prompt.md`](spec-prompt.md):
      `AGENTS.md`, `ARCHITECTURE.md`, ADRs, OpenSpec capability specs, JSON
      schemas, examples, MVP `tasks.md`
- [x] Docs site scaffold: MkDocs Material, Diátaxis pages, generated
      reference pages, readability and freshness gates, `docs.yml` deploy
- [ ] Docs domain ([steps](../docs/how-to/set-up-the-docs-domain.md)):
      `CNAME` record for `feature-complete` on `coles.codes`,
      custom domain and Enforce HTTPS in Pages settings, domain verified on
      the GitHub account
- [x] Durable evidence spike, in Go after the language change: DBOS
      crash and resume, playwright-go video, trace and HAR capture
      ([`spikes/durable-evidence/FINDINGS.md`](../spikes/durable-evidence/FINDINGS.md))
- [x] Repo tooling: CI for specs, docs and Go, commitlint, release-please,
      Dependabot (Go modules, uv, GitHub Actions, Docker), CodeQL,
      dependency review, Scorecard, govulncheck, lgtmaybe dogfood review
- [ ] Decide the open questions in the spec, including the final name. Each
      has a default in
      [`docs/decisions/open-questions.md`](../docs/decisions/open-questions.md);
      work proceeds on the defaults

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
The [Phase 3 gate record](phase-3-gate.md#task-75-reporting-snapshot)
tracks 95 registered changes. At the v0.23.0 checkpoint, nine of the
first 85 had complete proof of correct behaviour, with one false failure.
The gate requires at least ten correct, completed changes.

The test audit's forward check (task 58, issue 186) landed while the gate
was open, ahead of its queued slot. Gate runs on later releases audit
edited and deleted tests too. It adds findings but never changes a
verdict, so it does not move the false failure rate the gate measures.

The [Phase 3 tasks](../openspec/changes/0004-security-and-gitlab/tasks.md)
continue from task 47. See the [proposal](../openspec/changes/0004-security-and-gitlab/proposal.md)
for the GitLab trust boundary.

No Phase 3 task built the security probe. The
[probe tasks](../openspec/changes/0006-security-probe/tasks.md) do, from
task 68. Tasks 68 to 75 are baseline; re-score the Phase 3 sample with
them on before the gate closes. See the
[proposal](../openspec/changes/0006-security-probe/proposal.md).

## Phase 4: Scale

Parallel criteria runs, remote sandboxes, CLI and worker apps, fix
suggestions.

The [mutation testing change](../openspec/changes/archive/2026-12-22-0005-mutation-testing/proposal.md)
adds a check on changed lines for changes lgtmaybe rates as risky. Its
[tasks](../openspec/changes/archive/2026-12-22-0005-mutation-testing/tasks.md)
are done and archived. fcx 0.24.1 is the first release with the whole
check, and its first stored bench run is in feature-complete-bench.
