# Candidate scoring registration, 26 December 2026

**HOLD. Authorised spend is US$0.** This registers inputs and decision
rules for [#289](https://github.com/MattJColes/feature-complete/issues/289).
No candidate has been scored. No pilot allowance carries over. Keep
[#290](https://github.com/MattJColes/feature-complete/issues/290) last.

## Frozen inputs

Use the [private bench revision](https://github.com/MattJColes/feature-complete-bench/tree/da4c9ed86ae1651f6e0415227f5ed59f6b98b23df6eb5816e8b19d2571af6e3c).
These SHA-256 values cover the original Git blob contents, without headers.

| File | SHA-256 |
| --- | --- |
| `team/sample.tsv` | `bbcffdc5f7780b55e0aa1e087a7138cc33c9831bcb0eb314d2969468dd80c86e` |
| `team/rebuild.sh` | `63892450d72235464ce080b379b0ccc9b2348a7966d1d330adfb8c8faebcca26` |
| `team/harness/.feature-complete.yml` | `2d35d2c54e32b7e55ca5905ff238d668e5cf5ebe1f72ae95b3c0d2a1d09abec4` |
| `team/harness/Dockerfile.fc` | `eab77eae93f0fef085b92cadb1143e0c354676e87456734189edbfcfa879c7a3` |
| `team/harness/compose.fc.yml` | `a9013c48d17c95c7ae5fa03af763312533cc5a3010bf04c8ced4d32dc9771748` |
| `.github/workflows/team.yml` | `c32bb11720c10a7bb2a335b6a0f4685473bb5fe114ad8ad9ccc0524564c6e99d` |
| `GATE.md` | `669f9d716386d53b9b2ec513347442a88f9e087b83db8aac4dbfce87d7e8f869` |

**Team, 101.** All 101 unique IT Tools heads matched the
[original registrations](phase-3-gate.md#registration) in order, including
PR number, base tip, head and title. Retain the merge base and original
head trees, the same harness on both sides and the recorded title alone.
Never replace a difficult change. Follow the [team rules](phase-3-gate.md#scoring).

**Controlled, 15.** Replay the original [screened cases](phase-2-gate.md#integration-seeds)
in order. Bench PRs 24, 25, 26, 38, 47, 48, 49, 51, 55 and 56 are the ten
eligible seeds. PRs 40 through 44 are the five controls. GitHub base and
head SHAs matched all 15 registered prefixes. The full ordered rows hash to
`faddc782b177e1657804d55aa96787ea7de3cc649b6bf394645241a39e3a2827`
(PR number, base, head as UTF-8 TSV with LF after each row). The GitHub
claim snapshot hashes to
`80edb8f8ac3bc5ae83645a3dcbdd91646e5724062d0995b059c715ac714968ae`
(UTF-8 JSON.stringify of ordered arrays of numeric PR number, title and
body, using an empty string for an absent body, no trailing newline).
Require parity with the original screening record. Recheck app tests in the sandbox
before reading verdicts. Missing eligibility evidence blocks the gate.
Keep any fresh screening separate from this fixed replay.

**Held out, eight.** Two public changes per surface from four other
repositories. GitHub supplied the following merged PR metadata. No
implementation, verdict or result informed selection. Freeze the PR title
alone as the claim. Keep these cases out of debugging, prompts and tuning.

| Surface | Source | Base tip | Head |
| --- | --- | --- | --- |
| Web | [django/django #20418](https://github.com/django/django/pull/20418) | `968f3f96373e028f1486d135e38331fcd0e3a0ca` | `07b77b1893848cffe371f1ad3173a5504b0a92d5` |
| Web | [django/django #20280](https://github.com/django/django/pull/20280) | `a89183e63844a937aacd3ddb73c4952ef869d2cc` | `e1d6e6788d2e21172130e11af81bf6b6a7ca2519` |
| API | [fastapi/fastapi #14262](https://github.com/fastapi/fastapi/pull/14262) | `425a4c5bb1d1a8e00007e82e5188fc4d30585767` | `90957d9f655c2d034254d1e1394a927163f85325` |
| API | [fastapi/fastapi #14099](https://github.com/fastapi/fastapi/pull/14099) | `861b22c40897a03d2d7e5926923d962121ed5e2e` | `092c0ee83a1c9b12d3455036a7d01a9205f31419` |
| Worker | [celery/celery #9959](https://github.com/celery/celery/pull/9959) | `2f606424c98e8eadc5bce58a90d99a1b25b7168a` | `f4865661a2290d81acf7c7c77f5d898974fd0658` |
| Worker | [celery/celery #9853](https://github.com/celery/celery/pull/9853) | `166f705adcae57a43423b0ae7286ab828b55b244` | `25f4a38a3ac3ce3c70e5e1020fe0db2a025e37a9` |
| CLI | [cli/cli #12154](https://github.com/cli/cli/pull/12154) | `8a4154cfe7b7f5ae784ca11774bc0846d5926cbc` | `e85877dd75bb3c36166735fadbb3b50240ab6c79` |
| CLI | [cli/cli #12091](https://github.com/cli/cli/pull/12091) | `560ea94fc7d63ab1f56ca47713599be5e8966fd3` | `a1fbfba9e13a578f2186aea7b8dee4283d51792a` |

The ordered rows hash to
`20e08b0da76fdb1e4fb1a203d6156884390e2533eea5e7692b9615bfe7c37adf`
(owner/repo, PR number, base, head, exact GitHub title as UTF-8 TSV with
LF after each row). A mismatch blocks execution until reconciled.
Before any model run, an independent reviewer must confirm no prior use,
freeze observable expectations and hash the sandbox fixtures. Use isolated
admin pages, response streams, a local job queue and offline CLI output.
Use synthetic records and local fakes only. No posts to upstream projects.
Record unsupported cases and missing prerequisites without substitutions.

## Run rules

Use one checksummed candidate on Linux amd64 with local Docker and serial
execution. Use Anthropic `claude-sonnet-5-5` for both roles. Keep the
historical OpenRouter workflow untouched. In a separate reviewed bench
revision change only the team manifest provider and model values on both
sides. The expected resulting manifest SHA-256 is
`eec55602f5587f1e3c44b95aea88e40bc39d07b2cdee2514e627e97d6ca2bd71`.
Verify the resolved provider and both model IDs. Keep secrets outside the
sandbox. No active probe comparison is available.

Set 15 minutes per run, 20 turns per attempt, US$0.50 per run, two minutes
per model call, 25 minutes for the verify process and 35 minutes per job.
These are initial limits, not measured costs or billing guarantees. Keep
the first completion. After all first attempts allow at most one retry
for a documented infrastructure failure without a usable completion.
Retain both attempts. Never retry an adverse or partial verdict to improve
its score. Report missing usage separately and include retries in totals.

## Blinded scoring and decision

Before unblinding, a reviewer independent of implementation records the
promise, expected effect and correct, defective or unknown label for each
case. Use anonymised IDs, the change and direct observations without the
verdict, generated criteria or prior labels. Lock this record before
comparing reports. Record disagreements, omissions, unsupported assertions
and missing proof. Leave unresolved cases unknown. A merge proves no label.

| Measure | Decision |
| --- | --- |
| Controlled detection | At least 8 of 10 seeds fail for the planted reason. Zero failed controls out of 5. Require all 15 outcomes. |
| Team false failures | At most 10% of independently correct completed changes receive `failed`. Require at least ten such correct changes. Count one per head. Only verified and failed outcomes qualify as complete. |
| Team partials | At most 20 of all 101 heads receive `partially_verified`. |
| Team adjudication | At least 81 of all 101 heads have sufficient independent evidence to judge the result against the intended behaviour. |
| False verification | Count verified defective changes over all independently confirmed defective cases, separately per cohort. Any confirmed false verification, including a criterion, blocks launch. |

Report counts and 95% Wilson intervals separately per cohort and surface.
A zero denominator is undefined. Keep interrupted, inapplicable, not
runnable, partial, skipped and unsupported work visible. Report all eight
held-out outcomes separately. Include calls, latency, usage gaps, total spend
and cost per conclusive outcome. Never pool versions or cohorts.

**Before spending**, link the candidate and image digests, private fixture
revision, original claim hashes, independent reviewer's name and signed
registration on #289. Require unpaid acceptance and explicit budget approval
covering all calls, smoke tests and retries. Enforce a provider ceiling
and reserve the maximum exposure before each attempt. Stop on missing
accounting, insufficient funds, missing sample, changed inputs, a confirmed
false verification or an unreachable threshold. Record the reason and all
unattempted cases. A replacement needs fresh scoring and affected acceptance.
