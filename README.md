<h1 align="center">
  <img src="docs/assets/readme-header.png" alt="feature-complete. Proves a pull request works by running it." width="100%">
</h1>

feature-complete reads what a pull request says it does, boots the app in an
isolated sandbox, and drives the UI and API until it can show each promise
holds. It checks that the PR's tests actually cover the change, runs a scoped
security probe against what changed, and posts a [verdict](docs/reference/glossary.md#verdict) with photos, videos
and data as proof to GitHub, GitLab or your terminal.

Its sister product is [lgtmaybe](https://lgtmaybe.coles.codes/)
([repo](https://github.com/MattJColes/lgtmaybe)), and the two complement each
other. lgtmaybe reads the diff and tells you whether the code looks right.
feature-complete runs it and shows you whether the feature works.

📖 **Docs:** <https://feature-complete.coles.codes/>

> **Status: specification.** Nothing here runs yet. The design, specs and MVP
> plan are being written now. See [`plan/`](plan/) for where things stand.

## Why

Green CI and a clean code review still let broken features through. Tests
written alongside a change often check what the code does, not what the PR
promised. A reviewer reading a diff cannot see a button that does nothing or an
endpoint that returns another user's data.

feature-complete sits on the verification layer of Lauren Tan's trust pyramid:
codebase, static analysis, verification, prose, then human review, with cost
rising toward the bottom. Runtime evidence catches problems before they reach
the expensive layers.

## How a Run Works

1. **Intent.** Restate the PR as numbered acceptance [criteria](docs/reference/glossary.md#criterion), posted first so
   the author can correct them.
2. **Boot.** Build the PR head from a repo manifest (`.feature-complete.yml`)
   and start it with its services in a sandbox with no secrets and no way out.
3. **Exercise.** Drive each criterion through a real browser, HTTP and the
   shell, and sweep touched pages for console errors, failed requests,
   accessibility problems and visual changes against the base branch.
4. **Test audit.** Run the suite, then revert the source change and keep the
   new tests. A new test that still passes on the old code is not testing the
   change.
5. **Security probe.** Check new and changed routes for missing auth,
   cross-user access, injection and unsafe headers, only against the sandbox.
6. **Verdict.** `verified`, `partially verified`, `failed` or `not runnable`,
   decided by rules over the recorded evidence, not by the model's say-so. A
   docs-only change is `not applicable` and skips the run.

## Evidence

Every result links to proof you can open:

- **Videos** of the agent driving each criterion, with GIF previews in the PR
- **Photos** of touched pages at desktop and mobile widths, base vs head
- **Traces** you can step through in the Playwright trace viewer
- **Data:** HAR files, logs, test results, timings and accessibility counts
- **`report.html`:** one offline evidence viewer for the whole run

## Planned Shape

- One Go module, two binaries, split along the trust boundary.
- `fcx`: the CLI and CI entrypoint. It reads the pull request, holds the code
  host tokens and posts results. It never runs pull request code.
- `fc-runner`: the runner. It boots the app in containers, drives it with
  Playwright, HTTP and a shell, and records evidence. It survives a CI runner
  dying mid-run (DBOS on SQLite) and holds no code host tokens.
- Posts to GitHub, GitLab, Gitea and Azure DevOps, or prints locally.
- Any model provider, with keyless cloud auth for Bedrock, Vertex and Azure.
- Ships as release binaries, a container image, a Homebrew formula, a GitHub
  Action and a GitLab CI template.

The design lives in [`ARCHITECTURE.md`](ARCHITECTURE.md) and the decision
records in [`docs/decisions/`](docs/decisions/). Agents should start with
[`AGENTS.md`](AGENTS.md).

## Licence

[MIT](LICENSE)
