---
description: Run feature-complete safely on a public repo, with fork pull requests kept out by default and opted in only on gVisor or a throwaway VM.
---

# Harden Runners for Public Repos

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal.** This page is for a maintainer of a public repo, where anyone can
open a pull request from a fork. feature-complete runs that pull request's
code on purpose. At the end fork pull requests are skipped by default. A
maintainer can opt one in, and that run happens only on a runner with gVisor
or a fresh VM. You can also check the
[sandbox](../reference/glossary.md#sandbox) hardening on your own machine.

## Before You Start

- feature-complete set up in CI. See
  [Use as a GitHub Action](use-as-github-action.md) or
  [Verify on GitLab](verify-on-gitlab.md).
- Admin rights on the runners the verify job uses.

## Steps

1. **Know the default for forks.** GitHub gives a fork's `pull_request` run
   no secrets and no OIDC token. A model call needs one or the other, so the
   run ends `not_runnable` with reason `no_model_credentials`
   ([open question 1](../decisions/open-questions.md)). On GitLab, a fork's
   merge request runs in the fork with the fork's variables, so the same
   default applies. Leave it that way unless you need fork runs.

2. **Know what the sandbox already does.** Every sandbox container runs as
   a non-root user with every capability dropped and `no-new-privileges`. It
   has a read-only root filesystem and memory, CPU and PID limits. The build
   phase reaches only the hosts in `egress.build`. The run phase is on an
   internal network with no route out
   ([ADR 0005](../decisions/0005-sandbox-has-no-secrets-and-closed-egress.md)).
   The limits are defaults to tune: 4 GB, 2 CPUs and 512 PIDs.

3. **Check the hardening locally.** Run a verification on your own machine.
   While it runs, list the sandbox containers. Their compose project names
   start with `fc-`:

    ```bash
    docker ps --filter label=com.docker.compose.project --format '{{.Names}}'
    ```

    Inspect the app container, putting its name in place of `fc-1a2b3c4d-app-1`:

    ```bash
    docker inspect --format '{{.Config.User}} {{.HostConfig.CapDrop}} {{.HostConfig.ReadonlyRootfs}} {{.HostConfig.SecurityOpt}} {{.HostConfig.Memory}} {{.HostConfig.NanoCpus}} {{.HostConfig.PidsLimit}}' fc-1a2b3c4d-app-1
    ```

    With the default limits, it prints a non-root user, `[ALL]`, `true`,
    `[no-new-privileges:true]`, `4294967296` (4 GB), `2000000000` (2 CPUs)
    and `512`. Then check the run network has no way out. It is named after
    the project, with `-run` on the end:

    ```bash
    docker network inspect --format '{{.Internal}}' fc-1a2b3c4d-run
    ```

    ```bash
    docker run --rm --network fc-1a2b3c4d-run busybox wget -T 5 -O /dev/null http://example.com
    ```

    The first prints `true`. The second fails with `bad address`, because
    nothing on that network can resolve or reach an outside host.

4. **Install gVisor on the runner.** When `runsc` is installed, `fc-runner`
   uses it as the container runtime. gVisor puts a user-space kernel between
   the app and the host. Follow the
   [gVisor Docker guide](https://gvisor.dev/docs/user_guide/quick_start/docker/).
   TODO(phase-2): how to label or select a runner that has `runsc`.

5. **Or use a fresh VM per job.** An ephemeral VM runner that is thrown away
   after each job also meets the requirement. A hosted runner pool is not
   part of v1 ([open question 6](../decisions/open-questions.md)).

6. **Opt a fork in with /fc verify.** A maintainer with write access
   comments `/fc verify` on the fork's pull request. That dispatches a
   `workflow_dispatch` run with a read-only token and a model credential,
   but no code host token. It runs with `sandbox.runtime: runsc`. On a
   runner without `runsc` or a fresh VM, it ends `not_runnable` and names the
   requirement ([ADR 0003](../decisions/0003-fork-safety-inverts-lgtmaybe.md)).
   Only new comments count, never edited ones, and the write check fails
   closed. TODO(phase-2): the dispatch workflow file to add.

7. **Limit the model credential.** The verify job holds at most a model
   credential. Prefer a short-lived keyless credential, such as
   [Bedrock with OIDC](verify-with-bedrock-oidc.md). If you use an API key,
   give it a spend limit.

## Check It Worked

- A fork pull request ends `not_runnable`, reason `no_model_credentials`,
  without a maintainer's comment.
- `/fc verify` from a user without write access starts nothing, and `fcx`
  replies that the command needs write access.
- An opted-in fork run on a runner without `runsc` ends `not_runnable`.
- TODO(phase-2): where the report shows that gVisor was used.

## Related

- [Security model](../explanation/security-model.md)
- [ADR 0005: The sandbox has no secrets and closed egress](../decisions/0005-sandbox-has-no-secrets-and-closed-egress.md)
- [Set budgets and triggers](set-budgets-and-triggers.md)
- [Data and privacy](../explanation/data-and-privacy.md)
