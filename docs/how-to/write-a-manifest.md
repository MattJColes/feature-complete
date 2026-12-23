---
description: Draft .feature-complete.yml with fcx init, fill in how to build, start, seed and log in to your app, and check it boots with fcx doctor.
---

# Write a Manifest

**Goal.** At the end your repository has a
[manifest](../reference/glossary.md#manifest), `.feature-complete.yml`, on
its main branch, and `fcx doctor` boots your app with it. The manifest tells
feature-complete how to build and start your app in the
[sandbox](../reference/glossary.md#sandbox), seed it, log in to it and run
its tests. See the [manifest reference](../reference/manifest.md) for key types and defaults.

## Before You Start

- `fcx` and `fc-runner` installed. See [Install the CLI](install-the-cli.md).
- A compose file that builds and starts your app and its services, such as
  `compose.fc.yml`. Every manifest command is a `docker compose` call.
- A way to seed fake test users, one per role, if your app has a login.
- An app that needs no real third-party service once it is running. The
  sandbox has no route to the internet after the build.

## Steps

1. **Draft it with fcx init.** Run it at the repository root:

    ```bash
    fcx init
    ```

    ```text
    Wrote .feature-complete.yml. Check each line marked TODO, then run fcx doctor.
    ```

    `fcx init` reads your compose file, Dockerfile and package manifests,
    such as `package.json`, `pyproject.toml`, `Gemfile` and `go.mod`. It never
    runs anything. For a Next.js app with a Postgres service, the draft
    begins:

    ```yaml
    # Drafted by fcx init. Check every line marked TODO, then run fcx doctor.
    # Every command is a docker compose call: fc-runner runs no shell.
    version: 1
    app:
      build: docker compose -f compose.fc.yml build
      start: docker compose -f compose.fc.yml up -d
      health: http://app:3000/api/health # TODO: check the app answers 2xx here once it is up
      base_url: http://app:3000 # TODO: check the service name and port
    setup:
      - docker compose -f compose.fc.yml exec -T app npx prisma migrate deploy # TODO: check, and add your seed command
    ```

    It prefers `compose.fc.yml` over `compose.yml` or `docker-compose.yml`.
    It picks the first service with a build and a port as the app. A
    database, cache or cloud stand-in, such as Postgres, Redis or an S3 mock,
    is never the app. If your compose file runs only those, and the app runs
    on your machine, the draft adds `-f compose.fc.yml` to every command and
    shows the app service to put in that file. Your compose file for local
    development stays as it is.
    Services that run a task and exit, such as `tests`, `migrate` or `seed`,
    or a service under a profile, stay out of `start`. If a manifest is
    already there, `fcx init` stops; pass `--force` to replace it.

    If the repository root has no Dockerfile, `fcx init` also drafts one for
    a Rails, Go, Python or Node app, and says so:

    ```text
    Wrote Dockerfile, because the repo had none. Review it before you rely on it.
    ```

    It tries Rails first, then Go, Python and Node, and picks the package
    tool from your lockfile. The first line is a `# TODO:` comment. Review
    the whole file. The start command and the port are guesses, and the draft
    does not know your system packages. The draft pins base images by tag,
    installs packages only at build time, runs as a non-root user and listens
    on `0.0.0.0`, so it fits the [sandbox](../reference/glossary.md#sandbox)'s
    read-only filesystem. `fcx init` never overwrites a Dockerfile you have,
    and it adds the registries the draft needs to `egress.build`. The compose
    service it suggests uses `build: .` to find it.

2. **Check the app block.** These four keys are required:

    | Key | What it is |
    |---|---|
    | `app.build` | A `docker compose ... build` command. |
    | `app.start` | A `docker compose ... up` command that starts the app and its services. |
    | `app.health` | A URL polled until it answers 2xx. It defaults to waiting `180s`, set by `app.boot_timeout`, a default to tune. |
    | `app.base_url` | The app's origin. The browser and HTTP tools may reach only this origin, plus any in `app.extra_origins`. |

    The URLs use compose service names, such as `http://app:3000`, because
    the browser runs inside the sandbox's network. Use the port the app
    listens on inside its container.

    `fc-runner` runs no shell. It reads each command word by word, so `&&`,
    pipes and `$VARIABLES` are refused. Every command must name the same
    compose files, profiles and env file as `app.start`.

3. **List the hosts the build needs.** The build reaches the internet only
   through a proxy that allows the hosts under `egress.build`. Base image
   pulls count. `fcx init` lists Docker Hub's hosts and the package registry
   your project uses:

    ```yaml
    egress:
      build:
        - registry-1.docker.io
        - auth.docker.io
        - production.cloudflare.docker.com
        - production.cloudfront.docker.com
        - docker-images-prod.s3.dualstack.us-east-1.amazonaws.com
        - registry.npmjs.org
        - binaries.prisma.sh
    ```

    Download everything during the build. Once the app starts, nothing can
    reach the internet, so a start-up step that downloads fails.

4. **Seed data and log in.** `setup` commands run in order after the health
   check passes, usually migrations then a seed. Each is a `docker compose
   exec` or `run` command. `auth` names one fake test user per role:

    ```yaml
    setup:
      - docker compose -f compose.fc.yml exec -T app npx prisma migrate deploy
      - docker compose -f compose.fc.yml exec -T app npm run db:seed:fc
    auth:
      login: ui
      login_path: /login
      users:
        - role: admin
          email: admin@fc.test
          password_env: FC_ADMIN_PW
        - role: member
          email: member@fc.test
          password_env: FC_MEMBER_PW
    ```

    `password_env` names an environment variable inside the app container
    that holds the fake password, set in your compose file. The password
    never appears in the manifest or on your machine.

    `login: ui` fills in the form at `login_path`, which defaults to
    `/login`. `login: api` posts `email` and `password` as form fields to
    `login_path` instead. Either way the app must set a cookie or local
    storage that keeps the user logged in. Leave out `auth` if your app has
    no login.

    For a token, omit `password_env` and follow [Sign In](sign-in.md).
    The runner can use the app’s own test sessions or a simulated provider.

5. **Say how to run the tests.** The [test audit](../reference/glossary.md#test-audit)
   runs your suite on the change, then runs the change's new tests without
   the change. That second run is the [revert check](../reference/glossary.md#revert-check).

    ```yaml
    tests:
      command: docker compose -f compose.fc.yml run --rm --no-deps tests go test -json ./...
    ```

    Use `docker compose run` or `exec` on the same compose files. Give the
    tests their own service, so the app's container stays as it shipped.
    Print `go test -json` or JUnit XML to standard output, so the audit can
    read each test's result. The sandbox mounts `/tmp` without the right to
    run programs, so a Go test service sets `GOTMPDIR` to a tmpfs it
    declares with `exec`, such as `tmpfs: ["/gotmp:exec"]`.

    `tests.timeout` defaults to `600s`, a default to tune. Set
    `tests.revert_check: false` to skip the revert check.

6. **Name a model.** `fcx verify` needs a model provider and model name.
   Put them in the manifest so everyone on the repository uses the same
   one:

    ```yaml
    model:
      provider: anthropic
      model: claude-sonnet-5-5
    ```

    Keys and tokens never go in the manifest. They come from your
    environment. See [Connect a model](connect-a-model.md).

7. **Check the file.** `fcx config get` prints a setting and where it came
   from. Run from the repository root, it also checks the manifest against
   the schema:

    ```bash
    fcx config get app.boot_timeout
    ```

    ```text
    180s	(default)
    ```

    An invalid manifest exits 3 and lists every problem with its place in
    the file. Here `health` is misspelt:

    ```text
    fcx: .feature-complete.yml is invalid:
      at /app: missing property 'health'
      at /app: additional properties 'helth' not allowed
    ```

8. **Boot it with fcx doctor.** `fcx doctor` builds and starts the app in
   the sandbox, runs `setup`, logs in as each role and takes a photo per
   role. Fix each failure it reports until the last line reads `0 failed`.
   See [Check your setup with fcx doctor](check-your-setup-with-fcx-doctor.md).

    ```bash
    fcx doctor
    ```

9. **Commit it to your main branch.** `fcx verify` reads the manifest from
   the base branch, not from your change. So a branch that edits the
   manifest is still verified with the base branch's copy, and the run warns
   `config_changed`. Commit the manifest to `main` before you verify a
   branch. To try a manifest edit on your branch first, commit it there and
   add `--use-head-manifest`. Add `--working` too to try it before you
   commit:

    ```bash
    fcx verify --use-head-manifest
    ```

    ```text
    fcx: warning: using the manifest from your head (--use-head-manifest); CI always reads the base branch's
    ```

    Reading the base copy means a change cannot alter how it is checked.
    The [design decision](../decisions/0004-manifest-and-feature-map-from-base.md)
    explains why.

## Command Line Apps Without a Server

Leave out `app.health` and `app.base_url` and name just the command line
[surface](../reference/glossary.md#surface).

```yaml
version: 1
app:
  build: docker compose build
  start: docker compose up -d tool
surfaces:
  cli: {container: tool}
```

Keep the `tool` service running. The shell tool runs each command in a fresh
container of that service. The run skips the health check, browser and
[baseline sweep](../reference/glossary.md#baseline-sweep). A web app that also has a CLI still needs both URLs.

## Check a Background Worker

Use the command line setup above. Start the worker with the app and give
the command line service access to the same local queue and results.
Each command runs in a fresh container, so keep shared files on a named
volume in the sandbox.

Give the job a unique ID. Use a command that waits for that ID with a
time limit and prints the final result. A queue receipt only shows the
worker got a request. To check duplicate delivery, send the same ID twice
and count the effects. If the wait times out, the outcome is unknown
unless the criterion asks for that timeout.

## Configure the Redaction Count

To leave some paths out of the [redaction](../reference/glossary.md#redaction)
count, add this top-level block to `.feature-complete.yml`:

```yaml
security:
  level: baseline
  exclude_paths:
    - "/assets/*"
```

Each pattern starts with `/`. The `*` matches within one path segment.
Here `/assets/logo.svg` is excluded but `/assets/icons/logo.svg` still counts.
The [baseline sweep](../reference/glossary.md#baseline-sweep) can still
visit both paths. Evidence redaction still applies to both.

The sweep uses `baseline` by default. Both `baseline` and `standard` give the same count.
Set `level: "off"` to omit the count and its warning. The runner does
not yet run a [security probe](../reference/glossary.md#security-probe).

From the repository root, check that both values come from the manifest:

```bash
fcx config get security.level
fcx config get security.exclude_paths
```

With the count enabled, look for `probe_tool_missing` in the
[report warnings](../reference/report-format.md#warnings). The sweep checks
the first 64 KiB of each response by default. It skips responses that
end at a different URL after a redirect. Each response counts once, even
if several parts need redaction. A match alone cannot confirm a
[finding](../reference/glossary.md#finding).

## Other Settings

Each of these has a default. Set one only when you need it.

| Key | Default | What it does |
|---|---|---|
| `surfaces.ui` | `true` | A [criterion](../reference/glossary.md#criterion) may drive the app in a browser. |
| `surfaces.api` | `true` | A criterion may call the app over HTTP. |
| `surfaces.cli` | `false` | A criterion may run the app's own command line. Set `cli: {container: <service>}` to name the compose service. Each command runs in a fresh container of that service, which shares the app's network and volumes and is removed when the command exits. |
| `app.extra_origins` | `[]` | Other origins on the sandbox network the tools may reach, such as a separate API service. |
| `gate.partial` | `fail` | Whether a `partially_verified` [verdict](../reference/glossary.md#verdict) exits 1 (`fail`) or 0 (`pass`). |
| `gate.fail_on` | `high` | The lowest severity of confirmed finding that fails the run. |
| `parallelism` | `1` | Maximum criteria to run at once. See [Run criteria in parallel](#run-criteria-in-parallel). |
| `budget.max_minutes`, `budget.max_usd`, `budget.max_turns` | `25`, `5`, `40` | Limits for one run, all defaults to tune. See [Set a budget](set-a-budget.md). |
| `model.triage_model` | `model.model` | A cheaper model for sorting the change and summaries. |
| `feature_map` | `.feature-complete/feature-map.md` | Where the [Feature Map](../reference/glossary.md#feature-map) lives. See [Write a Feature Map](write-a-feature-map.md). |
| `viewports` | desktop 1280x800, mobile 390x844 | The window sizes for photos and the visual comparison. |
| `tests.mutation.mode` | `risk` | When the [mutation check](../reference/glossary.md#mutation-check) runs: `risk` runs it when lgtmaybe rated the change high or critical, `always` runs it on every change and `off` never runs it. |
| `tests.mutation.lgtmaybe_author` | `lgtmaybe[bot]` | The account whose summary carries lgtmaybe's risk level. See [Relation to lgtmaybe](../explanation/relation-to-lgtmaybe.md#lgtmaybes-risk-rating). |
| `tests.mutation.max_mutants`, `tests.mutation.timeout` | `40`, `300s` | Limits for the mutation check, both defaults to tune. See [Set a budget](set-a-budget.md). |

The schema accepts a few more keys. Keys not on this page have no effect
on a local run.

## Rules for the Compose File

The sandbox runs a hardened copy of your compose file. It keeps what it
needs to run the app and changes the rest:

- It drops `ports`, `networks`, `container_name`, `restart` and resource
  limits, and joins every service to its own internal network.
- It refuses keys that raise privilege or reach the host, such as
  `privileged`, `cap_add`, `devices`, `network_mode`, `pid` and `secrets`.
- It refuses a bind mount from outside the repository.
- Every container runs as non-root, with all Linux capabilities dropped and
  a read-only root file system.

A refused key stops the boot and names the key. Keep a separate
`compose.fc.yml` if your everyday compose file needs any of them. The
[security model](../explanation/security-model.md) explains the sandbox.

## Check It Worked

- `fcx doctor` exits 0 and its last line reads `0 failed`.
- The manifest is committed on your main branch.
- `fcx verify` on a branch prints no `manifest_invalid` or `no_manifest`
  reason.

## Related

- [Manifest reference](../reference/manifest.md)
- The [invoices sample app's manifest](https://github.com/MattJColes/feature-complete/blob/main/testdata/apps/invoices/.feature-complete.yml)
  and its [compose file](https://github.com/MattJColes/feature-complete/blob/main/testdata/apps/invoices/compose.fc.yml)
- [Connect a model](connect-a-model.md)
- [Write a Feature Map](write-a-feature-map.md)
- [Check your setup with fcx doctor](check-your-setup-with-fcx-doctor.md)

See [Not Supported Yet](../explanation/what-it-works-with.md#not-supported-yet)
and [Out of Scope](../explanation/what-it-works-with.md#out-of-scope) for workarounds.

## Require Committed Replies

Set `dependencies: {synthesise: false}` to refuse an outside call when no
[fake file](../reference/glossary.md#fake-file) matches. The default is
`true`. See [Fake Outside Calls](fake-outside-calls.md) to review the drafts.

## Run criteria in parallel

If your app can run in two separate sandboxes, add these top-level settings
to the base manifest. The runner starts one app per slot.

```yaml
parallelism: 2
dependencies:
  synthesise: false
```

Choose a whole number from 1 to 4. The upper limit is a starting point
to tune. Leave the setting out to run one criterion at a time.

Turning off model replies means you need fake files for outside calls.
If you need the model to answer those calls, keep the default settings.
With a model for replies, the runner uses one app if you leave out
`dependencies.synthesise` or set it to `true`.

The runner waits for each batch to finish before it starts the next.
All apps share the [run budget](set-a-budget.md). Calls already in flight
can take the run over the limit. Reports keep the original criterion order.
