---
description: Run the read-only verification job on GitHub Actions and keep its evidence separate from private runner state.
---

# Verify Pull Requests in GitHub Actions

Run `fcx github verify` in a Linux `pull_request` job with Docker and a
[manifest](../reference/glossary.md#manifest) on the base branch.
Use a trusted release of `fcx` and `fc-runner`. Never build the tools from
the pull request.

## Use the Composite Action

Copy [verify.yml](https://github.com/MattJColes/feature-complete/blob/main/examples/github/verify.yml)
and [post.yml](https://github.com/MattJColes/feature-complete/blob/main/examples/github/post.yml)
into `.github/workflows/` as `fc-verify.yml` and `fc-post.yml`.
Keep the workflow names. The post job looks up the verify job by name.

Use `MattJColes/feature-complete@v0` on a Linux runner with Docker.
For production, replace `v0` with the full commit ID of a published
release. The Action reads its own version and runs the matching image.
It mounts the workspace at the same path and gives only the verify job
access to the Docker socket.

| Input | Job | Value |
| --- | --- | --- |
| `command` | All | `verify`, `post` or [`comment`](verify-fork-pull-requests.md) |
| `base-path` | Verify | Merge base checkout, default `base` |
| `head-path` | Verify | Head checkout, default `head` |
| `output` | Verify | New result directory, default `fc-out` |
| `input` | Post | Download directory, default `fc-in` |
| `run-id` | Post | `github.event.workflow_run.id` or `github.run_id` for dispatch |
| `head-sha` | Post | `github.event.workflow_run.head_sha` or `github.sha` for dispatch |

Set the model in the base manifest. Pass its key to the verify step
only. For a keyless model, grant that job `id-token: write` and limit
the cloud role to the intended repository and workflow. Set these
variables for your provider.

- For Bedrock, set `AWS_ROLE_ARN` and `AWS_REGION`.
- For Vertex, set `GCP_WIF_PROVIDER`, `GOOGLE_CLOUD_PROJECT` and
  `GOOGLE_CLOUD_LOCATION`. Set `GCP_SERVICE_ACCOUNT` to impersonate one.
- For Azure, set `AZURE_TENANT_ID`, `AZURE_CLIENT_ID` and
  `AZURE_OPENAI_ENDPOINT`.

The host exchanges the job identity for a temporary token file.
Keep [evidence store](../reference/glossary.md#evidence-store) credentials in the
post job. The Action passes neither those credentials nor the GitHub
token to the sandbox.

## Prepare Two Checkouts

Give the job read access to contents and pull requests. Pass its
`GITHUB_TOKEN` to the host. Keep the token out of both checkouts by setting
`persist-credentials: false` on each checkout step.

1. Read the merge base from GitHub's compare API using the event's base
   and head commit IDs. Check out `merge_base_commit.sha` into `base`.
2. Check out the exact pull request head into `head`. Leave submodules
   and hooks off.
3. Run the command from the parent directory:

```sh
fcx github verify --base-path base --head-path head --output fc-out
```

GitHub supplies `GITHUB_EVENT_PATH`, `GITHUB_EVENT_NAME` and
`GITHUB_REPOSITORY`. The command checks both commit IDs. If the base
branch has advanced, its tip may differ from the merge base.

## Choose When to Run

The default trigger is the `verify` label. Set `triggers.labels` or
`triggers.paths` in the base manifest to change that. Path patterns such
as `src/**` include nested files. With no match, the command exits zero
and writes nothing.

The base manifest and [Feature Map](../reference/glossary.md#feature-map) control the run. Edits to either in
the head produce a `config_changed` warning. Keep model credentials out
of fork jobs. A fork pull request produces `no_model_credentials`.

## Try the Check Before You Require It

Keep the `feature-complete` check optional during the trial. To allow
incomplete runs, set this in the base manifest:

```yaml
gate:
  partial: pass
```

A partial run exits 0 and posts a neutral check. It leaves at least one
[criterion](../reference/glossary.md#criterion) unverified. Open the
[report](read-a-report.md) and review each gap. A failed criterion still
fails the job. A tool error still exits 3. Keep the post job running on
failures so reviewers can tell the difference.

To block partial runs, change the base manifest back to the default:

```yaml
gate:
  partial: fail
```

Try a new pull request after the change lands. A partial run now exits 1
and posts a failure. Check the [other outcomes](../reference/exit-codes.md#github-checks)
too. Before requiring `feature-complete`, confirm every pull request that
needs it triggers verification and receives a check. A skipped trigger
leaves no check. Only an administrator should make the check required
after the team agrees.

To roll back, make the check optional first. Restore `partial: pass` on the
base branch and test a fresh change. Keep the earlier reports for comparison.

## Keep the Result

Use a new output directory. Upload only `fc-out/` as `fc-result`, including
when the [exit code](../reference/exit-codes.md) is 1 or 2. It contains
`run-result.json`, the Markdown and HTML reports and `evidence/`.
The job keeps logs, checkouts and private runner state out of that folder.
This command posts nothing to the pull request.

## Post From the Default Branch

For a pull request event, run post on `workflow_run` after verification.
For a writer dispatch, the default branch calls `fc-post.yml` as a separate
job after verify, even when the verdict fails. A token dispatch can finish
without a follow-up event. The post job checks the current run name through
GitHub against the approved pull request number and head commit.
Keep both workflow files on the same release.
Give it read access to actions and contents and write access to checks,
issues and pull requests. Never check out the pull request in this job.
Download `fc-result` from the event's run ID into `fc-in`.

Pass the event's run ID and head commit through environment variables.
Set `GITHUB_TOKEN` to the job token, then run:

```sh
fcx github post --input fc-in --run-id "$VERIFY_RUN_ID" --head-sha "$VERIFY_HEAD_SHA"
```

The host looks up the pull request and reads the merge base manifest
through GitHub. It checks the evidence and computes the result again.
Upload `fc-report/` as `fc-report` so reviewers can open the fresh report.

A skipped job with no artifact needs no post. A failed job without an
artifact gets a notice and a check that asks for action. A change to
the verify workflow or a local action also blocks the [verdict](../reference/glossary.md#verdict).

## Re-run a Verify Job

Choose **Re-run failed jobs** in Actions. The verify job restores the
last save for the same workflow run, pull request and head commit.
It saves `.fc-verify/.fc/state/` and `.fc-verify/evidence/` together
on each attempt. Only the verify job uses the cache. Keep it out of
the artifact.

Before the runner starts, `fcx` checks a digest of the run inputs.
If the title or description changed, or the digest is missing or invalid,
the retry stops and keeps the old files. Start a new workflow run to
check the current change. A new run starts fresh even at the same commit.

Set the verify step timeout below the job timeout. That gives the save
step time to run after a crash or timeout. If the runner disappears,
the next attempt uses the last save or starts from scratch. A new head
commit starts a new run. Look for `resumed` in the summary.

## Choose the Posting Account

The Action defaults to `post-identity: github-token`. Comments come
from `github-actions[bot]`. Keep that setting for 1.0. Private repositories
keep media in the workflow artifact. The GitHub App and private attachments
are deferred. The identity service has only run in local tests.

The optional `github-app` mode needs an installation of the
`feature-complete` App and a hosted identity service. Give only the
post job `id-token: write` for this exchange. Set `post-identity` to
`github-app` on the post step. A refused exchange stops the job.
It never switches accounts to post a comment.

The service checks that the job runs `fc-post.yml` on the default
branch after a workflow completes. It requests a token for that
repository alone. The token can read contents and write issues, pull
requests and checks. The App private key stays on the service.

Run the local checks with `go test ./services/github-app-identity`.
They use generated keys and a local GitHub fixture. See the
[open questions](../decisions/open-questions.md) for the remaining
installation and attachment checks.
