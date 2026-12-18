---
description: Every open question from the specification pass, the default chosen so work can go on, and where the product spec, the brief and this repo disagree.
---

# Open Questions

Each question has a default, so work never waits on it. A question closes when
the maintainer confirms or changes the default; record the answer and move
the entry to "Closed".

## Where the Sources Disagree

The product spec (Claude doc "feature-complete: Product Spec", revision 24)
is the source of truth for scope. The brief (`plan/spec-prompt.md`) was
written from it. This repo differs from both in these places.

| Topic | Product spec | Brief | This repo | Why |
|---|---|---|---|---|
| Languages | Python `fcx`, TypeScript `fc-runner` | same | Go for both | Maintainer's decision during this pass ([0010](0010-go-for-both-binaries.md)) |
| lgtmaybe reuse | import as a library | import, extend, port or copy | port and copy only | Go cannot import Python ([0002](0002-reuse-lgtmaybe-by-porting.md)) |
| Durable runtime | Pi Durable | Pi Durable | DBOS Transact Go on SQLite | Pi Durable is TypeScript only ([0007](0007-durability.md)) |
| Model layer | pi-ai | pi-ai | official Go SDKs behind `ModelClient` | [0011](0011-model-access.md) |
| `chatgpt` provider | implied by "matching lgtmaybe" | same | dropped | no Go client for its OAuth flow |
| Verdicts | four, plus "not applicable" for docs-only changes | four | five, with `not_applicable` | spec wins over brief ([0009](0009-verdict-rules.md)) |
| Report example | heads a run with a failed criterion and a high security finding "partially verified" | not shown | that run is `failed` (rule V4); `examples/report/` shows it so | a failed criterion or confirmed high finding must block a merge |
| Exit code for `partially_verified` | not stated | 0, 1 or 2 | 1 by default, `gate.partial` sets it | the spec lists only three outcomes |
| Ports | adds `SupportsStickyComment` | names `SupportsEvidenceUpload` | both, plus `SupportsInlineFindings` | spec wins; the third serves inline comments on lines tied to failures |
| Spike folder | "Pi Durable evidence spike" | `spikes/pi-durable-evidence/` | `spikes/durable-evidence/` | the spike tests DBOS, so the old name would mislead |
| Distribution | PyPI and npm | PyPI and npm or a bundled binary | GitHub Releases (GoReleaser), GHCR, Homebrew, composite Action, GitLab template | Go binaries |
| Manifest model keys | `model.provider`, `model.model` | not stated | spec's keys, plus optional `model.triage_model` | ADR 0011 first used `model.main` and `model.triage`; aligned to the spec |
| CLI reference source | Click command tree | Click command tree | the Cobra tree, dumped to `docs/cli-tree.json`, plus `docs/cli-planned.yml` for commands not built yet | Go has no Click ([0010](0010-go-for-both-binaries.md)) |

The product spec doc itself still says Python and TypeScript. Updating it is
the maintainer's call.

## Open

1. **Fork pull requests.** GitHub gives a fork's `pull_request` run no secrets
   and no OIDC token, so no model call is possible. **Default:** a fork run
   ends `not_runnable` with reason `no_model_credentials`. A maintainer opts a
   fork in with `/fc verify`, which dispatches a run with a read-only token
   and a model credential, and needs gVisor or an ephemeral VM runner
   ([0003](0003-fork-safety-inverts-lgtmaybe.md)).
