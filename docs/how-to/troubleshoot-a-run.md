---
description: Fix the problems you are most likely to hit with fcx verify, from Docker and fc-runner setup to not_runnable reasons, failed boots, a base build that will not boot, blocked build hosts, interrupted runs and leftover containers.
---

# Troubleshoot a Run

**Goal.** `fcx verify` did not give you a useful result. This page lists
the problems people hit most, what each one looks like, and the fix. Find
the message you saw, then follow its fix.

## Before You Start

- `fcx` and `fc-runner` built and on your `PATH`. See
  [Install the CLI](install-the-cli.md).
- The run folder, if the run got that far. `fcx verify` prints its path on
  the last line, such as `Report: .fc/runs/<run id>/report.html`. Its
  `runner.log` holds `fc-runner`'s full log, and is the first place to look.

## Start With fcx doctor

Run `fcx doctor` in your repository first. It checks your manifest,
`fc-runner`, Docker, ffmpeg and the browser image. Then it boots your app
in the [sandbox](../reference/glossary.md#sandbox) and logs in as each
test user. It calls no model, so it needs no key and costs nothing. Each
failed check prints its fix:

```text
fail  container runtime  failed to connect to the docker API at unix:///var/run/docker.sock; check if the path is correct and if the daemon is running: dial unix /var/run/docker.sock: connect: no such file or directory
      fix: start Docker
```

`fcx doctor --no-boot` checks the tools only. See
[Check your setup with fcx doctor](check-your-setup-with-fcx-doctor.md).

## The Same Result Comes Back After a Fix

You fixed the problem and ran `fcx verify` again, but it shows the old
result:

```text
fcx: reusing the finished run in .fc/runs/b2ffb04db1f5-e3b0c44298fc1c14; delete that folder to run again
```

A run belongs to your head commit, plus your uncommitted edits with
`--working`. fcx does not run the same commit twice once a run has ended
`verified`, `partially_verified`, `failed` or `not_applicable`. To run it
again anyway, delete the folder it names, then run again:

```bash
rm -rf .fc/runs/b2ffb04db1f5-e3b0c44298fc1c14
fcx verify
```

A new commit gets a new folder, so you do not need to delete anything
after you commit a code fix. A run against another base, such as with
`--base`, runs again by itself. So does a run with another model, from
`--model` or `fcx config set`, a run with another budget, and a run that
switches `--use-head-manifest` on or off. fcx names what changed:

```text
fcx: the last run in .fc/runs/b2ffb04db1f5-e3b0c44298fc1c14 used model anthropic/claude-sonnet-5-5, not anthropic/claude-opus-5-5; running it again
```

A run that ended `not_runnable` is never reused. Its cause, such as a
missing key or Docker being stopped, is usually fixed without a new
commit. Fix it and run `fcx verify` again. fcx says it is starting
afresh:

```text
fcx: the last run in .fc/runs/b2ffb04db1f5-e3b0c44298fc1c14 was not_runnable (sandbox_unavailable); running it again
```

## fc verify Prints Nothing

The command is `fcx`, not `fc`. bash and zsh have an `fc` builtin, for
editing shell history, that runs before anything on your `PATH`. So
`fc verify` prints nothing and exits 0.

## Docker Is Not Running

`fcx doctor` fails its `container runtime` check with `fix: start Docker`.
In a run, the boot stage fails and the run ends `not_runnable` with reason
`sandbox_unavailable`. The progress line starts `fcx: boot failed` and
names the cause, such as `sandbox unavailable: docker is not reachable`.

Start Docker Desktop or the Docker daemon, and check that `docker version`
shows a `Server` section. fcx passes `DOCKER_HOST` and `DOCKER_CONTEXT` on
to `fc-runner`, so a non-default Docker works the same way. The sandbox
needs Linux containers.

On a Mac, fcx checks Docker itself before it starts `fc-runner` in the
release image. The run ends the same way, and its detail reads `Docker is
not running, or fcx cannot reach it`. See
[Run on a Mac](run-on-a-mac.md#troubleshooting), which also covers an image
that cannot be pulled and a repository outside `/Users`.

## fc-runner Is Not Found

```text
fcx: fc-runner failed without a result: fc-runner not found next to fcx or on PATH: exec: "fc-runner": executable file not found in $PATH
fcx: its log is in /home/you/app/.fc/runs/b2ffb04db1f5-e3b0c44298fc1c14/runner.log
feature-complete: not_runnable (0 of 0 criteria verified)
Reason: sandbox unavailable.
```

`fcx criteria` says the same in one line and also exits 2:

```text
fcx: the change cannot run (sandbox_unavailable), so it has no criteria: fc-runner not found next to fcx or on PATH: exec: "fc-runner": executable file not found in $PATH
```

fcx looks for `fc-runner` in the folder `fcx` is in, then on your `PATH`.
Both come in the same release archive, so install them together, as in
[Install the CLI](install-the-cli.md). If you built `fcx` from source, build
`fc-runner` next to it from the same checkout:

```bash
CGO_ENABLED=0 go build -o "$(dirname "$(command -v fcx)")/fc-runner" ./cmd/fc-runner
```

Then check both report the same version with `fcx version` and
`fc-runner version`.

## The Model Key Is Missing or Wrong

A missing key ends the run `not_runnable` before it does any work:

```text
fcx: intent skipped (no model credentials)
...
feature-complete: not_runnable (0 of 0 criteria verified)
Reason: no model credentials.
```

`runner.log` says which variable it wanted:

```text
fc-runner: anthropic needs an API key: set ANTHROPIC_API_KEY
```

Check these in order:

1. **A model is named.** If neither the manifest nor your config names one,
   fcx says `fcx: no model named: set model.provider and model.model in .feature-complete.yml or with fcx config set`.
2. **The key is exported** in the shell you run `fcx` from, under the name
   the log gives.
3. **The key matches the provider.** fcx passes `fc-runner` only the
   variables of the provider the run uses. With `provider: anthropic`, an
   `OPENAI_API_KEY` never reaches the runner.

A key that is set but wrong, or has expired, fails at the first model call.
The run still ends `not_runnable` with reason `no_model_credentials`, and the
progress line for that stage names the cause, such as
`anthropic rejected the credential (HTTP 401): check ANTHROPIC_API_KEY`.
Then fcx prints `fc-runner failed without a result`, and the run ends
`not_runnable` with reason `sandbox_unavailable`.

In each case, fix the key and run again. See
[Connect a model](connect-a-model.md) for each provider's variables.

## Every not_runnable Reason

A `not_runnable` run exits 2, and its `Reason:` line names one of these.

| Reason | What happened | Fix |
|---|---|---|
| `no_manifest` | Your base branch has no `.feature-complete.yml`. fcx says `no .feature-complete.yml on the base branch` | Commit a [manifest](../reference/glossary.md#manifest) to the base branch, or add `--use-head-manifest` to use your branch's. See [Write a manifest](write-a-manifest.md) |
| `manifest_invalid` | The manifest breaks its schema. fcx lists each problem, such as `at /app: missing properties 'start', 'health', 'base_url'` | Fix each field named. `fcx doctor` checks the manifest in your working tree |
| `no_model_credentials` | No model is named, or its key is missing or rejected | See [The Model Key Is Missing or Wrong](#the-model-key-is-missing-or-wrong) |
| `sandbox_unavailable` | Docker is not reachable, the browser would not start, or `fc-runner` stopped without writing a result | Read the lines above the verdict and `runner.log`. See [Docker Is Not Running](#docker-is-not-running), [fc-runner Is Not Found](#fc-runner-is-not-found) and [A Run Was Interrupted](#a-run-was-interrupted) |
| `boot_failed` | A step that builds or starts your app failed | See [The App Did Not Boot](#the-app-did-not-boot) |
| `no_criteria_attempted` | The run tried no [criterion](../reference/glossary.md#criterion). Usually the budget ran out first | See [Set a budget](set-a-budget.md) |

`fcx` reads the manifest from your base branch, so a fix on your own
branch is not used until it reaches the base. `--use-head-manifest` reads
your head commit's copy instead, to try the fix first. Add `--working` to
try it before you commit.

A `not_applicable` run is not a problem. Its reason, `docs_only`,
`config_only`, `infra_only` or `library_internal`, says the change has
nothing to run. It exits 0.

## The App Did Not Boot

The run ends `not_runnable` with reason `boot_failed`. The progress line
names the step that failed and its exit code:

```text
fcx: boot failed (boot step build failed with exit code 1)
```

The steps run in this order, and each one comes from your manifest:

| Step | What it runs |
|---|---|
| `build` | `app.build` |
| `start` | `app.start` |
| `health` | A request to `app.health` until it answers 2xx, for up to `app.boot_timeout` (default `180s`) |
| `setup[0]`, `setup[1]`, ... | Each `setup` command, in order |

To read the failure, open `runner.log`. Each step starts with a line such
as `fc-sandbox: build: docker compose ...`, followed by everything the step
printed. The last lines before the next `fc-sandbox:` line usually say what
broke.

A failed `health` step ends with a line such as
`health check http://app:8080/health did not answer 2xx within 3m0s`.
Check the app's own log lines above it, and raise `app.boot_timeout` if
the app is only slow.

Some failures happen before a step runs, so they have no exit code. The
message names the manifest field to fix, such as:

- `app.base_url host "web" is not a service in the compose model`
- `service app has a build section, so the manifest needs app.build`

Fix the step, then try the boot alone with `fcx doctor`. It runs the same
steps without a model, so each try is free. It also names the step that
failed and suggests a fix.

## The Base Build Did Not Boot

The run carries on, and the result has a `base_photos_missing` warning,
such as:

```text
The base build did not boot, so 4 of 4 visual comparisons with base were skipped: boot base: boot step health failed: health check http://app:8080/health did not answer 2xx within 3m0s; last: 502 Bad Gateway.
```

The [baseline sweep](../reference/glossary.md#baseline-sweep) boots your
base branch to compare photos and to check each 5xx. Without base, it
skips those checks and keeps what it found on your change. A 5xx stays a
confirmed `high` finding, so it can still fail the run, even if base gives
it too. When no page could be compared, the report leaves out the visual
changes count. The same warning names one page when only that page failed
on base.

Base boots with the manifest from the base branch. So the fix is on the
base branch, or in a setting your change needs that base does not have
yet. To see the failure, run `fcx doctor` on a checkout of the base branch.
Once base boots, run again.

## A Package Host Is Blocked During the Build

The build can reach only the hosts listed in the manifest's
`egress.build`, through a proxy. Anything else is refused, and the build
step fails. `runner.log` shows each refusal:

```text
fc-proxy: refused CONNECT registry.npmjs.org:443: refused: registry.npmjs.org is not in egress.build
```

`fcx doctor` names the refused hosts in its fix for the `build` step. Add
each host to `egress.build`:

```yaml
egress:
  build:
    [registry-1.docker.io, auth.docker.io, production.cloudflare.docker.com,
     production.cloudfront.docker.com, docker-images-prod.s3.dualstack.us-east-1.amazonaws.com,
     registry.npmjs.org]
```

Base image pulls go through the proxy too, so list Docker Hub's hosts, as
above, when your Dockerfile starts `FROM` an image on Docker Hub. Some
rules to know:

- Each entry is an exact host name. Wildcards are not allowed.
- Only ports 80 and 443 are allowed.
- A host that resolves to a private or loopback address is refused, even
  when listed.
- After the build, the app has no network at all. An app that calls an
  outside API while it runs needs that call stubbed in the sandbox.

If your machine reaches registries through a mirror, set
`FC_REGISTRY_MIRRORS` to a comma-separated list of mirror hosts before you
run `fcx`. Set `FC_REGISTRY_CA` to the path of the mirror's CA bundle if it
needs one. Each mirror's host is added to the allowlist for you.

## Videos Are Not Recorded

`fc-runner` needs ffmpeg on its `PATH` to turn browser recordings into
video. Without it, the run still goes on. Each `ui` attempt keeps its
photos, Playwright trace and request log (HAR), but has no MP4 or preview.
`runner.log` says:

```text
fc-runner: ffmpeg is not installed: exec: "ffmpeg": executable file not found in $PATH; ui attempts will record no MP4 video or preview
```

The result has an `evidence_dropped` warning that names the criteria with
no video. The verdict is still honest: a photo and a trace are enough
evidence for a `ui` criterion. See [Verdict rules](../reference/verdict-rules.md).

To get videos back, install ffmpeg with your package manager, such as
`brew install ffmpeg` or `sudo apt-get install ffmpeg`, and run again.
`fcx doctor` reports ffmpeg as failed while it is missing.

## Evidence Was Left Out

The run prints a `warning evidence_dropped` or `warning redaction_failed`
line, and the result carries the same warning. Neither one changes the
[verdict](../reference/glossary.md#verdict) by itself, but the file it names
counts for nothing. A criterion that needed it can end `unverified`, and a
finding that cited it is unconfirmed.

**`evidence_dropped`** names each file that was over its
[size cap](../reference/report-format.md#size-caps), with its size and the
cap. The run carried on without it. Common causes:

- A test suite that prints a lot, such as verbose logging in every test.
  Quieten the tests command in your manifest, or have it write a JUnit or
  `go test -json` report, which is kept on its own.
- A shell command that prints a whole table or file. Narrow what the
  command prints.
- A long ui attempt whose video or trace is over 50 MB. Split the
  criterion into smaller ones.

**`redaction_failed`** names each item that could not be scanned for
secrets, such as a log that is not UTF-8 text. Its file was removed so a
secret cannot leak. Make the command print UTF-8 text, then run again.

## The Browser Does Not Start

The run ends `sandbox_unavailable`, and the `boot failed` progress line
says `install the browser driver`, `start the browser` or
`connect to the browser`. Check two things:

- **The browser image could be pulled.** A run pulls the pinned image the
  first time, which needs network access to `mcr.microsoft.com`. `fcx
  doctor` warns `not pulled yet` when it is not on your machine, and its fix
  is the exact `docker pull` command. Run that command to see the pull's own
  error. Docker keeps an image a run pulled in its build cache, and
  `fcx doctor` looks there too.
- **The Playwright driver could download.** The first run downloads
  Playwright's driver into your user cache folder. On a machine with no
  internet access, install the driver yourself and set
  `PLAYWRIGHT_DRIVER_PATH` to its folder.

## fcx Exits With Code 3

Exit code 3 means `fcx` itself failed or was used wrongly. It never comes
with a [verdict](../reference/glossary.md#verdict), and the line starting
`fcx:` says what went wrong. Common ones:

| Message | Fix |
|---|---|
| `--format "xml" is not one of human, json, markdown, agent` | Use one of the listed formats |
| `not a git repository (run fcx from inside one)` | Run `fcx verify` inside your repository |
| `base ref "nope" not found; check the name, or run git fetch and name the remote branch, such as --base origin/main` | Fetch, then pass `--base` with a branch that exists |
| `fc-runner stdout line 3 is not a valid event` or `run-result.json is invalid` | `fcx` and `fc-runner` disagree. Rebuild both from the same commit |
| `the run was interrupted before fc-runner wrote a result; run fcx verify again to resume it` | You pressed Ctrl-C. Run `fcx verify` again. See [A Run Was Interrupted](#a-run-was-interrupted) |
| `fc-runner crashed before it wrote a result (exit status 2); its progress is saved, so run fcx verify again to resume it` | Run `fcx verify` again. See [A Run Was Interrupted](#a-run-was-interrupted) |

A code 3 is worth retrying once. If it repeats, read `runner.log` in the
run folder. See [Exit codes](../reference/exit-codes.md).

## A Run Was Interrupted

**One Ctrl-C** stops the run cleanly. `fcx` asks `fc-runner` to stop,
and the runner removes its sandbox before it exits. The runner waits up to
90 seconds for the removal, and `fcx` waits up to two minutes for the
runner. Both are defaults to tune. If the removal takes longer, the runner
exits anyway and says how many sandboxes were still closing. The run has no
verdict, so `fcx` writes no result and exits 3:

```text
fcx: the run was interrupted before fc-runner wrote a result; run fcx verify again to resume it
```

**A second Ctrl-C** quits `fcx` at once. It does not wait for the
sandbox to be removed, so containers may be left behind. The next section
says what happens to them.

After either one, or after a crash or a killed process, run
`fcx verify` again. The run picks up where it stopped, and says so:

```text
fcx: resumed after a crash (recovery 1)
```

The line reads the same after a Ctrl-C. On resume:

- Stages and model calls that finished are not repeated, and their spend
  still counts toward the budget.
- The app boots again, because a sandbox does not survive a crash.
- A stage that was cut off, such as the sweep or the test audit, runs
  again from its start. It replaces the files it left before the crash.
- An attempt that was cut off is not continued. The criterion gets a new
  attempt, with its own evidence folder, such as `a2`.

If `fc-runner` itself crashes while `fcx` waits, from a panic or a kill
such as the out-of-memory killer's, its progress is saved too. `fcx`
writes no result and exits 3:

```text
fcx: fc-runner crashed before it wrote a result (exit status 2); its progress is saved, so run fcx verify again to resume it. Its log is in .fc/runs/b2ffb04db1f5-e3b0c44298fc1c14/runner.log
```

Run `fcx verify` again and the run resumes. Its progress says so:

```text
fcx: resumed after a crash (recovery 1)
```

In GitHub Actions, open the verify step log. If it names the recovery
limit, check the first crash before trying again. Fix the cause and push
a new commit to start with a fresh cache.

A run that crashes, then crashes again on each of 5 restarts, ends
`not_runnable` with reason `sandbox_unavailable`. Each Ctrl-C counts as a
restart too. `fcx` prints `fc-runner failed without a result`, then the
end of the runner's log. Its last line, also in `runner.log`, names the
limit. It starts:

```text
fc-runner: the run crashed too often to finish: it passed its recovery limit of 5 recoveries, a default to tune
```

That run is not reused, so the next `fcx verify` starts it again from
scratch.

`fcx` also prints `fc-runner failed without a result`, and ends the run
`not_runnable` with reason `sandbox_unavailable`, when `fc-runner` fails
before its run begins or reports a failure of its own. Read `runner.log`
for why.

## Sandbox Containers Are Left Behind

A run that is killed, rather than stopped, cannot remove its sandbox.
Every sandbox is a Docker Compose project named `fc-` and a random ID,
such as `fc-3f9a1c2e`. Its containers, networks, volumes and images
carry its labels. `runner.log` names each sandbox a run boots, in a line
such as `fc-runner: booting sandbox fc-3f9a1c2e`.

You do not have to remove them yourself. Each time a run boots, it first
removes the sandboxes that earlier runs left behind:

- A sandbox whose run is no longer running goes at once. Each sandbox
  records which process made it. On Linux, the next run on the same
  machine checks whether that process still runs.
- Any other sandbox goes once it outlives its maximum age: twice the
  `budget.max_minutes` of the run that made it, so 50 minutes by default,
  and never less than 30 minutes. Both numbers are defaults to tune.

A sandbox whose run may still be going is left alone. That covers a run
in another container that shares the Docker daemon. Every run on a Mac is
one, since `fc-runner` runs in the release image there. Those wait for
their maximum age.

To see what is left, list the sandbox networks. Every sandbox has one,
named after its project:

```bash
docker network ls --filter label=dev.feature-complete.sandbox --format '{{.Label "dev.feature-complete.sandbox"}}  {{.Name}}'
docker ps -a --filter name=fc- --format '{{.Names}}  {{.Status}}'
```

To remove one now, remove its containers, then its networks, by the names
listed:

```bash
docker rm -f fc-3f9a1c2e-app-1 fc-3f9a1c2e-browser
docker network rm fc-3f9a1c2e-run
```

In container mode, the default on a Mac, `fc-runner` runs in a container
named `fc-runner-` and a random ID. It removes itself when `fc-runner`
exits. One that outlived a killed `fcx` still runs, and you can stop it:

```bash
docker ps --filter label=dev.feature-complete.runner --format '{{.Names}}  {{.Status}}'
docker stop fc-runner-0a1b2c3d4e5f
```

## Outside Calls

For `dependency_refused`, open the network evidence for that host. Check
the path and request fields against the [fake file](fake-outside-calls.md).
For a handshake failure check which CA bundle the client uses.

## Related

- [Check your setup with fcx doctor](check-your-setup-with-fcx-doctor.md)
- [Read a report](read-a-report.md)
- [Set a budget](set-a-budget.md)
- [Write a manifest](write-a-manifest.md)
- [Connect a model](connect-a-model.md)
- [Exit codes](../reference/exit-codes.md)
- [How a run works](../explanation/how-a-run-works.md)

See [Not Supported Yet](../explanation/what-it-works-with.md#not-supported-yet)
and [Out of Scope](../explanation/what-it-works-with.md#out-of-scope) for workarounds.
