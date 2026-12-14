# Plan

Where feature-complete stands and what happens next. Each phase starts only
once the previous gate is met, so trust in single runs comes before CI,
security depth and parallelism.

The product spec lives in a Claude doc, "feature-complete: Product Spec".
[`spec-prompt.md`](spec-prompt.md) is the brief for the coding agent that turns
it into specs, schemas, docs and an MVP task plan in this repo.

## Phase 0: Repository and Specification

- [x] Create the repository, MIT licence
- [x] Starter files: README, `.gitignore`, `.gitattributes`, `.editorconfig`,
      `SECURITY.md`, `CONTRIBUTING.md`, stub `AGENTS.md`
- [ ] Repo description, homepage and topics (Settings, About)
- [ ] Turn on private vulnerability reporting (Settings, Security)
- [ ] Branch protection on `main`: PRs only, required checks once CI exists
- [ ] Run the specification pass in [`spec-prompt.md`](spec-prompt.md):
      `AGENTS.md`, `ARCHITECTURE.md`, ADRs, OpenSpec capability specs, JSON
      schemas, examples, MVP `tasks.md`
- [ ] Docs site scaffold: MkDocs Material, Diátaxis pages, generated
      reference pages, readability and freshness gates, `docs.yml` deploy
- [ ] Docs domain: `CNAME` record for `feature-complete` on `coles.codes`,
      custom domain and Enforce HTTPS in Pages settings, domain verified on
      the GitHub account
- [ ] Pi Durable evidence spike: crash, resume, video and HAR capture
- [ ] Repo tooling: CI for specs and docs, commitlint, release-please,
      Dependabot (uv, npm, GitHub Actions), lgtmaybe dogfood review
- [ ] Decide the open questions in the spec, including the final name

**Gate:** specs validate, `mkdocs build --strict` passes, the spike's
findings are folded into the specs.

## Phase 1: CLI MVP

`fc verify` on a local diff of a web app with an HTTP API: intent, boot,
exercise, video, photo, trace and HAR capture, `report.html`, exit codes.

**Gate:** boots and verifies your own repos locally.

## Phase 2: CI and GitHub

GitHub Action and check run, sticky PR summary with inline media, durable
resume in CI, test revert check.

**Gate:** catches seeded bugs that pass CI and lgtmaybe.

## Phase 3: Security and GitLab

Scoped security probe, GitLab MR adapter with uploaded media, Feature Map
refresh, base vs head visuals.

**Gate:** low false positives on real team PRs.

## Phase 4: Scale

Parallel criteria runs, remote sandboxes, CLI and worker apps, fix
suggestions.