2. **Does the [criteria](../reference/glossary.md#criterion) comment block the run?** **Default:** no. The run
   goes on with the posted criteria. An author's `/fc criteria` edit reruns
   only the criteria it changes.
3. **Private GitHub repos and inline media.** **Default:** artifact only, no
   inline media. GitHub CLI 2.107.0 lists `--attach` in both `gh pr comment
   --help` and `gh issue comment --help`. The private repository upload
   with an installation token awaits App registration. If it works,
   attachments become the default. Who pays for a bucket store: the user,
   in their own cloud account ([0008](0008-evidence-stores.md)).
4. **Gate for `partially_verified`.** **Default:** fail (exit 1, check
   `failure`), because an unverified criterion should not merge unseen.
   `gate.partial: pass` turns it into exit 0 and check `neutral`.
5. **Do [assumed criteria](../reference/glossary.md#assumed-criterion) count toward the [verdict](../reference/glossary.md#verdict)?** **Default:** yes, like
   stated ones, and the report marks them.
6. **Hosted runner pool** (Cloudflare Containers, Fly, Modal). **Default:**
   not in v1; the user's own CI runs everything.
7. **Next surface after web.** **Default:** CLIs first (the manifest already
   has `surfaces.cli`), then background workers, then mobile.
8. **Name.** **Default:** keep `feature-complete`. The spec floats `wfmaybe`
   to pair with lgtmaybe. With Go, PyPI and npm names no longer matter; the
   names to check are the GitHub repo, the Homebrew formula, the GHCR image,
   the bot name and the docs subdomain. The host binary is `fcx`, not `fc`:
   bash and zsh have an `fc` builtin that wins over `PATH`, so `fc verify`
   printed nothing and exited 0. The runner keeps the name `fc-runner`.
9. **GoatCounter site.** Closed, see below. The number stays so links to the
   questions after it still hold.
10. **Local browser on macOS and Windows.** Closed, see below.
11. **Playwright version lag.** playwright-go v0.6401.0 pins driver 1.64.1;
    Playwright's latest is 1.66.0. **Default:** follow playwright-go; do not
    patch the driver version.
12. **R2 keyless auth.** No OIDC federation for R2 was confirmed. **Default:**
    R2 uses an API token held by the post job only.
13. **Azure keyless in Actions.** Whether `azure/login` leaves credentials
    that `DefaultAzureCredential` can use is unconfirmed. **Default:** the
    composite Action writes a federated token file and sets
    `AZURE_FEDERATED_TOKEN_FILE`, as lgtmaybe's federation port does for
    Forgejo.
14. **Check runs created from `workflow_run`.** Resolved on
    [the CSV pull request](https://github.com/MattJColes/feature-complete/pull/122).
    The post job used `GITHUB_TOKEN` and set `head_sha` to the pull request
    head. The [failed check](https://github.com/MattJColes/feature-complete/runs/155014307849)
    appeared in the pull request checks.
15. **Base screenshots cache.** **Default:** cached per main commit, keyed by
    page, viewport and manifest hash, in the CI cache. Never shared across
    repos.
16. **The GitHub App for `feature-complete[bot]`.** **Default:** a separate
    App and broker audience (`https://feature-complete.coles.codes/github-app-identity`),
    modelled on lgtmaybe's. Local tests verify the signed audience,
    repository, owner and default branch. App registration and hosting
    are deferred. Confirm the author on a real pull request after both.

17. **Playwright server container.** The spike proved the Linux host
    shortcut, not `BrowserType.Connect` to a `run-server` container on the
    internal network. **Default:** keep the container path for CI and the
    release image, and make it the first thing the browser task proves.
18. **Headless shell only.** `install --only-shell chromium` might cut 403 MB
    from the image. **Default:** ship both until the browser task measures
    whether recording and traces work on the shell alone.
19. **DBOS reuse policy.** `GetWorkflowStatus` before start is the chosen
    check for a version change. `WorkflowIDReusePolicyReject` might do the
    same in one call and is untested. **Default:** status lookup.
20. **Do exercise photos go to the model?** The agent reads pages through
    their ARIA snapshot and text, which are
    [redacted](../reference/glossary.md#redaction). **Default:** photos go
    to the model only for visual comparison and for a criterion about how a
    page looks, so less page content leaves the machine.
21. **Where does a local ollama server live on macOS?** There `fc-runner`
    runs inside the release image, so `localhost` is the container.
    **Default:** `host.docker.internal`, set through `model.api_base`.
    Untested until task 13.
22. **Which paths count as infrastructure?** Intake needs path rules for
    `infra_only`. **Default:** `cdk.json`, `cdk.context.json`, `*.tf`,
    `*.tfvars`, `Pulumi*.yaml`, `template.y*ml` and `samconfig.toml`,
    `Chart.yaml` and the `templates/` folder beside it, and any folder named
    `infra/`, `infrastructure/`, `deploy/`, `terraform/`, `cdk/` or `k8s/`.
    A list to tune; the triage model decides what the rules miss, such as a
    stack file outside those folders.
23. **Can the sandbox reach the host?** On Linux, a container on an
    `--internal` network reaches the host through the network's gateway
    address (seen with Docker 29.9.3 in task 10). Setting
    `com.docker.network.bridge.inhibit_ipv4` closes that, but it also stops
    the host reaching the containers, which a host-side browser needs.
    **Default:** leave the gateway open and document it. Run verifications
    on throwaway CI runners, and bind local services to `127.0.0.1`.
    Revisit once task 11 settles where the browser runs.
24. **Can a built image be reused?** The spec once tagged images with a
    hash of the lockfiles, Dockerfiles and compose files. That hash leaves
    out the app's source, so a pull request that changes only source would
    reuse an image built from other code and run it. **Default:** no image
    is reused. The base photo cache already means base is not built again
    for a second pull request on the same base. Image reuse may come back
    keyed by the whole build context, measured against the build time it
    saves.
25. **Where does `fcx drive`'s headed browser run?** Closed, see below.
26. **Is data reset between [criteria](../reference/glossary.md#criterion)?**
    A run seeds the database once at boot. Each criterion then adds its own
    data through the app, so one criterion can see another's rows.
    **Default:** no reset; criteria make their own data and do not assume an
    empty table. A reset per criterion (a snapshot of each data volume,
    restored before each attempt) waits for a run that a leftover row broke.

## Closed

The maintainer handed the next five to the lead on 2026-12-17 to decide.

- **Gate fields on local runs.** Keep `gate.check_conclusion` and
  `gate.commit_status` in every result, local runs included, as contract 2.0
  has them. They follow from the verdict and the gate settings alone, so a
  local run fills them at no cost. Dropping them from local runs would make
  a required field optional, which is a major contract change, for no gain.
  The phase 2 post job recomputes all three gate fields and refuses a result
  whose gate disagrees.
- **Missing base photos.** A base branch that will not boot, or a base page
  that will not load, never throws away the head sweep. The visual
  comparison skips the shots it has no base photo for, the pre-existing 5xx
  check leaves its findings as they were, and the result warns
  `base_photos_missing` with the reason. A finding that base could not
  clear stays able to fail the gate, because the rules only move a result
  away from `verified`.
- **Where does `fcx drive`'s headed browser run (question 25)?** In the
  run network, never on the host. A VNC server runs with the headed browser
  inside the run network. A relay container on that network publishes only
  the VNC port on the host's loopback, the way the allowlist proxy bridges
  the build phase. The developer opens it with any VNC viewer or a
  noVNC page from the same relay. Mounting the host's display socket and a
  host browser are both ruled out: the first hands the container the whole
  desktop, the second runs the pull request's page code on the host. It is
  built in phase 4; until then `fcx drive` stays hidden.
- **A benchmark repo.** Yes: `MattJColes/feature-complete-bench`, shaped
  like lgtmaybe-bench. It holds runnable apps with seeded changes and their
  expected verdicts, runs released `fcx` against several models with
  repeats, and keeps a leaderboard of verdict accuracy, model calls and run
  time. The demo apps in `testdata/apps/` stay here as the smoke test that
  `demo.yml` runs; the bench copies them as its first cases. The phase 2
  gate cases run there.
- **Homebrew.** Now, through the tap `MattJColes/homebrew-tap` that
  lgtmaybe already publishes to, so users run `brew install --cask
  MattJColes/tap/feature-complete`. The release workflow installs the cask
  GoReleaser builds on macOS and pushes it only if `fcx version` prints the
  release. It needs the repo secret `HOMEBREW_TAP_TOKEN`.
- **Local browser on macOS and Windows (question 10).** On a Mac, `fcx`
  runs `fc-runner` in the release image at its own version, and that
  container joins each run network the sandbox makes. It gets the Docker
  socket, the run folder at its host path and the allowlisted environment
  by name, and publishes no port. `FC_RUNNER` picks `host` or `container`,
  with `container` the default on macOS and `host` elsewhere, and
  `FC_RUNNER_IMAGE` overrides the image. Linux CI tests the container path,
  since GitHub's macOS runners have no Docker. Windows stays unsupported for
  runs: its paths cannot be mounted at their own path in a Linux container.
  See [Run on a Mac](../how-to/run-on-a-mac.md).
- **GoatCounter site (question 9).** None. The maintainer dropped analytics,
  so the docs site counts nothing.
- **Verdict by rules, model, or both?** Both, with the rules holding a veto
  that can only move a result away from `verified`
  ([0006](0006-verdict-from-rules-over-evidence.md)).
- **Import lgtmaybe now or extract a shared package first?** Neither: port
  ([0002](0002-reuse-lgtmaybe-by-porting.md)).
- **Which lgtmaybe modules are a stable public surface?** None needs to be;
  nothing is imported.
