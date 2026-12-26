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
   [invoices export](../tests/verify_docker_test.go) and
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
