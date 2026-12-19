# Phase 3 team gate

## Registration

Status: **gate open**. These rules and the ten heads below are fixed before
running the verifier. This is a pilot on one public team app. It cannot
estimate the error rate across repositories.

Use the original changes to [IT Tools](https://github.com/CorentinTh/it-tools).
Select merged changes with browser-visible behaviour, excluding sponsor,
repository maintenance and documentation work. Cover favourites, navigation,
language support, editing and conversion. Run locally or in private CI. Do
not post to the project. Use the merge base of the recorded revisions and
the original head tree with the same sandbox harness on both sides.

| PR | Base tip | Head | Behaviour |
| --- | --- | --- | --- |
| [#1369](https://github.com/CorentinTh/it-tools/pull/1369) | `ae1363937bf365a0cd4ce6031971908c4b31f55f` | `ef0d2fe1f2060dde8bbf900308be385a72be2b3b` | fix(icons/branding) swap twitter to X |
| [#1368](https://github.com/CorentinTh/it-tools/pull/1368) | `c7b80fbc78e2f8487ea317724b46e2d74ed5129f` | `f6589c27f90ce48e592da35e3b9897e8e3186555` | fix(FavoriteButton) fix favorite button funtionality on tool page |
| [#1363](https://github.com/CorentinTh/it-tools/pull/1363) | `f8366664177674c6e6ceaf4c88d9840b2517073a` | `3aa7f62b56e47b73736f904bb964590358895fe5` | feat(html-wysiwyg-editor) h3 fix |
| [#1360](https://github.com/CorentinTh/it-tools/pull/1360) | `ea8c4ed077bdefec47a5f425bc01cc10e2b9bc7d` | `291c1393ea282dc602f8cb2ade6fee8d9cc524e7` | feat(favorites) drag-and-drop favorites section |
| [#1359](https://github.com/CorentinTh/it-tools/pull/1359) | `5732483fc24a6e6818839060bdf3cc7d9d324b9f` | `fd02c35ec394c867353ce9ba488fedd6c5dcccd7` | fix(yaml-to-json): allow merge key to be parsed |
| [#1337](https://github.com/CorentinTh/it-tools/pull/1337) | `f962c416a33e1481fd7d1f4eca927bbf5810cde7` | `e7bdb88810d79b1cd1fa341648ff543347da1ee6` | Added Norwegian language support |
| [#1243](https://github.com/CorentinTh/it-tools/pull/1243) | `f1a5489e2194aed7619db8f95472987dad49aa0d` | `7e6f283222bf7a171e2d8d7a5d3a242ca8d4a825` | feat(new-tool): add email normalizer |
| [#1231](https://github.com/CorentinTh/it-tools/pull/1231) | `e1b4f9aafe6370e48262b6e0eacf629210b709c1` | `489b3a6eebce87448c22fda163a907348a86324d` | feat(new tool): JSON <> XML |
| [#1213](https://github.com/CorentinTh/it-tools/pull/1213) | `76a19d218da1599a528a71d97baaa1aef29f8ed5` | `685c768df871bd7ac9b4c167634103321455aea9` | Add button to refresh text lorem-ipsum |
| [#1202](https://github.com/CorentinTh/it-tools/pull/1202) | `76a19d218da1599a528a71d97baaa1aef29f8ed5` | `44d7fa523e41e2b70ccb54182be2221b4473bbd2` | fix: store favorites regardless of languages |

## Scoring

Set a pilot target of at most one false failure per ten correct changes.
Require all ten heads to be adjudicated with evidence and at least ten
correct, completed cases. A smaller denominator leaves this gate open.
This target is a starting point, not a measured rate.

Review the intended behaviour against each actual implementation and
browser evidence independently of the verdict. A merge alone does not
establish correctness. Count a failed verdict on a correct change as one
false failure, however many findings it contains. Record unsupported
findings separately, even on a passing verdict. Divide false failures by
all completed, correct changes. Keep real defects out of that denominator.

Record partial, not runnable, inapplicable, missing proof and infrastructure
failures separately. Keep the first completed result for each head. Only
retry an infrastructure failure and retain the original outcome as well.
Do not replace hard cases, change thresholds or count fixture runs.

## Results

**Gate open.** Four failed verdicts and six partial verdicts. No case
finished with proof of all its intended behaviour. There are **zero**
fully adjudicated correct, completed changes, so the false failure rate
is **undefined**. Do not report 0%, or treat four failures out of ten
as a false failure rate.

The [private harness](https://github.com/MattJColes/feature-complete-bench/pull/59)
used release 0.19.5 and OpenRouter `deepseek/deepseek-v4.1-flash`.
It rebuilt the two trees with an identical build and manifest, using the
original PR title as the change description. It did not post upstream.
The default build had no Feature Map. This measures local verification
on team changes, not GitLab delivery or a released Phase 3 binary.

Each run link needs bench access. Open its `team-proof` artifact for
`run-result.json` and `evidence/evidence.json`. The harness retains
artifacts for 30 days. All 767 indexed files matched their SHA-256 sums.
The ten reports record 695 model calls and an estimated US$1.8242.
The first XML attempt stopped without usage data. Its cost is unknown.
The run limits of 15 minutes, US$0.50 estimated spend and 20 turns
were starting values, not measured ceilings.

| Change | Run | Verdict | Verified / total | Review of the evidence |
| --- | --- | --- | --- | --- |
| #1369 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50473332605) | failed | 1/6 | ac-2 checked the wrong link. The follow banner defaults to hidden. ev-0026 shows the navigation label without the hyphen, as specified for navigation. The spend limit left two criteria untouched. |
| #1368 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50474917378) | failed | 0/4 | ac-2 searched the compiled JavaScript in ev-0024 for a literal string. This cannot show whether following a saved tool opens its page. |
| #1363 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50474918592) | partially_verified | 0/4 | The editor attempts ran out of turns or time. No decisive heading check. |
| #1360 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50474919760) | partially_verified | 0/7 | The time limit left three criteria untouched. The earlier attempts did not prove the drag and drop behaviour. |
| #1359 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50476356874) | partially_verified | 1/5 | Four disputed checks on displayed JSON or error text. Only the alias copy passed. |
| #1337 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50476434277) | partially_verified | 0/4 | The time limit left two checks untouched. Neither of the first two established the language change. |
| #1243 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50476428212) | partially_verified | 6/7 | The normalisation examples passed. The empty input check reached its turn limit. |
| #1231 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50478176907) | failed | 5/8 | Mixed. ev-0062 shows the expected attribute values with escaped quotes. ev-0085 and the ac-7 final photo show empty output but no expected error for malformed XML. |
| #1213 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50478053097) | partially_verified | 2/3 | Refresh worked. The run did not establish whether the settings were preserved. |
| #1202 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50477396711) | failed | 1/6 | ac-1 and ac-2 searched the compiled JavaScript in ev-0006, ev-0007, ev-0026 and ev-0027. That cannot establish favourites persistence across languages or migration of old values. |

The [first XML run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50477224310)
ended with `sandbox_unavailable`. The table uses the single infrastructure
retry on the same head. No completed result was replaced.

### Adjudication

Of 54 criteria, 16 verified, six failed and 32 remained unverified.
The unverified group includes 20 inconclusive attempts, five disputed
checks and seven unattempted checks. Five of the six failed criteria
used evidence that did not support the failure. The sixth, the missing
XML validation message, has visible support. A bad assertion does not
prove that the entire change is correct. Track the 49 accessibility
observations from the sweep separately. Their presence does not establish
that these changes introduced them.

Keep the gate open. The next investigation should distinguish checks on
app behaviour from searches of bundled source, verify the intended control
is visible, and compare displayed values without mistaking snapshot
escaping for user-visible characters. Keep the raw outcomes above.
