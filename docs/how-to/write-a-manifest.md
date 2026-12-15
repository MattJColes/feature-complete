---
description: Write .feature-complete.yml so feature-complete can build, start, seed and log in to your app, then prove it boots.
---

# Write a Manifest

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This page is for a maintainer adding feature-complete to a repo.
At the end the repo has a valid [manifest](../reference/glossary.md#manifest),
`.feature-complete.yml`, on its default branch, and `fc doctor` boots the
app with it. Every key is listed in the [manifest reference](../reference/manifest.md);
this page walks through them in the order you need them.

## Before You Start

- `fc` and `fc-runner` installed. See [Install the CLI](install-the-cli.md).
- A way to start the app and its services with one command, such as a
  compose file. The app must not need a real third-party service at run
  time, because the run phase has no route out.
- A way to seed fake test users, one per role.

## Steps

1. **Say how to build and start the app.** Create `.feature-complete.yml`
   at the repo root with `version: 1` and an `app` block. Each command is a
   `docker compose` call: `build` for `app.build`, `up` for `app.start`, and
   `exec` or `run` for `setup`. There is no shell, so `&&`, pipes and
   variables are refused. Every command names the same compose files.
   `app.build` runs in the build phase. That phase may reach only the hosts
   you list under `egress.build`, and base image pulls count, so list your
   registry hosts too. Docker Hub redirects image layer downloads to more
   than one host: `production.cloudflare.docker.com`,
   `production.cloudfront.docker.com` and
   `docker-images-prod.s3.dualstack.us-east-1.amazonaws.com`, so list all
   three. If a build fails because the proxy refused a host, the build log
   names it. `app.start` runs on the [sandbox](../reference/glossary.md#sandbox)'s
   internal network. `app.health` is polled until it answers 2xx or
   `app.boot_timeout` passes. `app.base_url` is the only origin the browser
   and HTTP tools may reach. Download everything in `app.build`. A step
   that fetches from the internet at start-up or in `setup` fails, because
   the run phase has no route out. The run then ends
   `not_runnable` ([verdict](../reference/glossary.md#verdict)) with reason
   `boot_failed`, naming the step (such as `start`) and its
   [redacted](../reference/glossary.md#redaction) output.

    ```yaml
    version: 1
    app:
      build: docker compose -f compose.fc.yml build
      start: docker compose -f compose.fc.yml up -d
      health: http://app:3000/api/healthz
      base_url: http://app:3000
      boot_timeout: 180s
    egress:
      build: [registry-1.docker.io, auth.docker.io, production.cloudflare.docker.com, production.cloudfront.docker.com, docker-images-prod.s3.dualstack.us-east-1.amazonaws.com, registry.npmjs.org, binaries.prisma.sh]
    ```

2. **Seed data and test users.** `setup` commands run in order after boot,
   such as migrations and seeding. Each `auth.users` entry is one role. Its
   `password_env` names a variable inside the app container that holds a
   fake password. The value never sits in the manifest or on the host.
   A setup command that exits non-zero ends the run `not_runnable` with
   reason `boot_failed`. The reason names the command by its place in the
   list, such as `setup[1]` for the second one, and shows its redacted
   output.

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
    ```

3. **Choose what a run may do.** `surfaces` says whether a
   [criterion](../reference/glossary.md#criterion) may use the browser, the
   HTTP API or the app's own command line. `tests.command` runs the suite
   for the test audit, and `tests.revert_check` turns the
   [revert check](../reference/glossary.md#revert-check) on or off.
   `security.level` sets the [security probe](../reference/glossary.md#security-probe).
   `model` picks the provider and model; credentials never go here.
   `budget`, `triggers` and `gate` have defaults to tune.

    `tests.command` is a `docker compose run` or `exec` on the same compose
    files as `app.start`. Give the tests their own service, so the app's
    container stays as it shipped. Print `go test -json` or JUnit XML to
    standard output, so the audit can read each test's result. The sandbox
    mounts `/tmp` without exec rights, so a Go service sets `GOTMPDIR` to a
    tmpfs it declares with `exec`. The invoices test app does it this way:

    ```yaml
    tests:
      command: docker compose -f compose.fc.yml run --rm --no-deps tests go test -json ./...
    ```

    Every key is checked against the schema today, but the local MVP does
    not act on all of them yet. `security` waits for the probe in Phase 3.
    `triggers` matters only once the GitHub Action exists in Phase 2, and so
    does `evidence.store`, because a local run keeps its evidence on disk.

4. **Validate the file.** The schema allows no unknown keys, so a typo
   fails with the schema error. Settings resolve as built-in defaults, then
   your user file, then the manifest, then flags. `fc config get <key>`
   prints a value and the layer that set it. Run it from the repo root and
   it also checks `.feature-complete.yml`, so it doubles as the way to
   validate a manifest on its own:

    ```bash
    fc config get app.boot_timeout
    ```

    ```text
    180s	(manifest)
    ```

    An invalid manifest exits 3 and lists every problem with its place in
    the file. Here `health` is misspelt and `max_minutes` is a word, so
    `fc config get` prints:

    ```text
    fc: .feature-complete.yml is invalid:
      at /app: missing property 'health'
      at /app: additional properties 'helth' not allowed
      at /budget/max_minutes: got string, want integer
    ```

    The same problems end a run `not_runnable` with reason
    `manifest_invalid`. Secrets never go in config: `fc config set
    model.api_key ...` refuses the key and exits 3.

5. **Or let fc init draft it.** `fc init` reads your compose file,
   Dockerfile and package manifests (`package.json`, `pyproject.toml`,
   `Gemfile`, `go.mod`). It writes a draft with a `TODO` comment on each
   line it guessed. It never runs the app, and it will not overwrite a
   manifest without `--force`.

    ```bash
    fc init
    ```

    ```text
    Wrote .feature-complete.yml. Check each line marked TODO, then run fc doctor.
    ```

    For a FastAPI repo whose `compose.fc.yml` has `api`, `worker`, `db`,
    `redis` and a `migrate` service under a profile, the draft starts:

    ```yaml
    version: 1
    app:
      build: docker compose -f compose.fc.yml build
      start: docker compose -f compose.fc.yml up -d api worker db redis
      health: http://api:8000/health # TODO: check the app answers 2xx here once it is up
      base_url: http://api:8000 # TODO: check the service name and port
    setup:
      - docker compose -f compose.fc.yml exec -T api alembic upgrade head # TODO: check, and add your seed command
    tests:
      command: docker compose -f compose.fc.yml exec -T api pytest -q
    ```

    It picks the app's service as the first built service with a port. A
    service under a profile, or named `tests`, `migrate` or `seed`, runs a
    task and exits, so `start` leaves it out. A service named `tests` runs
    the test command. It also lists the build hosts for Docker Hub and your
    package registries under `egress.build`, and a commented `auth` block
    to fill in. With no compose file, the draft shows the `compose.fc.yml`
    to add.

6. **Check your setup.** Run `fc doctor`. It checks the manifest, the
   runner, Docker, ffmpeg and the browser image. See
   [Check your setup with fc doctor](check-your-setup-with-fc-doctor.md).
   A passing run ends:

    ```text
    fc doctor: 5 passed, 0 failed, 1 skipped
    ```

    TODO(task-20): `fc doctor` also boots the app, logs in as every role
    and takes one photo per role.

7. **Merge it to the default branch first.** In CI the manifest is always
   read from the base branch with `git show`
   ([ADR 0004](../decisions/0004-manifest-and-feature-map-from-base.md)).
   A pull request that edits it runs with the base copy and gets a
   `config_changed` warning. So the pull request that adds the first
   manifest cannot verify itself; it ends `not_runnable` with reason
   `no_manifest`. To test an edit locally before you push, read the head
   copy instead. When `CI` is set, `fc` refuses the flag and exits 3.

    ```bash
    fc verify --use-head-manifest
    ```

## Check It Worked

- `fc doctor` prints `0 failed` and exits 0. TODO(task-20): it also passes
  build, start, health, setup and login per role.
- A run on a pull request does not end `not_runnable` with reason
  `no_manifest` or `manifest_invalid`.

## Related

- [Manifest reference](../reference/manifest.md)
- Full examples for
  [Next.js with Postgres](https://github.com/MattJColes/feature-complete/blob/main/examples/manifests/nextjs-postgres.feature-complete.yml),
  [FastAPI with Postgres and Redis](https://github.com/MattJColes/feature-complete/blob/main/examples/manifests/fastapi-postgres-redis.feature-complete.yml)
  and [Rails](https://github.com/MattJColes/feature-complete/blob/main/examples/manifests/rails.feature-complete.yml)
- [Write a Feature Map](write-a-feature-map.md): the
  [Feature Map](../reference/glossary.md#feature-map) tells the agent where
  features live
- [Choose a model](choose-a-model.md)
- [Set budgets and triggers](set-budgets-and-triggers.md)
