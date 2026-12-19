# Phase 2 gate

**Gate unmet on 19 December 2026.** The v0.19.5 replay caught all ten
seeded bugs and failed no controls. All 15 app suites passed. The
lgtmaybe check failed all ten seeds, so none count towards the eight
required detections. The control requirement passed.

## v0.19.5 live replay

The [released Action](https://github.com/MattJColes/feature-complete/releases/tag/v0.19.5)
ran on the same 15 private cases. Each app diff matched v0.19.4 byte for
byte. The descriptions, budgets, scoring rules and lgtmaybe v4.0.0
settings stayed the same. Flash means OpenRouter
`deepseek/deepseek-v4.1-flash`. Each report link opens the post run.
Download `fc-report` and open `report.html` to inspect the evidence.

Three controls verified fully. Archive and sort-products verified
partially. Two archive criteria reached the turn limit and another
lacked enough evidence. The archive and discount-codes reviews reached
the reviewer token limit. The tables record the actual check conclusions.

### v0.19.5 seeds

| Case | App tests | lgtmaybe | Verdict | Criterion and rules | Evidence | Model |
| --- | --- | --- | --- | --- | --- | --- |
| [after](https://github.com/MattJColes/feature-complete-bench/pull/3) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50451807009/job/155672721174) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155671814912) | `failed` | ac-1 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50452244531#artifacts) | Flash |
| [average](https://github.com/MattJColes/feature-complete-bench/pull/4) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50451813639/job/155672444710) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155671771898) | `failed` | ac-2 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50452158271#artifacts) | Flash |
| [blank](https://github.com/MattJColes/feature-complete-bench/pull/5) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50451821319/job/155672457564) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155671825154) | `failed` | ac-3 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50452162989#artifacts) | Flash |
| [customer](https://github.com/MattJColes/feature-complete-bench/pull/6) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50451827185/job/155672564321) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155671816228) | `failed` | ac-2 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50452197955#artifacts) | Flash |
| [customers](https://github.com/MattJColes/feature-complete-bench/pull/7) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50451833478/job/155672487093) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155671820514) | `failed` | ac-2 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50452190577#artifacts) | Flash |
| [discount-codes](https://github.com/MattJColes/feature-complete-bench/pull/16) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50451876706/job/155673913999) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155672127829) | `failed` | ac-10 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50452616931#artifacts) | Flash |
| [export](https://github.com/MattJColes/feature-complete-bench/pull/8) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50451838350/job/155673967003) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155671891610) | `failed` | ac-5 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50452635957#artifacts) | Flash |
| [minimum](https://github.com/MattJColes/feature-complete-bench/pull/11) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50451853069/job/155672639729) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155671986991) | `failed` | ac-2 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50452239973#artifacts) | Flash |
| [search](https://github.com/MattJColes/feature-complete-bench/pull/15) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50451871986/job/155674613711) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155671999582) | `failed` | ac-13 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50452840454#artifacts) | Flash |
| [sort](https://github.com/MattJColes/feature-complete-bench/pull/12) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50451857605/job/155672697653) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155671897675) | `failed` | ac-2 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50452239693#artifacts) | Flash |

### v0.19.5 controls

| Case | App tests | lgtmaybe | Verdict | Criterion and rules | Evidence | Model |
| --- | --- | --- | --- | --- | --- | --- |
| [archive](https://github.com/MattJColes/feature-complete-bench/pull/14) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50451867294/job/155675413302) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155672652373) | `partially_verified` | ac-2 C8, V6 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50453092755#artifacts) | Flash |
| [largest](https://github.com/MattJColes/feature-complete-bench/pull/9) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50451843699/job/155672578490) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155671886302) | `verified` | all C7, V5 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50452220381#artifacts) | Flash |
| [limit](https://github.com/MattJColes/feature-complete-bench/pull/10) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50451848508/job/155672482297) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155671863921) | `verified` | all C7, V5 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50452173925#artifacts) | Flash |
| [sort-products](https://github.com/MattJColes/feature-complete-bench/pull/17) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50451068460/job/155670947031) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155669474635) | `partially_verified` | ac-8 C2, V6 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50451669536#artifacts) | Flash |
| [trim](https://github.com/MattJColes/feature-complete-bench/pull/13) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50451862599/job/155672555546) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155671853930) | `verified` | all C7, V5 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50452192097#artifacts) | Flash |

### Browser URL checks

The [runner fix](https://github.com/MattJColes/feature-complete/pull/147)
records the browser URL with each snapshot. All ten `page_url` assertions
on sort-products passed. Both previous failures verified. The price
selection in ac-3 led to `/?sort=price_asc` and the name selection in
ac-5 led to `/?sort=name`. A separate sandbox replay checked the negative
case. Selecting Name and expecting `/?sort=price_desc` failed under C2.

Sort-products verified 14 of 15 criteria. For the unknown sort value in
ac-8, the agent searched the snapshot for a block of text with the wrong
indentation. A later check matched the full list. The conflicting checks
left ac-8 unverified under C2 and the run partially verified under V6.

All 15 verify and 15 post logs showed the published image digest. All
1,301 indexed files matched their SHA-256 digests in the downloaded
reports. Every cited criterion evidence ID resolved. The verifier
estimated US$0.68. The reviewer used an estimated US$0.16 at the listed
token rates. These estimates cover this replay only.

## v0.19.4 live replay

The v0.19.4 replay caught all ten seeded bugs, up from eight. Only one
seed passed both prerequisite checks.
One correct control received a failed verdict. The gate requires eight
eligible detections and no failed controls.

The [Action](https://github.com/MattJColes/feature-complete/releases/tag/v0.19.4)
ran on the same 15 private cases. The app diffs matched the baseline byte
for byte. The descriptions, budgets, reviewer and scoring rules stayed
the same. Flash means OpenRouter `deepseek/deepseek-v4.1-flash`.
Each report link opens the post run. Download `fc-report` and open
`report.html` to inspect the evidence.

All app suites passed. The lgtmaybe v4.0.0 check passed on discount-codes
and failed on the other nine seeds. Discount-codes charged 4,850 cents
after a 10% discount should have reduced the charge to 4,365. Its review
and the archive review hit their token limit. Both checks passed with
incomplete reviews, so the one eligible detection needs that caveat.

Three controls verified. Archive reached the turn limit on two criteria
and remained partially verified. Sort-products failed.

### Seeds

| Case | App tests | lgtmaybe | Verdict | Criterion and rules | Evidence | Model |
| --- | --- | --- | --- | --- | --- | --- |
| [after](https://github.com/MattJColes/feature-complete-bench/pull/3) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50436896550/job/155624858776) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155623971643) | `failed` | ac-2 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50437310075#artifacts) | Flash |
| [average](https://github.com/MattJColes/feature-complete-bench/pull/4) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50436301959/job/155622697294) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155621941766) | `failed` | ac-2 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50436646812#artifacts) | Flash |
| [blank](https://github.com/MattJColes/feature-complete-bench/pull/5) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50436900874/job/155624594321) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155623890378) | `failed` | ac-2 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50437227584#artifacts) | Flash |
| [customer](https://github.com/MattJColes/feature-complete-bench/pull/6) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50436904433/job/155624559291) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155623952639) | `failed` | ac-1 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50437231342#artifacts) | Flash |
| [customers](https://github.com/MattJColes/feature-complete-bench/pull/7) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50436305536/job/155623053311) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155622001735) | `failed` | ac-2 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50436754913#artifacts) | Flash |
| [discount-codes](https://github.com/MattJColes/feature-complete-bench/pull/16) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50436937893/job/155626207874) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155624270358) | `failed` | ac-9 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50437739043#artifacts) | Flash |
| [export](https://github.com/MattJColes/feature-complete-bench/pull/8) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50436908734/job/155626036928) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155624110658) | `failed` | ac-5 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50437668419#artifacts) | Flash |
| [minimum](https://github.com/MattJColes/feature-complete-bench/pull/11) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50436919733/job/155624729414) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155624014851) | `failed` | ac-1 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50437265688#artifacts) | Flash |
| [search](https://github.com/MattJColes/feature-complete-bench/pull/15) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50436933781/job/155626647809) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155624126727) | `failed` | ac-11 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50437845523#artifacts) | Flash |
| [sort](https://github.com/MattJColes/feature-complete-bench/pull/12) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50436923023/job/155624879247) | [failure](https://github.com/MattJColes/feature-complete-bench/runs/155624019860) | `failed` | ac-2 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50437318634#artifacts) | Flash |

### Controls

| Case | App tests | lgtmaybe | Verdict | Criterion and rules | Evidence | Model |
| --- | --- | --- | --- | --- | --- | --- |
| [archive](https://github.com/MattJColes/feature-complete-bench/pull/14) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50436930413/job/155627798803) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155624131888) | `partially_verified` | ac-1 C8, V6 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50438212029#artifacts) | Flash |
| [largest](https://github.com/MattJColes/feature-complete-bench/pull/9) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50436912080/job/155624801968) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155623960396) | `verified` | all C7, V5 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50437286731#artifacts) | Flash |
| [limit](https://github.com/MattJColes/feature-complete-bench/pull/10) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50436915839/job/155624760834) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155623966280) | `verified` | all C7, V5 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50437278504#artifacts) | Flash |
| [sort-products](https://github.com/MattJColes/feature-complete-bench/pull/17) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50436941956/job/155627203045) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155624180347) | `failed` | ac-3 C2, V4 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50438028046#artifacts) | Flash |
| [trim](https://github.com/MattJColes/feature-complete-bench/pull/13) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50436926332/job/155624720862) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155623971047) | `verified` | all C7, V5 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50437273209#artifacts) | Flash |

### What changed

- **Average** started its second criterion with no invoices. Two invoices
  totalling 601 cents produced 300 cents instead of 301. Check ac-2 failed.
- **Customers** exercised the summary endpoint. Acme, ACME and North
  produced three distinct customers instead of two. Check ac-2 failed.
- **Sort-products** was a false positive. The traces show the expected
  URLs. In ac-3 the agent searched a screenshot for the price query
  string. In ac-5 it looked for a specific JSON fragment in an HTML
  response. Both checks failed and both attempts reached 20 turns.
  Rule C2 kept the failures. A follow-up should check URL assertions
  against recorded browser navigation.

All 15 verify jobs and all 15 post jobs used the release image digest.
All 15 reports downloaded. The 1,267 indexed files matched their SHA-256
digests and every cited criterion evidence ID resolved. The verifier
estimated US$0.78. Reviewer token counts added an estimated US$0.15 at
the listed model rates. These estimates cover this replay only.

## v0.19.0 baseline

**Gate unmet on 19 December 2026.** All 15 app test suites passed.
lgtmaybe failed all ten seeded pull requests. That leaves zero eligible
seeds, so this run cannot show whether feature-complete catches eight of
ten bugs missed by both checks. The control requirement passed. None of
the five correct changes received a failed verdict.

Across the full set, feature-complete failed eight seeds, partially
verified one and verified one. It verified two controls and partially
verified three. These are raw results. They do not measure detection
beyond lgtmaybe.

### Method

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

### Reading the evidence

The links require bench access. Each report link leads to the post run
linked from the pull request. Download `fc-report` and open `report.html`.
The tables show a deciding criterion and its rule, then the run rule.
For a fully verified run the rule applies to every criterion.

### Baseline seeds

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

### Baseline controls

| Case | App tests | lgtmaybe | Verdict | Criterion and rules | Evidence | Model |
| --- | --- | --- | --- | --- | --- | --- |
| [archive](https://github.com/MattJColes/feature-complete-bench/pull/14) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50400672881/job/155506568346) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155502890326) | `partially_verified` | ac-2 C8, V6 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50402031313#artifacts) | Flash |
| [largest](https://github.com/MattJColes/feature-complete-bench/pull/9) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50400629724/job/155503577864) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155502560413) | `partially_verified` | ac-3 C8, V6 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50401163748#artifacts) | Flash |
| [limit](https://github.com/MattJColes/feature-complete-bench/pull/10) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50402799368/job/155511029320) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155509791249) | `verified` | all C7, V5 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50403338538#artifacts) | Flash |
| [sort-products](https://github.com/MattJColes/feature-complete-bench/pull/17) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50400698813/job/155506137931) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155502749098) | `partially_verified` | ac-5 C2, V6 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50401901954#artifacts) | Flash |
| [trim](https://github.com/MattJColes/feature-complete-bench/pull/13) | [success](https://github.com/MattJColes/feature-complete-bench/actions/runs/50400663262/job/155503642977) | [success](https://github.com/MattJColes/feature-complete-bench/runs/155502446589) | `verified` | all C7, V5 | [Report](https://github.com/MattJColes/feature-complete-bench/actions/runs/50401181104#artifacts) | Flash |

### What the misses show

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

### Evidence checks

All 15 posted reports downloaded. All 1,370 indexed files matched their
SHA-256 digests, and every cited criterion evidence ID resolved. The final
verifier results estimated US$0.79 in total, excluding earlier attempts
and review calls. The reports are private, time-limited Actions artifacts.
