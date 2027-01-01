# Release rehearsal

[Release decision](https://github.com/MattJColes/feature-complete/issues/266) ·
[Recovery](https://github.com/MattJColes/feature-complete/issues/281) ·
[Support](https://github.com/MattJColes/feature-complete/issues/292)

## Load and recovery registration, 26 December 2026

Status: **unrun**. Freeze the candidate revision, binary and image SHA-256
digests, fixture revision, host details and Docker version before starting.
Use Linux amd64 and local Docker first. Report remote Docker over a trusted
SSH alias with a shared workspace separately. Only local serial web and
HTTP are 1.0 targets. Other combinations are preview.

1. Use the scripted replies and isolated apps in
   [invoices list and export](../tests/invoice_ui_docker_test.go) and
   [greet](../tests/cli_only_docker_test.go). Use only synthetic data.
   Require the UI invoice list and HTTP export to show the seeded customer,
   and the bad date filter to fail. Check two distinct CLI names.
   In each worker sandbox deliver job 7 twice, require one effect, then
   check the missing job 8 timeout. Use distinct markers per criterion.
2. Run two criteria per batch, one run at a time. Disable synthesis in
   both arms. Pair default serial with `parallelism: 2` using identical
   inputs, warm images and fresh run directories. Alternate which runs
   first over three pairs per workload (web/API, CLI, worker). Record all
   18 runs per host. Verify two slots actually overlap. Keep every failure.
3. Use a dedicated 8 vCPU, 16 GiB Docker host. Sample aggregate container
   CPU, memory, PIDs and network count every second. Retain peaks, elapsed
   time, call counts and per-criterion outcomes. Stop at 12 GiB aggregate
   memory, 12 added networks or 25 minutes per run. Limit attempts to 40
   turns and use fixture costs only. These are initial limits to tune,
   not measurements. No paid model calls.
4. In separate trials for both arms, interrupt before dispatch and after
   the effect but before saving its result. Restart with the original
   run key and binaries. Repeat with SSH loss on the remote host.
   Also test cancellation, an unavailable dependency, a one-minute
   deadline and a fixture cost above the configured limit. Require a
   visible reason, no new work after the stop and no blind retry of an
   interrupted unsafe call. Verify effects independently of the report.
5. Require identical ordered statuses and valid evidence in paired runs,
   no cross-criterion state and no duplicate effects. Retain the original
   evidence and verify its hashes. Within 60 seconds of exit or recovered
   teardown require zero extra run containers, networks and volumes.
   On a miss preserve redacted diagnostics, stop that arm and link a blocker.
   Report the failed denominator and any skips alongside timing ranges.

### Check the scripted fixtures before qualification

Run from a clean checkout with Docker, FFmpeg, the Playwright driver and
the test images available.

```sh
FC_REQUIRE_DOCKER=1 FC_REQUIRE_FFMPEG=1 go test -race -count=1 -v -timeout 30m ./tests \
  -run '^Test(InvoiceListAndExport|CLIWithoutWebEndpoints|WorkerReportsCompletionDuplicateAndTimeout)$'
```

Each test runs serially and then with two slots. The local model fixture
waits after the first command in one slot and before the first command in
the other. The model request deadline bounds the wait. Check the attempt
windows, ordered results and evidence ownership. The invoice test checks
that Acme appears in the browser snapshot and CSV, with a video and trace
for the same criterion. Keep the failed date filter as a negative control.
The worker test also reads the queue file to count effects.

This smoke test covers one pair per workload. It does not measure host
peaks, simulate interruption or replace the registered 18 runs.
Keep the results separate from the qualification record.

## Support and withdrawal

MattJColes owns triage, patches and rollback for the latest minor release.
Use [private reporting](../SECURITY.md) for suspected security or privacy
issues. For other faults use [GitHub issues](https://github.com/MattJColes/feature-complete/issues/new)
with platform, version, expected and actual behaviour and a minimal
synthetic example. Keep private PR text, tokens, traces and recordings out
of public reports. These are initial acknowledgement targets.

| Severity | Example | Response |
| --- | --- | --- |
| Critical | Exposure, false verification, lost evidence or mismatched release files | Pause rollout immediately. Acknowledge within 24 hours and assess withdrawal. |
| High | Broken supported install, repeated false failures or runaway spend | Pause the affected path. Acknowledge within two days. |
| Routine | Usage help or a preview limitation | Acknowledge within seven days and document the workaround. |

For a patch, reproduce the fault with a failing test. Merge a reviewed
`fix:` PR after checks pass. Inspect the release-please patch version.
Requalify the replacement on its own checksums and secure release approval
before merging the release PR. Verify provenance, paired versions, image
digest, Action alias and cask. Run clean install and report smoke checks.

To withdraw, warn users on the release and tracker and stop promotion.
Preserve immutable tags, reports and affected digests. Pin both binaries,
image, Action commit and cask to the last known good set. Check the current
alias still names the withdrawn revision before moving it. If there is no
good release in that major, suspend that alias and give explicit downgrade
instructions. Resume saved work only with its original pair. Confirm
checksums, versions and smoke results before recommending the fallback.

At launch, +24 hours and +7 days, record a dated continue, pause or rollback
decision on #292. Link public install and evidence playback checks, opt-in
reports of wrong verdicts or cost changes, unsupported configurations and
follow-up issues. Keep these checkpoints open until observed.

## Local patch and withdrawal drill, 26 December 2026

**Passed for local binaries and Git refs only.** On macOS 27.3.1 arm64,
Git 2.54.0 and Go 1.27.5, we used a disposable SHA-256 Git repository
with no configured remote. We fetched only local trusted history. The
first empty repository used SHA-1 and could not fetch the SHA-256 refs.
Matching the source object format fixed the setup.

We built both commands at each revision with the [release flags](../.goreleaser.yaml)
and a local version label. These are SHA-256 hashes of the drill binaries.

| Version and source | fcx | fc-runner |
| --- | --- | --- |
| 0.25.0 ([5c125b7](https://github.com/MattJColes/feature-complete/commit/5c125b7dda159bd250071142c57db7899bb49c7c26d456d5bbac83ec625ba4ae)) | `5bd25c6e4ccd8f750b8f5dadba13278856d2bf111d1f4f26976fb4c5f6cf911f` | `edf27fbfc60f24620d41fcee39b8bf338d74778c3d57d651445a0acf0899314c` |
| 0.25.1-drill ([9e6e9a3](https://github.com/MattJColes/feature-complete/commit/9e6e9a37ec0cab87575a8e791d7f3ae16da6b90da1d4dd75f57e78d0c3c86976)) | `453a7ff6ffe2f02b6f45a0fe71af5d27e36c35a88f44ce408f97e122804cb6ac` | `7bf1db0974ca5675dcc1d65167dbe794b14d16b24ffae3df8b72a71d45b6bdf3` |

We moved the local `v0` alias using `git update-ref` with an expected
old SHA and switched a directory symlink to install the patch pair.
A withdrawal with a stale expected SHA failed as required. With the
correct SHA, the alias and installed pair returned to 0.25.0. Both
version tags kept their original SHAs. At all three steps, `shasum -a 256 -c`
passed for both files. Both `version` commands printed the expected
version and contract 4.5.

No release was published. Candidate installation, archives, provenance,
image, hosted Action, cask and application checks remain open in
[#284](https://github.com/MattJColes/feature-complete/issues/284).

## Distribution preflight, 26 December 2026

**Passed for offline version selection only.** [#284](https://github.com/MattJColes/feature-complete/issues/284)
remains open. We copied the config, manifest and changelog at
[69ea5c7](https://github.com/MattJColes/feature-complete/commit/69ea5c784cddcbb56dda440560f85e48c974cf6d391804dfbcec70057334f870)
into a temporary directory without a Git remote. We used macOS 27.3.1
arm64, Node 24.24.0, npm 11.21.3 and cached release-please 17.13.1.
The [workflow](../.github/workflows/release-please.yml) pins an Action.
We did not execute that Action or establish its bundled library version.

Both trials used the real Go release configuration and a synthetic feature
and chore after v0.25.0. Only the chore footer changed. Each trial produced
one proposed PR, changed only the manifest and changelog in memory, and
included the feature and correct comparison link. There were zero candidate
tags before a simulated merge and one at its exact SHA afterwards.

| Footer | Proposed PR | Candidate tag | Local elapsed |
| --- | --- | --- | --- |
| None | `chore(main): release 0.26.0` | `v0.26.0` | 14.6 ms |
| `Release-As: 1.0.0` | `chore(main): release 1.0.0` | `v1.0.0` | 5.6 ms |

The on-disk manifest kept SHA-256
`7ebe9d0fd6bc0aecaeff4f7ac59535525c013d85fa9a6927f4b5dd79a55f3bd7`.
The proposed 1.0.0 manifest had SHA-256
`2ae8018fa540b531f79940118826b9846a44a8e9db05eab71caa9923fdd04c56`.
The proposed changelog had SHA-256
`06764743b4dd875e60f2b5b308ebdf0a296c0ec4b257b8c718996cba5b248f25`
and includes the run date. These hashes identify synthetic text only.
No release PR, tag, image or package was created.

<details>
<summary>Repeat the offline check</summary>

Start at the repository root with the same packages cached. Use a new
temporary directory. Save the JavaScript below as `drill.cjs` there.
The in-memory GitHub source has no write methods. Keep the synthetic
footer out of real commits. Merging a real release PR starts publication.

```bash
work=$(mktemp -d)
git archive 69ea5c784cddcbb56dda440560f85e48c974cf6d391804dfbcec70057334f870 \
  release-please-config.json .release-please-manifest.json CHANGELOG.md | tar -x -C "$work"
cd "$work" || exit 1
env -i PATH="$PATH" HOME="$PWD" npm --offline --cache="$HOME/.npm" install \
  --ignore-scripts --no-fund --no-audit --no-save --no-package-lock release-please@17.13.1
shasum -a 256 release-please-config.json .release-please-manifest.json CHANGELOG.md
env -i PATH="$PATH" HOME="$PWD" TZ=UTC node --permission --allow-fs-read=. drill.cjs
shasum -a 256 release-please-config.json .release-please-manifest.json CHANGELOG.md
```

```js
const assert = require('node:assert/strict')
const {readFileSync} = require('node:fs')
const {createHash} = require('node:crypto')
const {Manifest} = require('release-please')
const read = path => readFileSync(path, 'utf8')
const digest = text => createHash('sha256').update(text).digest('hex')

async function trial(footer, want) {
  const start = performance.now()
  let merged
  const source = {
    repository: {owner: 'MattJColes', repo: 'feature-complete'},
    getFileJson: async path => JSON.parse(read(path)),
    async *releaseIterator() {
      yield {tagName: 'v0.25.0', sha: 'a'.repeat(40)}
    },
    async *mergeCommitIterator() {
      yield {sha: 'c'.repeat(40), files: [], message: 'chore: prepare stable release' + footer}
      yield {sha: 'b'.repeat(40), files: ['main.go'], message: 'feat: synthetic feature'}
      const message = 'chore(main): release 0.25.0'
      yield {sha: 'a'.repeat(40), message, files: ['CHANGELOG.md'],
        pullRequest: {number: 1, title: message, body: '', labels: []}}
    },
    async *pullRequestIterator() {
      if (merged) yield merged
    }
  }
  const manifest = await Manifest.fromManifest(source, 'main')
  const proposals = await manifest.buildPullRequests()
  assert.equal(proposals.length, 1)
  const [pr] = proposals
  const files = Object.fromEntries(pr.updates.map(u => [u.path, u.updater.updateContent(read(u.path))]))
  const path = '.release-please-manifest.json'
  assert.deepEqual(Object.keys(files).sort(), [path, 'CHANGELOG.md'])
  assert.equal(JSON.parse(files[path])['.'], want)
  assert.ok(files['CHANGELOG.md'].includes('compare/v0.25.0...v' + want))
  assert.ok(files['CHANGELOG.md'].includes('synthetic feature'))
  assert.equal((await manifest.buildReleases()).length, 0)
  merged = {number: 2, title: pr.title.toString(), body: pr.body.toString(),
    headBranchName: pr.headRefName, baseBranchName: 'main', labels: pr.labels,
    sha: 'd'.repeat(40), files: Object.keys(files)}
  const candidates = await manifest.buildReleases()
  assert.equal(candidates.length, 1)
  assert.equal(candidates[0].tag.toString(), 'v' + want)
  assert.equal(candidates[0].sha, merged.sha)
  console.log(merged.title, candidates[0].tag.toString(), digest(files[path]),
    digest(files['CHANGELOG.md']), (performance.now() - start).toFixed(1), 'ms')
}

trial('', '0.26.0').then(() => trial('\n\nRelease-As: 1.0.0', '1.0.0'))
```

</details>

Ten [workflow tests](../tests/test_release_workflows.py) and both Go
[configuration tests](../tests/release_test.go) for binary targets and
image/cask settings passed. They exercise local fixtures only.

### Candidate install and rollback still to run

Wait for [#271](https://github.com/MattJColes/feature-complete/issues/271)
and one checksummed candidate. Record the host, revision, SHA-256,
start and end times, commands, redacted logs and every skip on #284.
Keep Linux amd64 and preview macOS or arm64 results separate.
Use staged artifacts before approval. If the publish workflow alone
can supply a proof, mark it blocked and check it after authorised
publication. Do not merge a release PR to run this trial.

1. Keep the signed provenance, checksums and both versions of each archive.
   Record the image index and platform digests, Action commit, tap commit
   and cask file before switching. Check the browser and mutation tool
   pins. Save v0.25.0 config, reports and run directories unchanged.
2. In clean hosts, verify archive hashes with `shasum -a 256 -c checksums.txt`
   against the full downloaded set and verify archive and image attestations
   against the release workflow. Check both version commands, then run
   init, doctor and verify on an isolated fixture. Repeat via Homebrew on
   macOS. Upgrade the old install with the saved config, run in fresh
   directories and require clear rejection of incompatible artifacts.
3. Stop new jobs. Restore the prior checksummed binary pair together and
   pin the prior image by digest. Restore every Action step to the recorded
   v0.25.0 commit. [action.sh](../action.sh) reads the bundled manifest
   and uses a version tag, so verify the resolved digest independently.
   Stop if it differs. Never redirect the v1 alias to a v0 release.
4. On the test Mac restore the saved cask at its original tap commit in
   an isolated local tap. If the saved tap is named local/rollback, run
   `HOMEBREW_NO_AUTO_UPDATE=1 brew reinstall --cask local/rollback/feature-complete`.
   Check both commands resolve to the restored install. Repeat the smoke
   checks, open the old reports and resume only with the original pair.
   Keep the candidate's runs separate. Use the
   [withdrawal procedure](#support-and-withdrawal) for a published fault.
