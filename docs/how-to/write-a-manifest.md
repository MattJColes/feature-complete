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
   at the repo root with `version: 1` and an `app` block. `app.build` runs
   in the build phase. That phase may reach only the hosts you list under
   `egress.build`. `app.start` runs on the [sandbox](../reference/glossary.md#sandbox)'s
   internal network. `app.health` is polled until it answers 2xx or
   `app.boot_timeout` passes. `app.base_url` is the only origin the browser
   and HTTP tools may reach. TODO(task-6): how a build that downloads at
   start-up fails, and what the error names.

    ```yaml
    version: 1
    app:
      build: docker compose -f compose.fc.yml build
      start: docker compose -f compose.fc.yml up -d
      health: http://app:3000/api/healthz
      base_url: http://app:3000
      boot_timeout: 180s
    egress:
      build: [registry.npmjs.org, binaries.prisma.sh]
    ```

2. **Seed data and test users.** `setup` commands run in order after boot,
   such as migrations and seeding. Each `auth.users` entry is one role. Its
   `password_env` names a variable inside the app container that holds a
   fake password. The value never sits in the manifest or on the host.
   TODO(task-6): how a failed setup command is reported.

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
   `budget`, `triggers` and `gate` have defaults to tune. TODO(task-6): note
   which of these keys the MVP reads.

4. **Validate the file.** The schema allows no unknown keys, so a typo
   fails with the schema error. Settings resolve as built-in defaults, then
   your user file, then the manifest, then flags. `fc config get <key>`
   prints a value and the layer that set it. TODO(task-6): the command that
   validates a manifest on its own, and a sample schema error.

5. **Or let fc init draft it.** `fc init` reads your compose files,
   Dockerfile, package manifests and CI config. It writes a draft with
   `TODO` comments where it guessed. It never runs the app, and it will not
   overwrite a manifest without `--force`. TODO(task-21): sample `fc init`
   output for a compose-based repo.

6. **Prove it boots.** Run `fc doctor`. It boots the app, logs in as every
   role and takes one photo per role. See
   [Check your setup with fc doctor](check-your-setup-with-fc-doctor.md).
   TODO(task-21): what a passing run prints.

7. **Merge it to the default branch first.** In CI the manifest is always
   read from the base branch with `git show`
   ([ADR 0004](../decisions/0004-manifest-and-feature-map-from-base.md)).
   A pull request that edits it runs with the base copy and gets a
   `config_changed` warning. So the pull request that adds the first
   manifest cannot verify itself. Locally, ADR 0004 plans
   `fc verify --use-head-manifest` to test an edit before you push; CI
   refuses that flag. TODO(task-6): add the flag to the CLI reference and
   show its use.

## Check It Worked

- `fc doctor` passes every phase: build, start, health, setup and login per
  role.
- A run on a pull request does not end `not_runnable` with reason
  `no_manifest` or `manifest_invalid`.
- TODO(task-21): the `fc doctor` summary line to look for.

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
