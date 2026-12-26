## Why

The MVP proved a single run: `fcx verify` boots a change locally, drives it,
records evidence and reaches a verdict by rules. Nothing reaches a pull
request yet. The hidden `--pr` and `--post` flags fail, and
`examples/github/verify.yml` and `post.yml` say "Planned: not usable yet".

Phase 2 puts that run where reviewers are. A labelled GitHub pull request is
verified in CI, and the result comes back as a `feature-complete` check run
and one sticky summary. The summary carries inline media where an evidence
store allows it. A crashed or re-run CI job resumes its run instead of paying
for it twice. The test audit's revert check, built in the MVP, runs on every
CI run and posts what it finds.

The order follows ADR 0003. The post job holds the write token and parses
hostile data, so the code that lets it trust nothing comes first. Posting
comes after that.

## What Changes

- **The post job trusts nothing.** An artifact validator (bundle cap,
  schemas, SHA-256 sums, sizes, sniffed types, paths and links), fuzzed.
  The post job re-derives the facts the verdict rules read, re-runs the
  rules and the gate, re-renders `report.md` and `report.html`, runs
  redaction a second time and defangs every string.
- **Attempt windows in the result.** Each criterion result gains an optional
  `attempt_windows` list, so the post job can check that evidence falls in
  its attempt. The trace and HAR parsers behind rule C6 move to
  `internal/core`, so both binaries decide runtime errors the same way.
- **The GitHub forge adapter**, ported from lgtmaybe's REST gateway (ADR
  0002). It reads pull request context, keeps sticky comments, sets check
  runs, posts inline findings and checks write access, all with the `fc-`
  marker family and a check run named `feature-complete`.
- **`fcx verify --pr` and `--post`**, so a developer can verify and post to a
  remote pull request from their own machine, plus `--leads` for lgtmaybe
  findings.
- **`fcx github verify` and `fcx github post`**, the two halves of the CI
  split. Verify runs on `pull_request` with a read-only token and posts
  nothing. Post runs on `workflow_run`, never checks out pull request code,
  and sets the check run and the sticky summary.
- **Evidence stores** (ADR 0008). The `EvidenceStore` port and the
  `artifact` store come first. It is the default, and the only choice for a
  private repo that has not acknowledged capability links. Then the
  `fc-evidence` branch store for public repos, then S3, R2, GCS and Azure
  Blob, keyless where the cloud supports it.
- **The release image runs a whole verify on Linux CI.** `fc-runner` inside
  the image joins the run network, so `fcx doctor` and `fcx github verify`
  boot from the image (open question 10, Linux side).
- **The composite Action** `MattJColes/feature-complete@v1` with `command:
  verify`, `post` or `comment`, and a release step that moves the `v1` tag.
- **Durable resume across CI re-runs.** The verify job saves the run's state
  and evidence on every exit and restores them on a re-run.
- **The test audit in CI.** The revert check already exists
  (`internal/runner/stages/testaudit`, MVP task 17). Phase 2 gives it a base
  checkout at the merge base in CI, and posts its findings inline.
- **`/fc verify`** for writers, and the fork opt-in it dispatches (open
  question 1).
- **The `feature-complete[bot]` identity** and the `gh --attach` probe (open
  questions 16 and 3).
- **Dogfooding** on this repo, then the **Phase 2 gate** run in
  `feature-complete-bench`.

## Capabilities

### New Capabilities

None. Every capability already has a living spec in `openspec/specs/`.

### Modified Capabilities

This change implements the Phase 2 parts of these capabilities:

- `forge-posting`: all of it, for GitHub.
- `evidence-delivery`: stores and inline media.
- `slash-commands`: `/fc verify` only.
- `distribution`: the Action and its tag.
- `verdict-and-gating`: the post job and the check run.
- `durability`: resume in CI.
- `test-audit`: the audit in CI.
- `sandbox-hardening`: the hostile artifact, and gVisor for forks.

Seven requirements are tracked under `specs/` in this folder. The posting and
verdict requirements already exist in the living specs. Retain their anchors
when applying the updates.

- `forge-posting`, MODIFIED: the post job takes its target and gate from
  trusted sources. The pull request comes from the event, the gate settings
  from the base branch.
- `forge-posting`, MODIFIED: a pull request that edits the verify workflow gets
  no verdict posted.
- `verdict-and-gating`, MODIFIED: the post job re-derives the facts the rules
  read, using `attempt_windows` and the shared parsers.
- `durability`, MODIFIED: CI resume saves state and evidence together on
  every exit, under keys that a re-run can add to.
- `intent-and-criteria`, MODIFIED: criteria post early only where `fcx`
  holds a write token. In CI they arrive with the summary.
- `evidence-delivery`, MODIFIED: the summary's fixed shape gains an inline
  evidence block, filled only from store URLs.
- `distribution`, MODIFIED: the Action also takes `command: comment` and
  runs its own version of the image with the workspace at its runner path.

### Out of Scope for This Change

- GitLab, Gitea and Azure DevOps posting, the security probe, `fcx map
  refresh` in CI, and base vs head visuals in CI: Phase 3.
