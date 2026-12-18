---
description: Separate GitHub jobs, limit access and require gVisor when a writer opts in a fork.
---

# Harden Runners for Public Repos

Use a fresh Linux runner for each verify job. The example uses GitHub's
hosted x86-64 Ubuntu runner. Keep the runner away from private networks
and shared workspaces. Discard it after the job.

## Check the Runtime

For a fork opt-in the default branch workflow downloads a pinned gVisor
archive, checks its SHA-512 hash and registers `runsc` with Docker.
Check the runtime list on your runner image:

```sh
docker info --format '{{json .Runtimes}}'
```

If `runsc` is absent, verification stops before the model starts.
The sandbox checks again at boot. Keep the version and digest together
when updating the example.

## Limit Access

- Give the verify job read access to contents and pull requests.
  Keep the model credential in the Action step only.
- Use a separate cache for each event type, pull request and head.
  Never restore verify state in the post job.
- Keep the Docker socket out of the app. Never run install, build or
  test commands from the pull request on the host.
- Use the default branch for comment and post jobs. Give neither job
  a checkout of the head. Keep write tokens away from the verify job.

Read [the fork safety decision](../decisions/0003-fork-safety-inverts-lgtmaybe.md)
before changing the workflow triggers.
