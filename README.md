<h1 align="center">
  <img src="docs/assets/readme-header.png" alt="feature-complete. Proves a pull request works by running it." width="100%">
</h1>

feature-complete reads what a change says it does, boots the app in an
isolated sandbox, and drives the UI and API until it can show each promise
holds. It checks that the change's tests actually cover it, and gives a
[verdict](docs/reference/glossary.md#verdict) with photos, videos and data as
proof, in your terminal and an HTML report.

Its sister product is [lgtmaybe](https://lgtmaybe.coles.codes/)
([repo](https://github.com/MattJColes/lgtmaybe)), and the two complement each
other. lgtmaybe reads the diff and tells you whether the code looks right.
feature-complete runs it and shows you whether the feature works.

📖 **Docs:** <https://feature-complete.coles.codes/>

> **Status: before 1.0.** [Install fcx](docs/how-to/install-the-cli.md) to check a local branch.
>
> [Verify pull requests with GitHub Actions](docs/how-to/verify-pull-requests-in-github-actions.md)
> or [verify merge requests in GitLab](docs/how-to/verify-merge-requests-in-gitlab.md).
> Start with an optional check. [Read the report](docs/how-to/read-a-report.md)
> before using verdicts to block merges.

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

1. **Intent.** Restate the change as numbered acceptance [criteria](docs/reference/glossary.md#criterion), from its
   commits and diff.
2. **Boot.** Build your branch from a repo manifest (`.feature-complete.yml`)
   and start it with its services in a sandbox with no secrets and no way out.
3. **Exercise.** Drive each criterion through a real browser, HTTP and the
   shell, and sweep touched pages for console errors, failed requests,
   accessibility problems and visual changes against the base branch.
4. **Test audit.** Run the suite, then revert the source change and keep the
   new tests. A new test that still passes on the old code is not testing the
   change.
5. **Verdict.** `verified`, `partially verified`, `failed` or `not runnable`,
   decided by rules over the recorded evidence, not by the model's say-so. A
   docs-only change is `not applicable` and skips the run.

### What the Security Setting Does

The runner checks for [redaction](docs/reference/glossary.md#redaction)
matches in responses the sweep already reads.
It does not run an active security probe. The `probe_tool_missing`
warning gives the number of responses checked and how many had a match.
A match alone does not confirm a security problem.

| `security.level` | What runs today | Planned sandbox checks |
|---|---|---|
| `off` | No count or warning. Evidence redaction still runs. | None |
| `baseline` (default) | Response count and warning | Native checks for access control, headers, cookies, CORS and exposed data |
| `standard` | Same as `baseline` | Baseline plus ZAP and nuclei |

See [Configure the redaction count](docs/how-to/write-a-manifest.md#configure-the-redaction-count)
and [Read a report](docs/how-to/read-a-report.md).

## Evidence

Every result links to proof you can open:

- **Videos** of the agent driving each criterion, with GIF previews
- **Photos** of touched pages at desktop and mobile widths, base vs head
- **Traces** you can step through in the Playwright trace viewer
- **Data:** HAR files, logs, test results, timings and accessibility counts
- **`report.html`:** one offline evidence viewer for the whole run

## Getting Started

You need Docker on Linux or a Mac, an app that starts with `docker
compose`, and a key for a model provider or a local model. The
[docs](https://feature-complete.coles.codes/) walk you through installing
`fcx`, writing a manifest and verifying your first change. On macOS,
`brew install --cask MattJColes/tap/feature-complete` installs both binaries,
and `fcx` runs `fc-runner` in the release image
([Run on a Mac](https://feature-complete.coles.codes/how-to/run-on-a-mac/)).
Go 1.26 or later is only for building from source.

## Contributing

One Go module builds two binaries, split along the trust boundary. `fcx` is
the CLI: it reads your change and writes the report, and never runs your
code. `fc-runner` boots the app in containers, drives it with Playwright,
HTTP and a shell, and records evidence. It survives being stopped mid-run
(DBOS on SQLite) and holds only the model credential.

The design lives in [`ARCHITECTURE.md`](ARCHITECTURE.md), the decision
records in [`docs/decisions/`](docs/decisions/) and the plan in
[`plan/`](plan/). Agents should start with [`AGENTS.md`](AGENTS.md).

## Licence

[MIT](LICENSE)
