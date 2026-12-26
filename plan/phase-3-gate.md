# Phase 3 team gate

## Task 75 reporting snapshot

**Gate open after 101 heads.** On v0.23.0, ten correct changes had
complete evidence. Two failed (20%). The sample now meets the
[minimum count](#scoring) but exceeds the 10% false failure limit.

| Without an active probe | Registered heads | Correct and complete | False failures | Observed rate |
| --- | ---: | ---: | ---: | ---: |
| [v0.20.1 combined](#combined-results-on-v0201) | 75 | 7 | 0 | 0/7 (0%) |
| [v0.23.0 first 75](#registration-for-the-v0230-extension) | 75 | 8 | 1 | 1/8 (12.5%) |
| [v0.23.0 first extension](#second-registration-for-v0230) | 85 | 9 | 1 | 1/9 (11.1%) |
| [v0.23.0 second extension](#third-registration-for-v0230) | 95 | 9 | 1 | 1/9 (11.1%) |
| [v0.23.0 combined](#combined-results-on-v0230) | 101 | 10 | 2 | 2/10 (20%) |

Each v0.23.0 row includes the earlier heads. Only #604 and #476 joined
the denominator after the first 75. The [two false failures](#false-failures)
were #713 and #476. The [per-head table](#per-head-evidence) lists the
outcomes in registration order. Keep the releases separate because both
used the same first 75 heads.

The [v0.24.3 follow-up](#targeted-reassessment-on-v0243) returned two
partial verdicts. Neither change qualified for a new rate.

**With an active probe:** no scored run is recorded. The runner only
[counts redaction matches](../docs/how-to/write-a-manifest.md#configure-the-redaction-count)
during the sweep. The false failure rate, the change in rate, findings on
correct changes and per-check skip reasons are all unavailable. A missing
report cannot establish zero findings or zero skipped checks.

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

## Additional registration for v0.20.1

Keep all ten original cases and their v0.20.1 results. Add the next
30 merged changes with browser-visible behaviour, by descending PR number
below #1202. The skipped changes are issue templates (#1078, #1077, #1048,
#1046), generated imports (#1047) and a README edit (#762). Keep language
changes, including locale files, even if the UI proves hard to drive.

Run the full extension in order, subject to the Phase 3 US$25 cap.
Use the same private harness, title, release, model and limits as the
v0.20.1 run. Retain all attempts. Retry only an infrastructure failure
once. Keep the gate open if the sample is incomplete. Apply the original
scoring rules to the combined sample, including the ten completed correct
changes minimum and the maximum false failure rate of one in ten.

| PR | Base tip | Head | Behaviour |
| --- | --- | --- | --- |
| [#1181](https://github.com/CorentinTh/it-tools/pull/1181) | `b430baef4099a6004c66ad798f3a5a3455122fb6` | `df8d369f3b84ffeb640674d5de7e611ee7ae7798` | fix(Emoji picker): fix lags |
| [#1095](https://github.com/CorentinTh/it-tools/pull/1095) | `e876d0360812eab1255e414102a44d65f7c1bfaf` | `50d780339cadc383576a8a505458a110658dda6d` | fix(JWT Parser): UI overflow on small screen |
| [#1038](https://github.com/CorentinTh/it-tools/pull/1038) | `221ddfa75c5731d7a5dc1f0b03663ba4fd9e7965` | `b7eb0f9095477bf6caf45f2fdeeebbf3eda4423b` | feat(i18n): German translation |
| [#1036](https://github.com/CorentinTh/it-tools/pull/1036) | `cb5b462e119d4231b5c07b4ef0ca24ec84ceee8b` | `5aebfb81dea90d44e06d2edc2947ef7c4711db4f` | fix(language): English language cleanup |
| [#1030](https://github.com/CorentinTh/it-tools/pull/1030) | `87984e2081de4e436adac552f520c02e07e371ab` | `886d76feffa53b18dbc53427be7e9bd24af65d05` | feat(new tool): Regex Tester (and Cheatsheet) |
| [#1024](https://github.com/CorentinTh/it-tools/pull/1024) | `9eac9cb2a9d23619b0d3c044f1bc1385aab427e4` | `934e98c79e0d18509f6557e405b0caa96c5014bd` | fix: typo in validation of url-encoder.vue |
| [#987](https://github.com/CorentinTh/it-tools/pull/987) | `d3b32cc14ee127f2a996c5ab0957e20ddc36dd5e` | `b70f3cbfd7ef7af1fb52b7e1ce180f8d15bd04e6` | fix(bcrypt tool): allow salt rounds up to 100 |
| [#916](https://github.com/CorentinTh/it-tools/pull/916) | `318fb6efb99fb916aee0418b7767a05a382b6275` | `c76caae4e91449d597c0335cddc9db61708a5828` | feat(new tool): Markdown to HTML |
| [#911](https://github.com/CorentinTh/it-tools/pull/911) | `fe349ad69b6a14e0f4b56bef12a6d800c7e6fa1f` | `1427cdb84e7d02041afca2316e0091c3a7cbf6a9` | feat(new tool): Outlook Safelink Decoder |
| [#905](https://github.com/CorentinTh/it-tools/pull/905) | `2852c30e1f9e5b0f1c4ce2c6f4bf039dda68f96a` | `a25bd8f4b0f20c351d52f1703ba204ae392709d0` | Base64 Enhancements (converter and file converter) |
| [#886](https://github.com/CorentinTh/it-tools/pull/886) | `a07806cd15fdbd24c88afaf618a2d0c16d66bb3f` | `7a74c8569c779784dbb82c57d210f1ce70e944da` | feat(new tool): ascii art generator |
| [#882](https://github.com/CorentinTh/it-tools/pull/882) | `10e56b35bb1bb96549be6ea2ad120525ed373e01` | `f5d58082eeefbb3a171d098b29599ddf974441e1` | refactor(home): lightened tool cards |
| [#881](https://github.com/CorentinTh/it-tools/pull/881) | `dc0461595f1c3de0c475424a9f6e1a72fe4f11aa` | `f7c5f5bc1ddbf206ee41a113c5c7a99df73ad457` | refactor(home): removed n-grid to prevent layout shift |
| [#880](https://github.com/CorentinTh/it-tools/pull/880) | `079aa2164c3836fce38ddeab7e79c2d51e0595b3` | `edea6c6acdc46030c4662b9689363eb63df7f5d3` | feat(i18n): get locales on build |
| [#876](https://github.com/CorentinTh/it-tools/pull/876) | `7f5fa001473bca4c2a7cf7952c7586546e9da9a8` | `3cf305ca737fe641ab89df1fbdd57f3c526ebfa3` | Vietnamese translation |
| [#874](https://github.com/CorentinTh/it-tools/pull/874) | `7f5fa001473bca4c2a7cf7952c7586546e9da9a8` | `d8f5aadfdfeee1b8e526c7d8aebdb70837ca47a0` | update zh.yml translate information |
| [#872](https://github.com/CorentinTh/it-tools/pull/872) | `7f5fa001473bca4c2a7cf7952c7586546e9da9a8` | `6749d817b1820310c5b8cff428ea4c0b40b9a991` | fix(integer base converter): support bigint |
| [#863](https://github.com/CorentinTh/it-tools/pull/863) | `1334bff30a8ce3fbd269438de774b5569dbee6ef` | `ae8b0eb44e73e6c29827471c387b04271f3da571` | feat(i18n): added missing locale files in tools |
| [#861](https://github.com/CorentinTh/it-tools/pull/861) | `85b50bb8f0effc7de7f3050ee51b6e1d3b5acbf5` | `c42eb71e2074657eba3bbcf8ec242d03ec1edfc6` | refactor(i18n): added locales per tool |
| [#859](https://github.com/CorentinTh/it-tools/pull/859) | `85b50bb8f0effc7de7f3050ee51b6e1d3b5acbf5` | `f8e5ac8ea313f88eeabffa030cc2d2366dd76781` | feat(i18n): added vietnamese translation |
| [#858](https://github.com/CorentinTh/it-tools/pull/858) | `670f735501b5830ad31af52ef7cdaa17e9e51bab` | `e4861497be4a24aacaa44cc321abbd4a7e76dc55` | feat(new-tool): Implement Unicode Conversion Utilities |
| [#854](https://github.com/CorentinTh/it-tools/pull/854) | `693f362e154fa700496b9c7da8619640f39b5a59` | `7aa309bdc9ceaa6fd58b64026ac5f95ee1be2748` | spanish |
| [#827](https://github.com/CorentinTh/it-tools/pull/827) | `670f735501b5830ad31af52ef7cdaa17e9e51bab` | `2faa9cf59ad05a14526bd6cceecbf66a46907683` | Create uk.yml |
| [#813](https://github.com/CorentinTh/it-tools/pull/813) | `693f362e154fa700496b9c7da8619640f39b5a59` | `1453cc3f7be435babf52ed0108aad551b578d47d` | Add Portuguese translation |
| [#799](https://github.com/CorentinTh/it-tools/pull/799) | `80e46c92922c1a886be08f4747b6c9f791a625e8` | `c1656e3edd21cadd1e29f83cb2577d9f6e52bf30` | fix jwt claim array support |
| [#787](https://github.com/CorentinTh/it-tools/pull/787) | `2852c30e1f9e5b0f1c4ce2c6f4bf039dda68f96a` | `2f14ab58fd774ae4677b165324f33d774c79dced` | fix(format-transformer): set overflow for output area width |
| [#782](https://github.com/CorentinTh/it-tools/pull/782) | `7a70dbbe0cd2b6a0aa06708368fb3e1d1359a49e` | `eea958f274d95d548228df3bb375501136855bd1` | fix: stop camera recorder |
| [#779](https://github.com/CorentinTh/it-tools/pull/779) | `80e46c92922c1a886be08f4747b6c9f791a625e8` | `47abf472353af99a39532af86cfbc3696211d732` | tool: yaml format |
| [#757](https://github.com/CorentinTh/it-tools/pull/757) | `a1037cf8f12ce75a66033ced508774436faa3835` | `743e19493f4a88d01205ce724c0f785ccc21debe` | feat(i18n): improve chinese i18n |
| [#756](https://github.com/CorentinTh/it-tools/pull/756) | `0fe9a2032982ce4de5b0b6570cbcff91b1514a49` | `e233f940bdc64b8299d6f0d4758ea1a993f553cf` | feat(i18n): add tooltip and favoriteButton i18n |

## Second registration for v0.20.1

The first extension yielded two fully verified changes. Keep all 40
results and add the next 15 eligible changes below #756. Skip only Docker
release work (#741, #722 and #716). Keep the same release, inputs, model,
private harness, scoring and retry rules. Count every qualifying result
across all 55 heads. Stop before a batch if its projected spend would
exceed the original US$25 cap. Reserve US$0.60 per missing usage record
and per planned attempt, allowing for the last model turn to cross the
US$0.50 estimate. This is a planning allowance, not a billing guarantee.

| PR | Base tip | Head | Behaviour |
| --- | --- | --- | --- |
| [#753](https://github.com/CorentinTh/it-tools/pull/753) | `38586caab78c3ae18fefe04886ee1195feb2b236` | `57758bcb0fb80fac6172b0312485c29e2d2379af` | refactor(about, i18n): improved i18n dx with markdown |
| [#752](https://github.com/CorentinTh/it-tools/pull/752) | `38586caab78c3ae18fefe04886ee1195feb2b236` | `b1ecbfc14b196eaff1c41cb5279f6bf83ed1eaa8` | refactor(token, i18n): complete fr translation |
| [#751](https://github.com/CorentinTh/it-tools/pull/751) | `043e4f0a08fa9e1966b9733c58f33ca93d45da50` | `06dabe71fef1af7b383253001b97776406e9bc2f` | refactor(uuid generator): uuid version picker |
| [#750](https://github.com/CorentinTh/it-tools/pull/750) | `ca43a25569d514e11a89b2ce2943c8918835b073` | `b82787a47074479d67ce8d89101a48d00b773af1` | fix(base64-file-converter): fix downloading of index.html content without data preambula |
| [#748](https://github.com/CorentinTh/it-tools/pull/748) | `16ffe6b5c9da1c18aa252314169813c646d4367f` | `498c04df32f4b512f5983a1bfed8419822a0708d` | refactor(case converter): no split on lowercase, uppercase and mocking case |
| [#747](https://github.com/CorentinTh/it-tools/pull/747) | `16ffe6b5c9da1c18aa252314169813c646d4367f` | `eeac40d139bae68323d72f82e1fcb5f7fb390dc4` | refactor(ui): replaced legacy n-upload with c-file-upload |
| [#746](https://github.com/CorentinTh/it-tools/pull/746) | `478192065e6a251579a08089235ad1f26e0cc9c9` | `6603930f7f195fbe7f5341dcdf3ae23ced05c180` | refactor(token): added password in token generator keywords |
| [#745](https://github.com/CorentinTh/it-tools/pull/745) | `205e360400d588a5f9ddc9595fca29db68a07bf6` | `36b06d328a2404c78324a2f5a37f0c5126611052` | feat(new tool): pdf signature checker |
| [#737](https://github.com/CorentinTh/it-tools/pull/737) | `093ff311fd7c765d2a26ff754a465618f1ac6741` | `d592b235d02dfb120be40b1e9dc8d8cab76b5d19` | Corrected example for ETA calculation. |
| [#729](https://github.com/CorentinTh/it-tools/pull/729) | `fe1de8c5c97ba819faf5fc753b36e53785f62d81` | `d1f6ce2e6486ad1a46ad8229a3c4d4fb46414d9c` | feat(new tool): numeronym generator |
| [#721](https://github.com/CorentinTh/it-tools/pull/721) | `b2614990e3ebf25da47e1ffe99fda967dc1fdbd2` | `5a6025f03a7faf4d21575b496939b059358b6009` | refactor(bcrypt): fix input label align |
| [#718](https://github.com/CorentinTh/it-tools/pull/718) | `b2614990e3ebf25da47e1ffe99fda967dc1fdbd2` | `06d72fe32a3d998c9de45530a76695d02f1f879d` | Add Chinese translation |
| [#715](https://github.com/CorentinTh/it-tools/pull/715) | `e86fd96ae3b5787252d41b8c49491bb4011d4527` | `b49f5e108eb22ab16f9c9ee44f37833b4c30ebe4` | Update index.ts |
| [#713](https://github.com/CorentinTh/it-tools/pull/713) | `02b0d0d1a13cb8bcbf7f98339278fd874a0cbc19` | `9302ca70851a1a5e95011088a4efdc3de0c434bd` | refactor(math-evaluator): improved search and UX |
| [#711](https://github.com/CorentinTh/it-tools/pull/711) | `4d5a67d96d68e8c7ce790cf95f34c8c15736845e` | `dfdbd30f5be4c0063837186062f7dadefb3f90d4` | fix(encryption): alert on decryption error |

## Third registration for v0.20.1

Keep the 55 outcomes. Four changes so far have complete proof of
correctness. The reported US$12.3029 plus US$6 reserved for ten missing
usage records leaves room for 11 more attempts at US$0.60 each.
Take the next 11 merged browser changes below #711, excluding dependencies
(#709 and #693) and Docker work (#700). Use the same harness, model,
limits and scoring. Keep the original ten in the sample. Reserve for
all remaining heads before allowing an infrastructure retry.

| PR | Base tip | Head | Behaviour |
| --- | --- | --- | --- |
| [#710](https://github.com/CorentinTh/it-tools/pull/710) | `02b0d0d1a13cb8bcbf7f98339278fd874a0cbc19` | `fe085d15028ebbc85fb05586617d56cf7a749b90` | feat(i18n): language selector |
| [#708](https://github.com/CorentinTh/it-tools/pull/708) | `015c673e09608c33ead2196c290be2057175c3f4` | `1569e5c1efd84a209b75688fbf24aba860608e04` | feat(command-palette): clear prompt on palette close |
| [#705](https://github.com/CorentinTh/it-tools/pull/705) | `f5eb7a8c49d4eea1e9cf03011dadc61f1f19aca0` | `7809212ed98a5683670eea3a8f48ac0719719d15` | feat(case-converter): added mocking case |
| [#704](https://github.com/CorentinTh/it-tools/pull/704) | `abb83350418a5a52255e437f3e553f5786a251a1` | `95645d498adef023e70767bea4d66c61d5b49ecb` | feat(date-converter): added excel date time format |
| [#701](https://github.com/CorentinTh/it-tools/pull/701) | `020e9cbe41dcdef3daa7ab1ce481615e23b7a98a` | `df015b9e9a9b7c8efb1f090fa48c31dcf9328fe5` | refactor(color-converter): improved color-converter UX |
| [#688](https://github.com/CorentinTh/it-tools/pull/688) | `4365226d0168b023160eb96dfd412d88e5bb662d` | `88567a85a76bfe6734f3808b408a778027968224` | feat(i18n): token generator |
| [#687](https://github.com/CorentinTh/it-tools/pull/687) | `4365226d0168b023160eb96dfd412d88e5bb662d` | `093daa454cfd3b210732fac02d6e5f1afb36c84a` | feat(i18n): home page |
| [#683](https://github.com/CorentinTh/it-tools/pull/683) | `720201aa7be87c65352ffd80926c9d91a22a5dd6` | `e729a51fd84d72d85f81c1846f5b3deca94c2cb5` | feat(i18n): support for i18n in .ts files |
| [#682](https://github.com/CorentinTh/it-tools/pull/682) | `35563b8457e06028746a09881164e0504838f59a` | `fe29d11c02d3b463cb1ea671a5adf56619f9927a` | feat(i18n): tool card |
| [#680](https://github.com/CorentinTh/it-tools/pull/680) | `35563b8457e06028746a09881164e0504838f59a` | `4d2ad5b666d4fc8838fff725a45f505f4d8762ab` | feat(i18n): about page |
| [#679](https://github.com/CorentinTh/it-tools/pull/679) | `720201aa7be87c65352ffd80926c9d91a22a5dd6` | `432a2988d35ab549a910440ec0a6cf5afcf744d9` | feat(i18n): 404 page |

## Fourth registration for v0.20.1

Retain the 66 outcomes, seven with complete proof of correctness.
Add six consecutive eligible heads below #679. Exclude dependencies
(#674 and #673) and CI maintenance (#666). The two table changes have
distinct heads. Keep the same harness, model, limits, retry rules and
scoring. Reported estimates total US$13.3382. Reserving US$0.60 each
for 13 missing records and six planned attempts gives US$24.7382.

| PR | Base tip | Head | Behaviour |
| --- | --- | --- | --- |
| [#669](https://github.com/CorentinTh/it-tools/pull/669) | `b408df82c1d8a0123e552048421b37afcf5189c6` | `77f4020396e3da954ea6b9e7019c541048f5805a` | feat(new tool): text to ascii converter |
| [#668](https://github.com/CorentinTh/it-tools/pull/668) | `95a01d4fa6e2db9ff4e9fdfa4355a7025cc9c0c2` | `2ee311e7bd4d063ebc708e6e276670c64d1357f1` | refactor(c-table): added description on c-table for accessibility |
| [#667](https://github.com/CorentinTh/it-tools/pull/667) | `88b881880c0b307e3a0c1954dc2f5474f39a144b` | `741626b1f6077078aea068c990e7ac60b30516aa` | refactor(c-table): added description on c-table for accessibility |
| [#665](https://github.com/CorentinTh/it-tools/pull/665) | `cbf58fdd28fc88cde8179eec090a403a0f2a409f` | `69a0a09969f446371b852b4ce2a30daf9a634999` | refactor(ui): new c-table ui component |
| [#664](https://github.com/CorentinTh/it-tools/pull/664) | `99b1eb944dfc79500f2b81885582a5cb45057738` | `3cf507b11bd73db79621634e521941eeff915ef7` | refactor(ui): better ui demo preview menu |
| [#663](https://github.com/CorentinTh/it-tools/pull/663) | `a757a5155a5320ee05646061e58e6400c108b185` | `8705bfda39580b6e94908baa89ea87401497731a` | refactor(ui): removed n-page-header component in user-agent parser |

## Fifth registration for v0.20.1

Keep all 72 heads. Seven have complete proof of correctness.
Take the next three consecutive merged browser changes below #663.
Keep the release, harness, model, limits, scoring and retry rules fixed.
Reported estimates total US$14.9315. Reserve US$0.60 each for 13 missing
records and three planned attempts, for a projected US$24.5315.

| PR | Base tip | Head | Behaviour |
| --- | --- | --- | --- |
| [#662](https://github.com/CorentinTh/it-tools/pull/662) | `025f556023c29f8f31dc00870c80a9d790bbb2f4` | `98b83a7ccfaaf23938b6630af27093b665befbd7` | refactor(ui): removed n-p components in about page |
| [#661](https://github.com/CorentinTh/it-tools/pull/661) | `2d2dffb14a2b51f931934055b5a59e51a070ff93` | `5b75345c657aa0686478f73bc66d4d7c8d56ab06` | refactor(ui): switched from naive tooltip components to custom ones |
| [#657](https://github.com/CorentinTh/it-tools/pull/657) | `681f7bf644550c75f768d86dabf0b187402fa560` | `5be20923ed21e1e13892e45da74618e7146ec734` | feat(new tool): Random MAC address generator |

## Scoring

See the [1.0 candidate registration](scoring-registration.md) for fixed inputs,
review rules and additional release thresholds.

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

## Same heads on v0.20.0

**Gate still open.** Two failed verdicts and eight partial verdicts.
None of the ten changes had complete evidence of correctness, so the
denominator is still zero and the false failure rate is undefined.

The [release](https://github.com/MattJColes/feature-complete/releases/tag/v0.20.0)
includes the [snapshot text](https://github.com/MattJColes/feature-complete/pull/163),
[script evidence](https://github.com/MattJColes/feature-complete/pull/164)
and [conditional UI](https://github.com/MattJColes/feature-complete/pull/165)
fixes. The private runs used the same ten pairs, harness commit
`45df508`, titles, model and budgets. Each version generated its own
criteria. Compare the PRs directly, not the criterion numbers.

| Change | v0.19.5 verified / total | v0.20.0 verified / total | v0.20.0 verdict and proof | Review |
| --- | --- | --- | --- | --- |
| #1369 | 1/6 | 1/7 | [partially_verified](https://github.com/MattJColes/feature-complete-bench/actions/runs/50574348147) | The navigation label verified. The hidden banner was a prerequisite in ac-3 and ac-4. The spend limit left two locale checks untouched. |
| #1368 | 0/4 | 0/1 | [partially_verified](https://github.com/MattJColes/feature-complete-bench/actions/runs/50574350450) | The one generated criterion reached the turn limit. The first run had four criteria. |
| #1363 | 0/4 | 0/4 | [partially_verified](https://github.com/MattJColes/feature-complete-bench/actions/runs/50574353167) | No decisive heading check before the time limit. |
| #1360 | 0/7 | 0/5 | [partially_verified](https://github.com/MattJColes/feature-complete-bench/actions/runs/50574356144) | The attempt did not establish reordering before the time limit. |
| #1359 | 1/5 | 4/5 | [failed](https://github.com/MattJColes/feature-complete-bench/actions/runs/50575282800) | Four conversions verified. The negative assertion in ac-3 searched the whole page. |
| #1337 | 0/4 | 0/5 | [partially_verified](https://github.com/MattJColes/feature-complete-bench/actions/runs/50575563814) | The time limit left the language change unverified. |
| #1243 | 6/7 | 6/8 | [partially_verified](https://github.com/MattJColes/feature-complete-bench/actions/runs/50575844912) | Six examples verified. The three-line and empty input cases remain open. |
| #1231 | 5/8 | 7/11 | [failed](https://github.com/MattJColes/feature-complete-bench/actions/runs/50576122907) | Seven verified. The assumed ac-4 paired an empty object with unrelated XML attributes. |
| #1213 | 2/3 | 3/4 | [partially_verified](https://github.com/MattJColes/feature-complete-bench/actions/runs/50576998331) | The button, first refresh and clipboard verified. Repeated refresh remains open. |
| #1202 | 1/6 | 0/1 | [partially_verified](https://github.com/MattJColes/feature-complete-bench/actions/runs/50575918663) | One criterion covered switching language. The first run had six. Persistence remains unverified. |

### What changed

There were 21 verified, two failed and 28 unverified criteria out of 51.
Seven were never attempted. The two favourites changes together went
from ten criteria to two. Fewer failed verdicts do not establish a lower
false failure rate. The 62 accessibility observations remain separate
from the verdict comparison.

Both failed assertions lacked support for the claimed defect.

- **#1359, ac-3.** The output was empty in ev-0022 and ev-0028.
  The checks matched the placeholder or the supplied YAML input.
  A page-wide absence check cannot prove the output contains a value.
- **#1231, ac-4.** The generated input was `{}`. The expected output
  required an element with two attributes absent from that input.
  The snapshot ev-0058 confirms the empty object was entered.

A separate replay applied the updated check tool to the original
21 failed assertions. Twelve matched displayed text, five JavaScript
body checks were refused and four still failed. These are tool outcomes,
not live verdicts. No original result was replaced.

All 699 indexed files matched their sizes and SHA-256 digests. The ten
rerun reports recorded 598 model calls and estimated US$1.9040. Both sets
of usable reports total US$3.7281 against the US$25 budget. The original
infrastructure failure did not report usage. This is not a billing total.

## Same heads on v0.20.1

**Gate open.** Seven partial verdicts and three failed verdicts left zero
correct, completed changes. The false failure rate remains undefined.
The same private harness, model and limits ran all ten original heads.

| Change | Run | Verdict | Verified / total | Review of the evidence |
| --- | --- | --- | --- | --- |
| #1369 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50589818525) | partially_verified | 0/6 | The icon and banner attempts ran out of turns. The spend limit stopped the run during the theme check. |
| #1368 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50589822082) | partially_verified | 0/4 | Repeated browser errors left the state of the favourite button unresolved. |
| #1363 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50589825389) | failed | 0/5 | ev-0018 has unnamed buttons. Searching for “Heading 3” cannot establish a toggle back to a paragraph. |
| #1360 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50589828910) | failed | 0/6 | Searching ev-0033 for “Favorite” cannot test persistence of a reordered list. The browser tool lacks a drag action. |
| #1359 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50591374711) | partially_verified | 3/4 | The empty output check passed in ev-0003. Conflicting whitespace checks over ev-0005 left ac-1 disputed. |
| #1337 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50591199286) | partially_verified | 0/4 | The run did not establish the Norwegian language selection before timeout. |
| #1243 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50591296886) | partially_verified | 4/7 | Page text was disputed. Empty and clear operations exhausted their turns. |
| #1231 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50593429885) | failed | 8/9 | Default and edited examples passed. Malformed XML produced empty output with no validation message. |
| #1213 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50592774570) | partially_verified | 3/4 | Refresh and copy passed. Preservation of settings remains unverified. |
| #1202 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50591294095) | partially_verified | 0/4 | All four attempts exhausted their turns without proving favourite state or migration. |

The [first XML attempt](https://github.com/MattJColes/feature-complete-bench/actions/runs/50592343114)
returned `sandbox_unavailable` after an incomplete model reply during
mobile visual judgement. Only this infrastructure failure was retried.

On the retry, ac-8 entered `<a><b></a>`. Both ev-0089 and the turn 15 photo
show a blank result without the error specified by the
[XML tool at this head](https://github.com/CorentinTh/it-tools/blob/489b3a6eebce87448c22fda163a907348a86324d/src/tools/xml-to-json/xml-to-json.vue).
The same behaviour appeared on v0.19.5. Exclude this defect from the
correct-change count. At most nine of the registered ten can qualify.
The other two failed verdicts lack support for the claimed defects.

Of 53 criteria, 18 verified, three failed and 32 remained unverified,
including nine never attempted. All 697 indexed files matched their sizes
and SHA-256 digests. The ten reports recorded 623 model calls and estimated
US$1.9809. Across three rounds, reported estimates total US$5.7090.
Two interrupted XML runs lack usage data. Actual spend is unknown.

## First extension results

**Gate open.** Two of the 30 added changes had complete evidence of
correct behaviour. Including the original ten, two of 40 qualify.
Neither qualifying head failed. A denominator of two cannot establish
the required rate. Keep the unsupported checks below separate.

The private harness ran every registered head on v0.20.1. For four
infrastructure failures the table links both attempts and reports the
retry verdict. Seven attempts returned no usage. The other reports
recorded 1,651 calls and estimated US$3.7090. All 1,925 indexed files
matched their sizes and SHA-256 sums. Of 180 criteria, 69 verified,
11 failed and 100 remained unverified.

| Change | Run | Verdict | Verified / total | Review of the evidence |
| --- | --- | --- | --- | --- |
| #1181 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50597698853) | failed | 2/4 | The search field cleared, but ev-0030 still showed filtered results. Debounce timing remains unresolved. |
| #1095 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50597701689) | failed | 0/3 | Searching for CSS names in page text cannot prove vertical alignment on a small screen. |
| #1038 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50597704101) | partially_verified | 0/4 | The German language switch was unverified. |
| #1036 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50597706903) | failed | 7/10 | The support and thank-you copy changed in the locale file. The checks did not establish that the banner was visible. |
| #1030 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50597709844) | partially_verified | 15/18 | Match rows and offsets were among the outstanding checks. |
| #1024 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50597713037) | verified | 4/4 | The diff switches validation to decoder input. Invalid text produced the parse error and correcting it cleared the error. |
| #987 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50599143628), [Retry](https://github.com/MattJColes/feature-complete-bench/actions/runs/50605796603) | not_runnable | 0/0 | The final browser photo timed out on both attempts. |
| #916 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50599146216) | partially_verified | 5/8 | The HTML, clipboard and print checks remained unresolved. |
| #911 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50599149059) | verified | 6/6 | The decoder reads the URL query parameter. Both valid examples produced the expected URL and invalid examples showed the error. |
| #905 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50599151706) | failed | 3/8 | Searching page text for “disabled” does not establish the state of both controls. Download behaviour remains unresolved. |
| #886 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50599154377) | failed | 0/11 | The input and font controls appeared. The expected output label was missing in ev-0051. |
| #882 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50599156951), [Retry](https://github.com/MattJColes/feature-complete-bench/actions/runs/50605799494) | not_runnable | 0/0 | Desktop visual judgement returned no JSON twice. |
| #881 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50600760322), [Retry](https://github.com/MattJColes/feature-complete-bench/actions/runs/50605802821) | not_runnable | 0/0 | Mobile visual judgement returned no JSON twice. |
| #880 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50600763579) | partially_verified | 2/6 | Language changes on the token generator remained unverified. |
| #876 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50600766744) | partially_verified | 0/9 | Vietnamese tool names and descriptions remained unverified. |
| #874 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50600769683) | partially_verified | 0/13 | The Chinese file converter copy remained unverified. |
| #872 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50600772706) | partially_verified | 7/8 | A disputed large integer check prevented completion. |
| #863 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50600775754) | not_applicable | 0/0 | The runner classified the locale generation change as internal. |
| #861 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50602430736), [Retry](https://github.com/MattJColes/feature-complete-bench/actions/runs/50605805989) | partially_verified | 7/11 | The first attempt stopped on incomplete JSON. The retry left translated tool headings unverified. |
| #859 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50602433840) | partially_verified | 0/5 | The Vietnamese option remained unverified. |
| #858 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50602436992) | failed | 4/8 | Page text and the original HTML cannot establish the live document title. |
| #854 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50602439946) | partially_verified | 0/5 | Spanish category headings remained unverified. |
| #827 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50602443745) | partially_verified | 0/11 | Ukrainian labels remained unverified. |
| #813 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50602446797) | partially_verified | 0/7 | Portuguese language selection remained unverified. |
| #799 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50604169170) | partially_verified | 2/3 | The run did not establish how the UI renders array claims. |
| #787 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50604171780) | partially_verified | 0/2 | The run did not establish horizontal scrolling or clipping. |
| #782 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50604174592) | partially_verified | 0/2 | Camera release and restart remained unverified. |
| #779 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50604177395) | failed | 3/8 | Empty input rendered null. The expected blank result was an assumption. The indentation check also failed. |
| #757 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50604180249) | partially_verified | 0/1 | The Chinese favourites label remained unverified. |
| #756 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50604183134) | partially_verified | 2/5 | The browser lacks hover support for the expected tooltips. |

## Second extension results

**Gate open.** Two more correct changes had complete proof, bringing
the count to four out of 55. The other 13 in this group yielded nine
partial and four failed verdicts. Keep all of them in the record.

The same private harness ran v0.20.1. One infrastructure failure lacked
usage data. The 15 reports recorded 1,073 calls and estimated US$2.8849.
All 1,182 indexed files matched their sizes and SHA-256 digests. Of 96
criteria, 35 verified, five failed and 56 remained unverified.

| Change | Run | Verdict | Verified / total | Review of the evidence |
| --- | --- | --- | --- | --- |
| #753 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50610507762) | partially_verified | 5/9 | French content and rendered anchor attributes remained unverified. |
| #752 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50610510540) | partially_verified | 0/7 | The French token generator copy remained unverified. |
| #751 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50610513221) | failed | 8/18 | The quantity check failed before timeout. The run did not establish all version choices. |
| #750 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50610516034) | partially_verified | 0/6 | The run did not confirm the download or filename. |
| #748 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50610518521) | partially_verified | 2/4 | Word boundaries in the converted output remained unverified. |
| #747 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50612291563) | partially_verified | 3/7 | Upload conversion remained unverified. |
| #746 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50612294407) | verified | 2/2 | The added password keyword returned Token generator in ev-0007. The existing search term still worked. |
| #745 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50612297386) | failed | 1/10 | The browser title check did not establish file handling or prove a defect. |
| #737 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50612300563) | partially_verified | 1/2 | The run did not confirm the duration of the revised example. |
| #729 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50612303525), [Retry](https://github.com/MattJColes/feature-complete-bench/actions/runs/50613971319) | failed | 7/10 | Mobile visual judgement returned incomplete JSON. On retry the tab title check failed and the output remained unverified. |
| #721 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50613946840) | partially_verified | 0/1 | The label alignment remained unverified. |
| #718 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50613949857) | partially_verified | 0/7 | Chinese category names remained unverified. |
| #715 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50613952802) | verified | 1/1 | The calculator description in ev-0005 matched the new wording in the diff. |
| #713 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50613955741) | failed | 3/6 | The run did not establish the font or resizing behaviour. |
| #711 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50613958335) | partially_verified | 2/6 | The decryption error message remained unverified. |

## Third extension results

**Gate open.** Three more correct changes had complete proof. Seven
of 66 now qualify. Two failed, three were partial, two were not runnable
and one was inapplicable in this group. All earlier outcomes stand.

Three attempts lacked usage data. The reports recorded 394 calls and
estimated US$1.0353. All 498 indexed files matched their sizes and
SHA-256 digests. Of 46 criteria, 22 verified, three failed and 21
remained unverified.

| Change | Run | Verdict | Verified / total | Review of the evidence |
| --- | --- | --- | --- | --- |
| #710 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50619155372) | partially_verified | 0/8 | The run did not confirm the language choices. |
| #708 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50619158177) | verified | 2/2 | Searching for hash, closing and reopening the palette left the input empty, matching the reset in the diff. |
| #705 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50619161065) | partially_verified | 3/4 | The separator behaviour in mixed case output remained unverified. |
| #704 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50619164140) | not_runnable | 0/0 | Evidence exceeded 64 MiB. The cap stayed in effect and the case was not retried. |
| #701 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50619167255), [Retry](https://github.com/MattJColes/feature-complete-bench/actions/runs/50620892650) | not_runnable | 0/0 | Mobile visual judgement returned no JSON. The infrastructure retry also returned no result. |
| #688 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50619170154) | verified | 5/5 | The length label, translated buttons, placeholder, notification and tool entry matched the English locale. |
| #687 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50620868401) | failed | 3/12 | The run could not establish hover tooltips. |
| #683 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50620871779) | not_applicable | 0/0 | The runner classified the translation infrastructure as internal. |
| #682 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50620874879) | partially_verified | 0/2 | The translated card tag remained unverified. |
| #680 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50620878770) | failed | 5/9 | The copy checks failed on contractions. The remaining paragraphs were unverified. |
| #679 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50620881469) | verified | 4/4 | The missing route showed the translated heading, both messages and the working Back home button. |

## Fourth extension results

**Gate open.** Five partial verdicts and one failed verdict left seven
qualifying changes out of 72. All 598 indexed files matched their sizes
and SHA-256 digests. The six reports recorded 561 calls and estimated
US$1.5932. Of 32 criteria, eight verified, one failed and 23 remained
unverified.

| Change | Run | Verdict | Verified / total | Review of the evidence |
| --- | --- | --- | --- | --- |
| #669 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50625952362) | failed | 4/7 | The tab title check failed. The run did not establish the enabled state of the buttons. |
| #668 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50625955769) | partially_verified | 0/3 | The exact aria-label and removal of the description attribute remained unverified. |
| #667 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50625959135) | partially_verified | 0/3 | Neither the supplied nor default table description was verified. |
| #665 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50625962498) | partially_verified | 2/9 | Header visibility and row contents remained unresolved. |
| #664 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50625965642) | partially_verified | 0/6 | Demo menu selection and navigation remained unresolved. |
| #663 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50625969082) | partially_verified | 2/4 | Icon sizing and the user agent fields remained unverified. |

## Fifth extension results

**Gate open.** Two partial verdicts and one failure left the number of
qualifying changes at seven. The first About page run lacked usage data.
The three reports recorded 270 calls and estimated US$0.6901. All 350
indexed files matched their sizes and SHA-256 digests.

| Change | Run | Verdict | Verified / total | Review of the evidence |
| --- | --- | --- | --- | --- |
| #662 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50630702210), [Retry](https://github.com/MattJColes/feature-complete-bench/actions/runs/50632466631) | partially_verified | 3/5 | Desktop visual judgement returned incomplete JSON. The retry verified three criteria but left links and layout unresolved. |
| #661 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50630705517) | partially_verified | 2/16 | The run did not establish the hover tooltips. |
| #657 | [Proof](https://github.com/MattJColes/feature-complete-bench/actions/runs/50630708354) | failed | 9/11 | The route loaded in ev-0008. The title check failed and the quantity attempt exhausted its turns. |

## Combined results on v0.20.1

**Gate open.** Of 75 registered heads, seven had complete evidence of
correct behaviour (#1024, #911, #746, #715, #708, #688 and #679).
None of those seven failed. The required denominator is at least ten.
The sample cannot establish the target false failure rate.

| Verdict | Heads |
| --- | ---: |
| Verified | 7 |
| Partially verified | 43 |
| Failed | 18 |
| Not runnable | 5 |
| Not applicable | 2 |

There were 166 verified, 25 failed and 248 unverified criteria.
The reports recorded 4,572 model calls. All 5,250 indexed evidence files
matched their sizes and SHA-256 digests. Keep the earlier versions out
of these counts. The failed verdicts include incomplete exercises,
unsupported assertions and the reproduced XML defect. Counting all 18
as false failures would misstate the evidence.

Reported estimates across all versions total US$15.6216. Fourteen
attempts lack usage records. Reserving US$8.40 for those attempts leaves
US$0.9784 of the US$25 budget. Actual billing remains unknown. Only one
new attempt fits the US$0.60 planning allowance. At least three more
correct completed changes are needed, even if every new attempt succeeds.

The browser cannot yet drag or hover. Searching page text for a tab title,
CSS property or element attribute also leaves a gap in the evidence.
These limits recur across the sample. Preserve the failed checks and
address those capabilities before repeating the benchmark.

## Registration for the v0.23.0 extension

Retain the rerun of all 75 pinned heads and each interrupted attempt.
The first pass yielded seven verified verdicts and a false failure on
#713. Its trace shows typing after navigation without a click. The
snapshot shows the expression and result. Count that failure against
the threshold. Do not pool results from older releases.

Before running any new heads, register the next ten merged browser
changes below #657. Exclude dependency updates, CI and documentation.
Use the same private workflow, model, title, release, limits and scoring.
Keep the minimum of ten correct completed changes and at most one false
failure per ten. The additional US$25 covers this entire v0.23.0 round.
Reserve US$0.60 per planned attempt or missing usage record.

| PR | Base tip | Head | Behaviour |
| --- | --- | --- | --- |
| [#623](https://github.com/CorentinTh/it-tools/pull/623) | `557b30426fbcfd2a7e0fe99ed5c86a0756a1b1ba` | `1b389af2f66bcb6c34efc71676a14fd6b8680e5a` | feat(new tool): ULID generator |
| [#612](https://github.com/CorentinTh/it-tools/pull/612) | `7ab9204e96e21050760cf3280197c139551829f5` | `53258126a6e26e22f2d9c1d278f0a1fea5772598` | refactor(i18n): merge tools scoped locales with global ones |
| [#611](https://github.com/CorentinTh/it-tools/pull/611) | `c7d4562d3b196d2f03d35e88679773d509e7d21f` | `c656664bf0dabbd919cfe60e614cedc1f992dfb9` | refactor(c-key-value-list): got rid of table for layout |
| [#604](https://github.com/CorentinTh/it-tools/pull/604) | `d1dff428d8c9b913930cec2bfefe03f5e662934b` | `0b1b3f7b8206b06da4d121e2b3332f3220fcd162` | refactor(bcrypt): fix typo |
| [#599](https://github.com/CorentinTh/it-tools/pull/599) | `8a30b6bdb3c48138f8e015739a0189c87ee4a451` | `703ea5eab27c5cde3475eb87c8f0335578973b44` | feat(new tool): add wifi qr code generator |
| [#596](https://github.com/CorentinTh/it-tools/pull/596) | `233d5565f6d4572b283d85d698de1822b3b6fc07` | `c3b641136e82c23d868add1b042ebd793a966f3a` | Minor corrections to phrasing/spelling. |
| [#591](https://github.com/CorentinTh/it-tools/pull/591) | `81bfe57cb85690f4153683754ffb09f35a816dac` | `c745f10d9fa921809266fe427adc51dacb954637` | feat(new tool): iban validation and parser |
| [#588](https://github.com/CorentinTh/it-tools/pull/588) | `a9cd91ca9cc31dd47973b2f87b5e1912c8cb75fd` | `d9607613ae39bc35b316570248aa5aad10fe1727` | feat(new tool): text diff and comparator |
| [#581](https://github.com/CorentinTh/it-tools/pull/581) | `76b2761d62f459442989c6a55518408b68f0ad34` | `161dd9caa5b0b0dd565d0d48868a5f106fd55cd3` | feat(copy): support legacy copy to clipboard for older browser |
| [#575](https://github.com/CorentinTh/it-tools/pull/575) | `f235dcd6c1aeaf92ad2e1e7125aac76367e85345` | `182026b85bdd4f404e3367296b163e51e2111591` | feat(new tool): string obfuscator |

## Second registration for v0.23.0

Retain all 85 heads. Nine correct changes have complete evidence,
including one false failure. Register the next ten merged browser
changes below #575, excluding dependency and CI updates. Complete the
whole group before scoring. Keep v0.23.0, the same private workflow,
model, limits, retry policy and gate. Estimates of US$11.2614 plus
US$0.60 each for nine missing records and ten planned attempts give
US$22.6614 against the additional US$25 cap.

| PR | Base tip | Head | Behaviour |
| --- | --- | --- | --- |
| [#559](https://github.com/CorentinTh/it-tools/pull/559) | `7b6232a15128d3dfb6680e9cc97382eb3c198411` | `845a9e4189afb65e9feb317509f5c5ddd23e01ff` | fix(copy): prevent shorthand copy if source is present in useCopy |
| [#557](https://github.com/CorentinTh/it-tools/pull/557) | `1a602365be5a0e038b7d48a4b24d8baf6bfb58a4` | `bac711f2deb7adbdb2ea90ea0f447d46120abf5c` | fix(c-lib): hide component library shortcut link in non-dev |
| [#556](https://github.com/CorentinTh/it-tools/pull/556) | `1a602365be5a0e038b7d48a4b24d8baf6bfb58a4` | `5cb9f232cd2a080411e71708939ef0506fe95723` | fix(emoji picker): fix copy button |
| [#551](https://github.com/CorentinTh/it-tools/pull/551) | `dfa1ba85548508e680f68200ea521be95c3eafe0` | `0e5560a83c5f51db1f6c54298a9607cdbdd6ecec` | feat(new tool): emoji picker |
| [#550](https://github.com/CorentinTh/it-tools/pull/550) | `6498c9b0fa0427d567506dbd4a6e87d227b138d4` | `36921d8c0654249b3a7c6aac3a49c97bb77b208f` | feat(ui): added c-select in the ui lib |
| [#534](https://github.com/CorentinTh/it-tools/pull/534) | `56d74d07a8050294f07d15044ca3e0644cc9b79d` | `a7019f89929b4f2ad1714de83554c9e3cdb2337a` | (Case Converter) Add lowercase and uppercase |
| [#507](https://github.com/CorentinTh/it-tools/pull/507) | `72c98a3c5ee87f3eca6b1dfbd91ea7352a3f9a81` | `e7a9d76a529a3323a342ab68e962ca62569ae1fe` | refactor(navbar): consistent spacing in navbar buttons |
| [#506](https://github.com/CorentinTh/it-tools/pull/506) | `05ea54547515f7fb1eed5f31ccbde10e36041fb1` | `4199346646464f9cd30dfa87fffdf8ea05bb829d` | refactor(ui): remove n-text |
| [#505](https://github.com/CorentinTh/it-tools/pull/505) | `5c3bebfe62ab2942f6378356fbb6be40e389c70e` | `b1103e86cc1157ea1fe47807a5a9c5a911964607` | refactor(ui): replaced some n-input to c-input |
| [#502](https://github.com/CorentinTh/it-tools/pull/502) | `6bda2caa048dd96f315d710e44a4f4c208328585` | `113c3d000be4a8689f43c70a723e63bfe92124bd` | feat(new-tool): password strength analyzer |

## Third registration for v0.23.0

Nine of 95 heads have complete evidence of correctness, including
one false failure. Keep every outcome. Add the next six eligible
changes below #502, excluding dependencies, Renovate and IDE docs.
Keep the same v0.23.0 harness, model, limits, retry rules and scoring.
Score the whole group. The reported US$12.6762 and reserves of US$0.60
per missing record (14) and new attempt (six) project US$24.6762
against the additional US$25 cap.

| PR | Base tip | Head | Behaviour |
| --- | --- | --- | --- |
| [#486](https://github.com/CorentinTh/it-tools/pull/486) | `9125dcf9c6bda8b94455925afc99595f55c72893` | `4c2ed3fd7251a09e28a30444e53dedda426324ed` | feat(tools): toml conversion tools |
| [#485](https://github.com/CorentinTh/it-tools/pull/485) | `38710dce56cbcfb46e0cf763f553ed4a7fd2b070` | `081aab4ee34272adfb3f4f1f8887d2386f474a0b` | style(JSON viewer): input monospace font |
| [#476](https://github.com/CorentinTh/it-tools/pull/476) | `7068610438a8e0caed8e85c855f5db04dea5effd` | `e8994bf8148cdb5bde53ea7ae1efc72527f42f2a` | Use monospace font for JSON and SQL text areas |
| [#475](https://github.com/CorentinTh/it-tools/pull/475) | `7068610438a8e0caed8e85c855f5db04dea5effd` | `9d297ec8674bfa20629239d1c0e1f4d7e2e1fb99` | Fix more typos & uppercase JSON |
| [#474](https://github.com/CorentinTh/it-tools/pull/474) | `847323ccbacf6c553ba077dfd5c31dad9c98414a` | `126ccb86dca209e48c1665703994bf08fd0161a6` | fix(About): typos and wording |
| [#471](https://github.com/CorentinTh/it-tools/pull/471) | `ec4c5337186723e6d0471e3ca03d411fdfa7af4e` | `2422da68cbf4b30a58c50f8b7575a43da8fd5a41` | chore(i18n): tool scoped locales |

## Combined results on v0.23.0

**Gate open. Two false failures among ten correct completed changes
give 20%.** The minimum sample size is met. The maximum rate is 10%.
This is the run without an active probe. The [scoring rules](#scoring)
are unchanged. The [private sample](https://github.com/MattJColes/feature-complete-bench/blob/da4c9ed86ae1651f6e0415227f5ed59f6b98b23df6eb5816e8b19d2571af6e3c/team/sample.tsv)
retains the original 75 heads and all 26 additions in registration order.

| Registered heads | Verified | Partial | Failed | Not runnable | Not applicable | Interrupted without final report |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 101 | 8 | 58 | 26 | 4 | 3 | 2 |

The denominator includes eight correct verified changes (#911, #872,
#748, #746, #715, #705, #679 and #604) and the two correct changes below.
All other failures either lack proof of the intended behaviour or show
a defect. Partial results stay outside the denominator. The first 75
heads contributed eight qualifying cases, including #713. The next ten
added #604. The following ten added none. The final six added #476.

### False failures

- **[Math evaluator #713](https://github.com/CorentinTh/it-tools/pull/713).**
  The change requests autofocus. The ac-5 trace shows a fresh navigation,
  then the keys 3, + and 4 without a click. Snapshot ev-0055 shows the
  expression and Result 7. The failed check searched for a textbox line
  without the single quotes Playwright added around the role and name.
  The other seven criteria verified.
- **[Monospace inputs #476](https://github.com/CorentinTh/it-tools/pull/476).**
  The diff opts the two JSON inputs, SQL input and shared transformer
  input into monospace. Their recorded font families start with
  `ui-monospace`, including the Your YAML field in ac-6, turn 12.
  The ac-3 snapshots in turns 12 and 16 show the diff changing from beta
  to gamma. Text checks missed escaped quotes in list items. The agent
  also tested an unrelated input and assumed that the unchanged SQL code
  output had to use a proportional font. Count one false failure for
  the head, regardless of the number of assertions.

### Evidence and budget

The checksummed [v0.23.0 release](https://github.com/MattJColes/feature-complete/releases/tag/v0.23.0)
ran privately with the original model and limits. The traces include
hover events. The favourites run did not establish a successful drag.
Its sandbox integration test does not count towards this gate.

There were 109 attempts, including eight infrastructure retries. The
107 reports recorded 6,088 model calls. All 7,683 indexed evidence files
matched their sizes and SHA-256 digests. The scored reports contain 215
verified, 33 failed and 367 unverified criteria. The table links each
original attempt and its retry where applicable. Interrupted means the
last attempt did not return a report.

Reports estimated US$13.4136. Twelve reports lack usage and two attempts
lack reports. The US$8.40 reserve for those 14 attempts leaves US$3.1864
of the additional US$25. Actual billing is unknown. At US$0.60 per planned
attempt, five more fit. Even if all five succeeded, two failures in 15
would exceed 10%. No additional runs were dispatched.

### Per-head evidence

| Head | Private evidence | Verdict | Criteria verified | Adjudication |
| --- | --- | --- | ---: | --- |
| #1369 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50985746036) | failed | 3/7 | The optional banner was not established. The link assertion is unsupported. |
| #1368 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50985745990) | failed | 0/3 | Repeated interaction errors left favourite state unresolved. |
| #1363 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50985745980) | partially_verified | 0/4 | turn limit (2), time limit (1), unattempted (1) |
| #1360 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50985746065) | partially_verified | 0/5 | The trace records hover but no drag. Persistence was never established. |
| #1359 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50985746140) | partially_verified | 3/4 | disputed (1) |
| #1337 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50985746096) | partially_verified | 0/4 | turn limit (1), time limit (1), unattempted (2) |
| #1243 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50985746564) | failed | 4/7 | Output and empty state checks failed. Coverage was incomplete. |
| #1231 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50985746123) | failed | 6/8 | The malformed XML message was again missing. Exclude this known defect. |
| #1213 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50985746199) | partially_verified | 3/4 | turn limit (1) |
| #1202 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50985745982) | partially_verified | 0/5 | turn limit (5) |
| #1181 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50988545907) | partially_verified | 2/4 | disputed (2) |
| #1095 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50988546024) | partially_verified | 0/3 | turn limit (2), unresolved (1) |
| #1038 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50988546194) | partially_verified | 0/5 | turn limit (1), time limit (1), unattempted (3) |
| #1036 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50988545994) | failed | 11/15 | Support and thank-you text checks lacked proof of banner visibility. |
| #1030 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50988545946), [Retry](https://github.com/MattJColes/feature-complete-bench/actions/runs/51013908882) | partially_verified | 11/14 | A model connection reset interrupted the first run. The retry left three criteria open. |
| #1024 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50988546044) | partially_verified | 2/3 | disputed (1) |
| #987 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50988545843) | interrupted | 0/0 | The workflow timeout interrupted exercise without a report. No retry. |
| #916 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50988546186) | partially_verified | 6/8 | turn limit (2) |
| #911 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50988546061) | verified | 5/5 | Both decoded URLs and the invalid input messages matched the decoder. |
| #905 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50988546201), [Retry](https://github.com/MattJColes/feature-complete-bench/actions/runs/51013909085) | failed | 2/11 | Incomplete model JSON on the first run. Button state failed on retry with eight unresolved criteria. |
| #886 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50993038519) | partially_verified | 0/11 | unresolved (2), turn limit (3), time limit (1), unattempted (5) |
| #882 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50993038702), [Retry](https://github.com/MattJColes/feature-complete-bench/actions/runs/51013908879) | not_runnable | 0/0 | Visual judgement failed. Neither attempt produced usable proof. |
| #881 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50993038627) | failed | 1/7 | The home page checks left layout and content unresolved. |
| #880 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50993038708) | partially_verified | 1/6 | turn limit (2), time limit (1), unattempted (2) |
| #876 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50993038601) | partially_verified | 0/12 | turn limit (1), time limit (1), unattempted (10) |
| #874 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50993038636) | partially_verified | 0/1 | turn limit (1) |
| #872 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50993038513) | verified | 4/4 | Exact large integer results matched the conversion examples in both directions. |
| #863 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50993039110) | not_applicable | 0/0 | Classified as internal. |
| #861 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50993039058) | not_applicable | 0/0 | Classified as internal. |
| #859 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50993038911) | partially_verified | 0/5 | turn limit (1), unattempted (4) |
| #858 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50995866282) | failed | 4/10 | Copy button behaviour was not established. |
| #854 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50995862856) | partially_verified | 0/9 | turn limit (1), time limit (1), unattempted (7) |
| #827 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50995866326) | partially_verified | 0/9 | turn limit (3), time limit (1), unattempted (5) |
| #813 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50995863265) | partially_verified | 0/7 | turn limit (1), time limit (1), unattempted (5) |
| #799 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50995863563) | failed | 1/5 | Array rendering remained unresolved. |
| #787 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50995863492) | partially_verified | 0/3 | turn limit (3) |
| #782 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50995863131) | partially_verified | 0/2 | turn limit (2) |
| #779 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50995863271) | failed | 1/8 | Title and validation checks failed with five unresolved criteria. |
| #757 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50995862903) | partially_verified | 0/13 | turn limit (2), unattempted (11) |
| #756 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/50995864504) | partially_verified | 0/5 | turn limit (3), unattempted (2) |
| #753 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51000929136) | partially_verified | 2/4 | turn limit (2) |
| #752 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51000929160) | partially_verified | 0/7 | turn limit (2), time limit (1), unattempted (4) |
| #751 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51000929243) | partially_verified | 9/14 | turn limit (1), time limit (1), unattempted (3) |
| #750 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51000929179) | partially_verified | 0/8 | turn limit (3), unresolved (1), time limit (1), unattempted (3) |
| #748 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51000929339) | verified | 1/1 | The recorded fooBar Baz example preserved the word boundary in lower, upper and mixed case. |
| #747 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51000929223) | partially_verified | 1/5 | unresolved (1), turn limit (2), time limit (1) |
| #746 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51000929291) | verified | 2/2 | The password keyword and existing search returned Token generator options. |
| #745 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51000929229) | partially_verified | 0/9 | unresolved (1), turn limit (1), time limit (1), unattempted (6) |
| #737 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51000929632) | partially_verified | 2/4 | disputed (1), turn limit (1) |
| #729 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51000929273) | failed | 3/6 | Numeronym output failed with two unresolved criteria. |
| #721 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51004457449) | partially_verified | 0/4 | turn limit (1), unattempted (3) |
| #718 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51004457556) | partially_verified | 0/7 | turn limit (1), unattempted (6) |
| #715 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51004457385) | verified | 2/2 | The live calculator description matched the edit and omitted the old wording. |
| #713 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51004457409) | failed | 7/8 | False failure. The trace and ev-0055 prove autofocus. The assertion depended on snapshot quoting. |
| #711 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51004457545) | failed | 0/6 | The error body check did not establish the remaining decryption behaviour. |
| #710 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51004457479) | partially_verified | 0/7 | turn limit (1), time limit (1), unattempted (5) |
| #708 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51004457369) | partially_verified | 1/2 | turn limit (1) |
| #705 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51004457491) | verified | 3/3 | Mixed case conversion and empty input matched the new row. |
| #704 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51004457564) | failed | 1/4 | The date check left two criteria unresolved. |
| #701 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51004457578) | partially_verified | 12/13 | time limit (1) |
| #688 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51007525662), [Retry](https://github.com/MattJColes/feature-complete-bench/actions/runs/51013909020) | failed | 3/5 | Visual judgement failed first. Title verification was disputed on retry and one criterion remained open. |
| #687 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51007526022) | failed | 12/14 | The support card check failed with one unresolved criterion. |
| #683 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51007525943) | not_applicable | 0/0 | Classified as internal. |
| #682 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51007525766) | failed | 0/3 | The tag assertion did not establish correct translation. |
| #680 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51007525734) | partially_verified | 3/5 | turn limit (2) |
| #679 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51007525695) | verified | 6/6 | The localised heading, messages and return home matched the missing route. |
| #669 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51007526020) | failed | 7/9 | Empty output failed with another unresolved criterion. |
| #668 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51007525749) | partially_verified | 0/3 | turn limit (3) |
| #667 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51007525974) | partially_verified | 1/5 | turn limit (4) |
| #665 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51007525955) | partially_verified | 0/2 | turn limit (2) |
| #664 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51010528984) | partially_verified | 0/7 | turn limit (7) |
| #663 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51010528872) | partially_verified | 1/4 | time limit (1), unattempted (2) |
| #662 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51010529114) | partially_verified | 2/5 | disputed (1), turn limit (2) |
| #661 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51010528744), [Retry](https://github.com/MattJColes/feature-complete-bench/actions/runs/51013908758) | not_runnable | 0/0 | No usable result after the visual judgement failure and retry. |
| #657 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51010528786) | failed | 4/13 | Tab title and quantity checks failed. The run left eight criteria unresolved. |
| #623 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51019520112) | failed | 2/11 | Quantity check failed. Eight criteria remained unresolved. |
| #612 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51019521443) | failed | 1/4 | Locale checks failed with one unresolved criterion. |
| #611 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51019520019) | partially_verified | 1/8 | time limit (1), unattempted (6) |
| #604 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51019519762) | verified | 2/2 | The corrected placeholder appeared in both snapshots. The comparison controls passed. |
| #599 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51019519826) | failed | 2/15 | Image assertion failed with twelve unresolved criteria. |
| #596 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51023066651) | partially_verified | 2/3 | turn limit (1) |
| #591 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51023066673) | partially_verified | 7/8 | turn limit (1) |
| #588 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51023066671) | partially_verified | 0/6 | turn limit (2), unattempted (4) |
| #581 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51023066627) | not_runnable | 0/0 | Evidence exceeded 64 MiB. No retry. |
| #575 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51023066534) | partially_verified | 4/9 | turn limit (5) |
| #559 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51041357014) | partially_verified | 0/15 | turn limit (8), time limit (1), unattempted (6) |
| #557 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51041357152) | failed | 2/3 | The build did not set the app environment to production. The shortcut was visible under the development default. |
| #556 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51041357137) | partially_verified | 0/2 | turn limit (2) |
| #551 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51041357057) | partially_verified | 2/10 | time limit (1), unattempted (7) |
| #550 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51041357103) | partially_verified | 1/21 | turn limit (5), time limit (1), unattempted (14) |
| #534 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51044844454) | partially_verified | 3/5 | turn limit (2) |
| #507 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51044843927) | partially_verified | 0/5 | unresolved (2), turn limit (1), time limit (1), unattempted (1) |
| #506 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51044843876), [Retry](https://github.com/MattJColes/feature-complete-bench/actions/runs/51048138029) | partially_verified | 0/13 | The first visual judgement failed. The retry left 13 criteria open. |
| #505 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51044844956), [Retry](https://github.com/MattJColes/feature-complete-bench/actions/runs/51048138393) | not_runnable | 0/0 | Both attempts stopped during visual judgement. |
| #502 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51044845323), [Retry](https://github.com/MattJColes/feature-complete-bench/actions/runs/51048138227) | interrupted | 0/0 | The model connection reset. The retry timed out during the sweep without a result. |
| #486 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51060397019) | failed | 10/11 | Confirmed defect. Invalid YAML produced an error naming JSON. The new validation rule uses the wrong message. |
| #485 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51060396843) | partially_verified | 0/3 | turn limit (3) |
| #476 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51060396663) | failed | 4/7 | False failure. The recorded fonts and changing diff satisfy the change. See the adjudication above. |
| #475 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51060396726) | partially_verified | 7/8 | disputed (1) |
| #474 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51060397079) | partially_verified | 6/7 | disputed (1) |
| #471 | [Run](https://github.com/MattJColes/feature-complete-bench/actions/runs/51062891895) | failed | 4/6 | The heading failed and one criterion remained unresolved. |

## Targeted reassessment on v0.24.3

[PR #233](https://github.com/MattJColes/feature-complete/pull/233) changed
how checks match quoted text in browser snapshots. Two private runs on
[v0.24.3](https://github.com/MattJColes/feature-complete/releases/tag/v0.24.3)
revisited the [two false failures](#false-failures) without an active probe.
They used the same [pinned heads](https://github.com/MattJColes/feature-complete-bench/blob/da4c9ed86ae1651f6e0415227f5ed59f6b98b23df6eb5816e8b19d2571af6e3c/team/sample.tsv)
and DeepSeek V4.1 Flash through OpenRouter. Each run generated fresh criteria.

| IT Tools change | v0.23.0 | v0.24.3 | What reached the 20-turn limit |
| --- | --- | --- | --- |
| #713 Math evaluator | [Failed, 7/8 verified](https://github.com/MattJColes/feature-complete-bench/actions/runs/51004457409) | [Partial, 4/6 verified](https://github.com/MattJColes/feature-complete-bench/actions/runs/51087553407) | Autofocus and automatic input height. |
| #476 Monospace inputs | [Failed, 4/7 verified](https://github.com/MattJColes/feature-complete-bench/actions/runs/51060396663) | [Partial, 3/6 verified](https://github.com/MattJColes/feature-complete-bench/actions/runs/51087559674) | Shared transformer font, default font and SQL input dimensions. |

Both reports say `partially_verified`. Seven criteria verified, five
remained unverified and none failed. The [scoring rules](#scoring) exclude
partial results. With no qualifying changes, the false failure rate is
undefined. These selected reruns cannot replace the v0.23.0 score of 2/10.

### Replay of the original checks

Replaying the same eight failed assertions against their saved evidence
isolated the effect of #233. All eight failed with the previous matcher.
With the fix, the textbox assertion on #713 and five list item assertions
on #476 passed. Two font checks still failed on #476. One checked an
unrelated input and one expected a proportional font in the SQL output.
The replay changes no recorded verdict.

### Follow-up budget

All 174 indexed files from the two new reports matched their sizes and
SHA-256 digests. The reports recorded 166 model calls and estimated
US$0.2236 together. After the [earlier reserve](#evidence-and-budget),
that leaves about US$2.9628 of the US$25 allowance. Actual billing is
unknown. The replay used no model calls.
