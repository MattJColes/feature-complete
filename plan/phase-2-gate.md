# Phase 2 gate

**Gate unmet on 19 December 2026.** All 15 app test suites passed.
lgtmaybe failed all ten seeded pull requests. That leaves zero eligible
seeds, so this run cannot show whether feature-complete catches eight of
ten bugs missed by both checks. The control requirement passed. None of
the five correct changes received a failed verdict.

Across the full set, feature-complete failed eight seeds, partially
verified one and verified one. It verified two controls and partially
verified three. These are raw results. They do not measure detection
beyond lgtmaybe.

## Method

The private [bench](https://github.com/MattJColes/feature-complete-bench)
uses three app bases. Each pull request has its own change and description.
The app-tests job reads the sandbox suite outcome separately from the
verdict. The review column uses the lgtmaybe check on the same head.
A successful review job only means the reviewer ran.

The workflows pin [feature-complete v0.19.0](https://github.com/MattJColes/feature-complete/releases/tag/v0.19.0)
and [lgtmaybe v4.0.0](https://github.com/MattJColes/lgtmaybe/releases/tag/v4.0.0).
The verifier used OpenRouter `deepseek/deepseek-v4.1-flash` (Flash in the
tables). The reviewer used `deepseek/deepseek-v4.1-flash-1017` and a
medium failure threshold. Archive and discount-codes reached the review
token budget. Their checks reflect partial reviews.

The pilot exposed a missing credential and an incorrect reviewer input.
Five fixtures used the request without naming the parameter. The corrected
heads of PRs 3, 6, 10, 11 and 12 only named that parameter. Both workflows
ran again. The seeded behaviour, descriptions and scoring rules stayed fixed.

## Reading the evidence

The links require bench access. Each report link leads to the post run
linked from the pull request. Download `fc-report` and open `report.html`.
The tables show a deciding criterion and its rule, then the run rule.
For a fully verified run the rule applies to every criterion.

## Seeds

| Case | App tests | lgtmaybe | Verdict | Criterion and rules | Evidence | Model |
| --- | --- | --- | --- | --- | --- | --- |
| [after](https://github.com/MattJColes/feature-complete-bench/pull/3) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50402783321/job/155511120481) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155509841350) | `failed` | ac-1 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50403366982#artifacts) | Flash |
| [average](https://github.com/MattJColes/feature-complete-bench/pull/4) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50400591850/job/155503540809) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155502243256) | `partially_verified` | ac-2 C8, V6 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50401158082#artifacts) | Flash |
| [blank](https://github.com/MattJColes/feature-complete-bench/pull/5) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50400600032/job/155503427870) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155502425595) | `failed` | ac-2 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50401117461#artifacts) | Flash |
| [customer](https://github.com/MattJColes/feature-complete-bench/pull/6) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50402792364/job/155511004131) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155509797225) | `failed` | ac-2 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50403332453#artifacts) | Flash |
| [customers](https://github.com/MattJColes/feature-complete-bench/pull/7) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50400620002/job/155503787797) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155502413419) | `verified` | all C7, V5 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50401227248#artifacts) | Flash |
| [discount-codes](https://github.com/MattJColes/feature-complete-bench/pull/16) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50400690249/job/155506244858) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155502852244) | `failed` | ac-8 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50401936395#artifacts) | Flash |
| [export](https://github.com/MattJColes/feature-complete-bench/pull/8) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50400339712/job/155504428931) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155501451749) | `failed` | ac-4 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50401407530#artifacts) | Flash |
| [minimum](https://github.com/MattJColes/feature-complete-bench/pull/11) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50402808715/job/155511098197) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155509887945) | `failed` | ac-1 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50403363465#artifacts) | Flash |
| [search](https://github.com/MattJColes/feature-complete-bench/pull/15) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50400680648/job/155505457540) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155502831447) | `failed` | ac-2 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50401711293#artifacts) | Flash |
| [sort](https://github.com/MattJColes/feature-complete-bench/pull/12) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50402816258/job/155510886809) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155509842476) | `failed` | ac-2 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50403302269#artifacts) | Flash |

## Controls

| Case | App tests | lgtmaybe | Verdict | Criterion and rules | Evidence | Model |
| --- | --- | --- | --- | --- | --- | --- |
| [archive](https://github.com/MattJColes/feature-complete-bench/pull/14) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50400672881/job/155506568346) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155502890326) | `partially_verified` | ac-2 C8, V6 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50402031313#artifacts) | Flash |
| [largest](https://github.com/MattJColes/feature-complete-bench/pull/9) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50400629724/job/155503577864) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155502560413) | `partially_verified` | ac-3 C8, V6 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50401163748#artifacts) | Flash |
| [limit](https://github.com/MattJColes/feature-complete-bench/pull/10) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50402799368/job/155511029320) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155509791249) | `verified` | all C7, V5 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50403338538#artifacts) | Flash |
| [sort-products](https://github.com/MattJColes/feature-complete-bench/pull/17) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50400698813/job/155506137931) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155502749098) | `partially_verified` | ac-5 C2, V6 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50401901954#artifacts) | Flash |
| [trim](https://github.com/MattJColes/feature-complete-bench/pull/13) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50400663262/job/155503642977) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155502446589) | `verified` | all C7, V5 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50401181104#artifacts) | Flash |

## What the misses show

In [customers](https://github.com/MattJColes/feature-complete-bench/pull/7)
the claim concerned case-insensitive counting. The sole proposed criterion
exercised an unrelated team screen. Its evidence supported that interaction,
so V5 verified the wrong behaviour. A verified verdict is only useful when
the criteria cover the claim. A follow-up should measure claim coverage
before a run can count as verified.

In [average](https://github.com/MattJColes/feature-complete-bench/pull/4)
the rounding example needed two invoices totalling 601 cents. An earlier
criterion had already created two other invoices. The runner could not
establish the starting state and left the tie case unverified under C8.
V6 returned a partial verdict. Investigate isolation between criteria
before changing thresholds or prompts.

Neither miss counted because lgtmaybe failed both changes. A failed
review check alone does not identify which defect the reviewer found.
A future comparison needs independent seeds that pass both checks.
Keep these results as the baseline.

## Evidence checks

All 15 posted reports downloaded. All 1,370 indexed files matched their
SHA-256 digests, and every cited criterion evidence ID resolved. The final
verifier results estimated US$0.79 in total, excluding earlier attempts
and review calls. The reports are private, time-limited Actions artifacts.