- `/fc criteria` and `/fc rerun`. Both need a partial re-run that keeps
  earlier results and evidence at the same head, and the run key gives one
  run per head. The gate needs only `/fc verify`. They move to Phase 3.
- Leads in CI. `--leads <file>` arrives here for local runs. Reading
  lgtmaybe's posted review from the verify job waits for a real need.
- A base photo cache shared across pull requests in CI. A pull request's
  cache cannot be read by another pull request, so sharing needs a job on
  `main`. It belongs with base vs head visuals in Phase 3.
- `fc-runner` inside the release image on macOS and Windows hosts (open
  question 10, Docker Desktop side): the image path here is for Linux CI.
- The Homebrew tap. The `distribution` spec already covers it, and it is
  published separately from this change.
- Parallel criteria, remote sandboxes and a hosted runner pool: Phase 4.

## Contract

The run contract goes from 4.0 to **4.1**: one new optional field,
`attempt_windows` on each criterion result. That is a minor bump by the
versioning rule, so `fcx` 4.0 still reads a 4.1 result. The gate fields
`exit_code`, `check_conclusion` and `commit_status` stay as they are. The
post job recomputes all three and refuses a result whose values differ.
`rules_version` stays 2. No task here needs a major bump. If one turns out
to, it stops and asks first.

## Design Questions and the Defaults Taken

Each has a default, so no task waits on it.

1. **A pull request that edits the verify workflow.** On `pull_request`,
   GitHub runs the workflow file from the pull request's merge commit, so a
   pull request can replace the verify job and upload any artifact.
   **Default:** the post job reads the run's workflow path from the API. When
   the pull request changes that file or anything under `.github/actions/`,
   it posts no verdict, sets the check run to `action_required`, and points
   at `/fc verify`, which runs the base branch's workflow.
2. **What the post job needs to re-run the rules.** The result records how
   many attempts ran, not when, and C6's runtime errors are measured on the
   runner. **Default:** `attempt_windows` in the result (contract 2.1). The
   post job re-reads traces and HAR files with parsers moved to
   `internal/core`, under the size caps. It refuses a result it cannot
   re-check.
3. **Where the reviewer finds `report.html` with the artifact store.** The
   verify job's `report.html` must never be the one published. **Default:**
   the post job uploads its own `fc-report` artifact (its re-render and the
   validated evidence). The summary links to the post run.
4. **The verify job's exit code.** `cli-and-local` says every command that
   produces a verdict exits by the gate. **Default:** keep that, so the
   verify job shows red on `failed`. The docs tell maintainers to require the
   `feature-complete` check, not the verify job.
5. **Which pull request a dispatched run is for.** A `workflow_dispatch` run
   carries no pull request in its `workflow_run` event, and its head SHA is
   the default branch's. **Default:** the base branch's verify workflow sets
   `run-name` from its inputs (pull request number and head SHA). The post
   job reads the run name from the API, parses it strictly, and checks it
   against the result's run key.
6. **The base checkout in CI.** `pull_request.base.sha` is the base branch's
   tip, not the merge base that ADR 0004 asks for. **Default:** `fcx github
   verify` takes the merge base from the compare API and refuses a base
   checkout at any other commit. The example workflow checks out base with
   full history so the step can move to it.
7. **Cache keys for CI state.** A cache key cannot be overwritten, so a
   re-run cannot save under the key it restored. **Default:** the versioned
   key includes event, pull request, head SHA, `run_id` and `run_attempt`.
   Restore by the prefix without the attempt. The host checks a digest of
   the inputs before starting recovery. If a runner disappears, a retry
   uses the last save from that run or starts fresh if there is none.
8. **Criteria posted early.** The verify job holds no write token.
   **Default:** in CI the criteria arrive with the summary. Early posting
   stays for `fcx verify --pr --post`.
9. **No trigger, or no result.** **Default:** with no matching label, path or
   slash command, `fcx github verify` exits 0 and writes nothing. The post
   job then exits 0 and posts nothing if the verify run succeeded. If the
   verify run failed with no artifact, it sets the check run to
   `action_required`, saying the verify job broke before it wrote a result.
10. **Forks and gVisor on hosted runners.** **Default:** the dispatched fork
    run installs a pinned `runsc` release, checked by its checksum, before
    the Action runs. `fc-runner` still refuses an opted-in fork without it.
    The run checks out `refs/pull/<n>/head` and ends `not_runnable` if the
    head moved after the maintainer's comment.

## Gate

Phase 2 is done when the cases in `MattJColes/feature-complete-bench`, run
through the Action's verify and post jobs, show seeded bugs caught that
the app's own CI and lgtmaybe both pass. The pass mark is a default to
tune. At least 8 of 10 seeded cases end `failed`, each with a failed
criterion whose evidence a reviewer can open from the pull request. None of
5 control cases (correct changes) ends `failed`. This repo's `demo.yml` stays a smoke
test. The bench repo also compares models; the gate record names the model
that ran it.
