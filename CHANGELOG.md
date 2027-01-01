# Changelog

## [0.26.1](https://github.com/MattJColes/feature-complete/compare/v0.26.0...v0.26.1) (2027-01-01)


### Bug Fixes

* **agent:** leave ui attempt evidence for the step that records it ([a1b1580](https://github.com/MattJColes/feature-complete/commit/a1b1580674660d8f17a9adb255b3b31f7a65025234522c76740279979515ffe2))
* **artifact:** accept failed-redaction items, reject forged V1, tighten media checks ([91402e0](https://github.com/MattJColes/feature-complete/commit/91402e0ca1316099d64794d99f4b0afb6d42e24f6d4ac8668f266c0e9a7bd32d))
* **artifact:** accept fileless failed-redaction items, refuse forged V1 ([12f5b26](https://github.com/MattJColes/feature-complete/commit/12f5b265a1bce5da131aab8aa72881fc790999a29760a64452bf2bd854bb3582))
* **artifact:** fail closed when XML-declared text cannot be parsed ([e094352](https://github.com/MattJColes/feature-complete/commit/e0943521d23245fa2645dfb8230cdfdf1bd15d2d7587883cfe7487a882312e90))
* **artifact:** harden failed-item checks, XML sniffing and file cap ([9583468](https://github.com/MattJColes/feature-complete/commit/95834684392e510fb9d606c6be37dbe944d8d46b1bab71487b5a6b4f3f562da5))
* **capture:** bound zip expansion; check imports before reading; prune work trees ([fa0e92a](https://github.com/MattJColes/feature-complete/commit/fa0e92a796827df97e511998a5cf386919b10ccbf4169c1e7d1de235380d93bc))
* **capture:** truncate the torn journal tail only after parsing ([aa10aef](https://github.com/MattJColes/feature-complete/commit/aa10aefa9b8cf650ca515b4cdc36eaa1283c0ca0e946428738b5d27ee08b2bdc))
* **contract:** accept newer-minor expected fields, guard Duration overflow ([3edde3f](https://github.com/MattJColes/feature-complete/commit/3edde3fb6ff89c99833a92fb65c0f9473eda10824a0c66367bf4077e550540ec))
* **contract:** accept newer-minor expected fields, guard Duration overflow, share RulesVersion ([8639aba](https://github.com/MattJColes/feature-complete/commit/8639abac4b19a414645eb4cbb7cc743a3d51d12d02a03f59d5a83c6ceea13b17))
* **deps:** redact the gateway log body before cutting it to the cap ([859af76](https://github.com/MattJColes/feature-complete/commit/859af76bc985b966043f0cc120a759ebcf294050e5344bc9a6aaad5178d94dee))
* **featuremap:** keep section headings out of bodies and fenced blocks out of IDs and routes ([9396ff5](https://github.com/MattJColes/feature-complete/commit/9396ff5c3d5735410f731eb0267fbe8074bd84c377667420485dac51dd4b1ade))
* **host:** cap cumulative GitHub pagination bytes ([84e7870](https://github.com/MattJColes/feature-complete/commit/84e7870c70111625807bf6484c3ae888d96a06bb4d5f4b50d047f22ece960196))
* **host:** corrections follow the configured post identity ([89d7e58](https://github.com/MattJColes/feature-complete/commit/89d7e584abb0b1628392407efc18ea29d85de35b7abb99dc9230bed278d395dd))
* **host:** corrections identity, pages cap, scaffold names, upload causes ([0822e17](https://github.com/MattJColes/feature-complete/commit/0822e175d39dbf09ad4786c442479efcfdfb5d885bc800f4fd6e2df75211d76c))
* **host:** drop the dead post-job branch from the correction origin check ([27ff7fc](https://github.com/MattJColes/feature-complete/commit/27ff7fcfb140026f8542d559a64ef227ea4b565013ad8e8491a20275813d0a09))
* **host:** fit the cut note inside the comment cap; document provider guard ([0c7fbd1](https://github.com/MattJColes/feature-complete/commit/0c7fbd172527f9e7a080fc433e0fbc1e020a45fddb23021758679333756cee4e))
* **host:** fix comment login on 403, refuse app corrections, validate ports ([baec65e](https://github.com/MattJColes/feature-complete/commit/baec65e7857f0fcc04e53c743478a26087c0fbdc4736683e0e6169c0a72e6ece))
* **host:** guard --pr provider, cap criteria comments, refuse bad config ([e124d4c](https://github.com/MattJColes/feature-complete/commit/e124d4c5cfcb6c8d9fbaf2f1888ca97cd0d745649131e6c04b72d28e2f14afd8))
* **host:** guard --pr provider, cap criteria comments, refuse bad config ([24c9018](https://github.com/MattJColes/feature-complete/commit/24c9018bcd60f2ccf47e0efe4cdd991867801c28bb7e5414d10964a377abdf05))
* **host:** keep the SDK cause on evidence upload failures ([609d2b1](https://github.com/MattJColes/feature-complete/commit/609d2b1e0f5e024548806bb83d0068e8dcb0173ed938626bcc957ab4ef460896))
* **host:** limit the 403 login fallback to GitHub Actions; test valid ports ([a30896f](https://github.com/MattJColes/feature-complete/commit/a30896ff28901ad2f299854d6d33fc99d9dad3452d28f9407510c5e11ec004c9))
* **host:** validate compose service names before drafting a manifest ([8ef0dc4](https://github.com/MattJColes/feature-complete/commit/8ef0dc40c1992b36fab82b2319c47cbc786562a49747ee2ea4db7848ab0b013f))
* **live:** make doctor photo names and refused hosts consistent ([1d6bb78](https://github.com/MattJColes/feature-complete/commit/1d6bb78aef0b9a36b2f43602b27f3848e365808b5d550ad2b7848aeeb5c60e29))
* **runner:** bound app HTTP, keep outside calls in scope, lock browser logins ([03fd0ba](https://github.com/MattJColes/feature-complete/commit/03fd0ba28a0e7c29e8e76f2b43271360baac12a4ff2301e63f9a041fe6fac15f))
* **runner:** bound app HTTP, keep outside calls in scope, lock browser logins ([042d4db](https://github.com/MattJColes/feature-complete/commit/042d4db52cb58a70ec320627fba3809839652fde5d430fce0e3da6da3b4f8fc8))
* **runner:** make resume durable and bound evidence imports ([653007b](https://github.com/MattJColes/feature-complete/commit/653007bf0ec6bdeda1512741795f440598d60fb98d4c01e3deb7578929c5505e))
* **runner:** make resume durable and bound evidence imports ([e3734e9](https://github.com/MattJColes/feature-complete/commit/e3734e9f138f2bfbd436c50230a83ac2c3b8d4f8603ea16e12bc552fbb592cfb))
* **runner:** name the manifest's model on the request in liveOptions ([92a8c68](https://github.com/MattJColes/feature-complete/commit/92a8c6833755d828063ef29a8751e0f84a29f0cea8d1990f44b3b0dab9ea9379))
* **runner:** pass the manifest model to intent, hash sweep folders, fix feature map parsing ([0496387](https://github.com/MattJColes/feature-complete/commit/0496387c4e1627335d6cbb47647f5043ede467db74db7cddf661ee4f4d134f4d))
* **runner:** redact evidence alt text and defang forged markers in tool results ([753fd50](https://github.com/MattJColes/feature-complete/commit/753fd504ecbaa0a09e56eda235e30a83e4d170fc076ec33fa872119a49e5ab8f))
* **runtime:** wait for the helper's runtime before resumed workflows run ([d17ae29](https://github.com/MattJColes/feature-complete/commit/d17ae29d7b5352216f47e5269aad2ce565be33fe07dd853ce1416ce4ced54338))
* **sandbox:** check default compose files and multi-doc YAML, cap CLI output ([4be8ba5](https://github.com/MattJColes/feature-complete/commit/4be8ba5ef9d4e3f7686727bdb098ad58cacc8c61aa294d4d05a606103f0c25e2))
* **sandbox:** check only the default compose file and override compose loads ([5291382](https://github.com/MattJColes/feature-complete/commit/52913823c88ce0c65750d32ded72361efda5e7b1ae184ef096e4f7c789569926))
* **sandbox:** limit the build builder to the sandbox memory and cpus ([ef66ba9](https://github.com/MattJColes/feature-complete/commit/ef66ba9f04b2750cdea6a58c5da27e5b6b7d3ffdcd632526eb0d379b0b466e73))
* **sandbox:** refuse compose inputs that read outside the workspace ([bf0308a](https://github.com/MattJColes/feature-complete/commit/bf0308afe469aa19a0f9112850ad475ba8adc3de75063668c36d9b37e83eb878))
* **sandbox:** stop compose host reads, harden users and the builder ([fdbfece](https://github.com/MattJColes/feature-complete/commit/fdbfece6f04eb30551617f6d88240e32308db7636d51b32db944b42d2c2d8e68))
* **sandbox:** treat padded and plus-zero compose users as root ([9c5e65f](https://github.com/MattJColes/feature-complete/commit/9c5e65fc07bb01df219751f389f1be047ecd96ce3f8bfefb9d948f8f0aaa9925))
* **sandbox:** validate the browser container's run network IP ([4de0960](https://github.com/MattJColes/feature-complete/commit/4de0960b5b3bc596a7c5deda9461a6b65e72e38603bf3a82fb609c72aff8570d))
* **sweep:** give every route its own evidence folder ([c4e7e1e](https://github.com/MattJColes/feature-complete/commit/c4e7e1ec63ca84ef53bac35a5cf86d7ffefcc2d566812a2225e57e8d0cbbe80c))
* **tools:** defang forged markers in HTTP and shell errors too ([acd85a5](https://github.com/MattJColes/feature-complete/commit/acd85a56ef52c4c88c9d1d7cefddcaba971a514ebc7a9da36326439e9166afb4))
* **tools:** defang response headers and harden body cuts ([24d155f](https://github.com/MattJColes/feature-complete/commit/24d155f1596462a18364196a219a4a5212bb7b17df04c8135b3e6cc71a079344))
* **tools:** redact evidence alt text and defang results outside marker blocks ([918bfac](https://github.com/MattJColes/feature-complete/commit/918bfac2430628e66c7c03689b32194d80f4b33c3f24cc07225f23699e2c50cd))

## [0.26.0](https://github.com/MattJColes/feature-complete/compare/v0.25.0...v0.26.0) (2027-01-01)


### ⚠ BREAKING CHANGES

* require a checked correction receipt for selective runs
* bind verification to the expected observation in contract 5

### Features

* add the Azure DevOps forge adapter ([87ae327](https://github.com/MattJColes/feature-complete/commit/87ae3273174a3e1770760ef1b30524ee74107968372dbd7d1f53167f800baf86))
* add the Azure DevOps forge adapter ([30e22b5](https://github.com/MattJColes/feature-complete/commit/30e22b515b0a5bbc534c1c0d5abd7618543c46264296672d00e6765c0685617e))
* add the Gitea forge adapter ([986c088](https://github.com/MattJColes/feature-complete/commit/986c08822c51df7258ca56443cb256e8b9350fb24bdecd66b025df0dc2e6cfa5))
* add the Gitea forge adapter ([8e530f3](https://github.com/MattJColes/feature-complete/commit/8e530f31ce6377a232858c15db8b3acedd2d1b2bac045255441e5b4ce37e5a9a))
* authenticate correction workflow history and claim duplicate deliveries ([93a5501](https://github.com/MattJColes/feature-complete/commit/93a5501e55017e8bd5cbfb62a7bfe494c5f00598ff5896104a05fafbb35b396d))
* bind verification to the expected observation in contract 5 ([d4c85f5](https://github.com/MattJColes/feature-complete/commit/d4c85f569d7a1599be6beb1b56ad8a3b77c867383d0cb6bd6021c001e03ea0a3))
* bind writer corrections to independently checked inputs and evidence ([9234912](https://github.com/MattJColes/feature-complete/commit/9234912f99e3e5490fa36b38562355f00e0e9d07f8ab1165a7be94be290aa38a))
* bind writer corrections to independently checked inputs and evidence ([4620e4f](https://github.com/MattJColes/feature-complete/commit/4620e4f8b92861ad131204ee331feb8f4db43a29909045b7b77abd645970d7a0))
* claim GitHub correction comments without retrying delivery ([770184d](https://github.com/MattJColes/feature-complete/commit/770184dd503ae74718f72d684e4da794196f47b966f693cb62814a2ca8cfd425))
* compare numbered author corrections against trusted criteria ([6d8dfca](https://github.com/MattJColes/feature-complete/commit/6d8dfca7f487083840bdb7bdc6c5d2657b28198715f9a671b240cf2920ba7001))
* derive fresh checks only for author-corrected criteria ([6bcbd48](https://github.com/MattJColes/feature-complete/commit/6bcbd48b2048246d015805dbad9207b68eb2e7dad971ff7471a22084ba499615))
* derive fresh observations only for selected author corrections ([0c93cce](https://github.com/MattJColes/feature-complete/commit/0c93cce833b55d57d85d6694a14f00b0ba4f32517d60d2cd2fb358840839f153))
* exercise selected criteria and recheck retained proof ([022f17c](https://github.com/MattJColes/feature-complete/commit/022f17c232884ed072b2d6d686e25e932a738fb53b4fce68175a9eccdb83cb7b))
* preserve original evidence bounds and expiry across corrections ([fe1cc09](https://github.com/MattJColes/feature-complete/commit/fe1cc098338b8056a8461efb08ad6b8ea916613fedd2acf4b0fb7634da33552b))
* preserve original evidence bounds and expiry across corrections ([3d6d1a4](https://github.com/MattJColes/feature-complete/commit/3d6d1a4489efd392d3f65111fd5f8a875ef6a66ff3baf369928e306cbbd81e00))
* recheck the writer and prior GitHub post before corrections ([ffef578](https://github.com/MattJColes/feature-complete/commit/ffef578a8da39dc7781708aa8791f41cc686092ea6fd6d550f9336b2c718abb2))
* recheck the writer and prior GitHub post before corrections ([f79a6e3](https://github.com/MattJColes/feature-complete/commit/f79a6e31091482dad333f44a488a139a99b563a7f636cb5aafb4518084e08c6b))
* replay expected outcomes in both verdict stages ([b7b8384](https://github.com/MattJColes/feature-complete/commit/b7b83842797e20aa5274a98d24005273b13d5cc0ad9a416a84ff9e0e9b9443fa))
* replay retained evidence while exercising selected criteria ([e2fd43d](https://github.com/MattJColes/feature-complete/commit/e2fd43db7a1565802b2ffece213db8e46bd966220bb9d479e259490daecaee4f))
* require a checked correction receipt for selective runs ([2167678](https://github.com/MattJColes/feature-complete/commit/2167678ab2f4b85f8207f3d2f7e67f5e936ee124cddce026616d1e9294d71efc))
* select the latest trusted GitHub correction artifact and reject duplicate deliveries ([409ee2c](https://github.com/MattJColes/feature-complete/commit/409ee2c67faa3cf10db3526384e83ca312167fc1bf3fd808edb02f8c733654fb))
* validate prior evidence bundles for author corrections ([20ad07b](https://github.com/MattJColes/feature-complete/commit/20ad07b58e8fbf11a595177ff5c6f27bfa9f76024f315bf66d3aed41966e67f6))
* validate prior evidence for author corrections ([5fcc436](https://github.com/MattJColes/feature-complete/commit/5fcc436f4995e4459514cccc9675bbd5617200cddfe0a23721470d3e78b26b77))
* verify and publish writer corrections through trusted GitHub jobs ([c705997](https://github.com/MattJColes/feature-complete/commit/c705997221fe78e3ca806d34df2d3518050619cf4d498a40d13f2e1b88c175a5))
* verify and publish writer corrections through trusted GitHub jobs ([a292b3b](https://github.com/MattJColes/feature-complete/commit/a292b3b72c7037dd0a0edcae3621910ba19e46ee14bc4b0aa8f307cf7e98695d))
* verify saved assertions against the expected outcome ([59e0047](https://github.com/MattJColes/feature-complete/commit/59e004703175b938f7fd845c8c8672a6b8d1fc21719cbbe43f0e6eb5253cc79a))


### Bug Fixes

* align partial gates with verified outcome evidence and preserve older exports ([f6ba6ce](https://github.com/MattJColes/feature-complete/commit/f6ba6ced996eebf54da132aaba2daab25801123d028efa052fdf41840ae6fb5d))
* bind corrected proof to the recorded parent and exercised criteria ([f186ad6](https://github.com/MattJColes/feature-complete/commit/f186ad694760b88ace365fd6031514f28d5f957a060bc6064d568c84faf076f9))
* bind HTTP checks to request targets and separate shell arguments from output ([8f5074b](https://github.com/MattJColes/feature-complete/commit/8f5074b3c69c968b63dd871a367786bbbaf96ff9ccc26e1564dcf116be0b3a41))
* bound model calls and account for schema corrections ([b83e006](https://github.com/MattJColes/feature-complete/commit/b83e0065a2ef308493ed56eaa5b158d71947b00aaba5d04fa070bad81c12aa28))
* bound model requests and stop automatic POST retries ([1a7a3ca](https://github.com/MattJColes/feature-complete/commit/1a7a3cac5c521da0707d7fcb040c1c00ddc25f904d307f3e4395fb8dd71d0b25))
* build the matching runner image for Mac integration fixtures ([801b34c](https://github.com/MattJColes/feature-complete/commit/801b34ccc75c593c82ca1883676c2563d08d53b649e88ce68d37cf2bfe76effc))
* build the matching runner image for Mac integration fixtures ([14dce4c](https://github.com/MattJColes/feature-complete/commit/14dce4c0e47a56167bfefe60f91db8a42013e17d0382e04ce2b2473677128f5c))
* carry interrupted tools across fresh sandbox attempts ([aa61cd6](https://github.com/MattJColes/feature-complete/commit/aa61cd6b618cddd8345a0a7c097f4197fd603410c3a00432f18e2338fd50fca3))
* carry interrupted tools across fresh sandbox attempts ([774ed4e](https://github.com/MattJColes/feature-complete/commit/774ed4e970894341e76a84775045852a5baf7e6b1226ff3bc3fdd1b55fadb111))
* carry validated citations into the intent correction request ([3a9217f](https://github.com/MattJColes/feature-complete/commit/3a9217f139a3ef06ea71dc0eb6ae7c361734093098f3d0efdba1474aec833ef2))
* check author correction lists without dispatching unverified replay ([bc7dc0d](https://github.com/MattJColes/feature-complete/commit/bc7dc0d91bbc27676823c3fa7f14cd3c8fa69f24dbd59180682ae4976731754c))
* check command output without the invocation or exit marker ([04b9313](https://github.com/MattJColes/feature-complete/commit/04b931392c551e5f550d0aa6b34469652b7875c6bc73f79c799bd587b74bb6f7))
* check corrected reports against the approved edit and original proof ([3cff14e](https://github.com/MattJColes/feature-complete/commit/3cff14e0d1cb20f1a21cf450e817e18381dfa2e8f66e30e8e667c2a67e367ccc))
* check correction lists and refuse unverified selective replay ([c367899](https://github.com/MattJColes/feature-complete/commit/c3678998c43bd045598bf06ca13b4ff78e2cb82a9c9ba52edc67c5e6afbb2afc))
* check criteria permissions before reading the pull request ([3efe8b9](https://github.com/MattJColes/feature-complete/commit/3efe8b968980275c7be8845e7c83dfa50aa0e60a672aa9c5cf852d9cbf3dee57))
* **ci:** bind GitHub retries to unchanged verification inputs ([5853ed1](https://github.com/MattJColes/feature-complete/commit/5853ed11a8a5d0af524b34ab978f1235c2a16770cd4343070fa8d782c6768b5f))
* **ci:** bind restored verification state to the original inputs ([e55ba11](https://github.com/MattJColes/feature-complete/commit/e55ba1101c3ef4ef3e06ee3b7f13ca3d17ae16b46259da9ebe678e0b323671c5))
* **ci:** refuse orphaned evidence without the recovery database ([4e524ea](https://github.com/MattJColes/feature-complete/commit/4e524ea30c348e5fd81444e0f476873730c27f4b0cd89b0559741fe67bba54f6))
* **cli:** preserve saved runs when the request is missing ([1cf5198](https://github.com/MattJColes/feature-complete/commit/1cf51984952da5bb963882f857a8fdaba5d27bb2d86a71da692807e56d77ac5d))
* **cli:** recheck intent after pull request text changes ([e84a32f](https://github.com/MattJColes/feature-complete/commit/e84a32f07ae828a83a6f97c0cca2cf6661edadc563d771b91b5832e83727ab05))
* **cli:** recheck intent after pull request text changes ([8dadbc2](https://github.com/MattJColes/feature-complete/commit/8dadbc2eaa8cdd62f5f5097d186f29c1d5f62da6e6f77edb673b653a3610275a))
* count failed model attempts without inventing spend ([55dcf77](https://github.com/MattJColes/feature-complete/commit/55dcf7747395aa5ca72d221642add4f1a8ac890a3efc442402e3734e1ef17587))
* count model usage from stale attempts on recovery ([33bb77c](https://github.com/MattJColes/feature-complete/commit/33bb77c01647e1ae66b70aecb1a45a7e32e0474690c0ce275d426d15f0857efe))
* count recorded spend from abandoned attempts ([77665c2](https://github.com/MattJColes/feature-complete/commit/77665c23e9d0f310329b18c64c0ba922932259885fa06badec7a9789e72de971))
* count schema corrections and retain known model usage ([23f5f32](https://github.com/MattJColes/feature-complete/commit/23f5f32c6f4d1dab86101ff1d939bb1297d23e3e88094160205eca296a99a702))
* distinguish gateway startup from host reachability ([803a531](https://github.com/MattJColes/feature-complete/commit/803a53105ccd4ef9170e0f50fce90a0e4691f802ebaf774629eab6a343b2e5a5))
* distinguish invalid intent replies from dropped criteria ([59475d1](https://github.com/MattJColes/feature-complete/commit/59475d1916052130e103c686090fb75953717c991e484bd83c746838c2cde1af))
* exclude redaction markers from outcome proof ([bedf53e](https://github.com/MattJColes/feature-complete/commit/bedf53e940ab603c671011e92e0a2b37a6c0206ba347fe16db7367e63b94d032)), refs [#341](https://github.com/MattJColes/feature-complete/issues/341)
* explain partial results and verify both gate policies ([408b103](https://github.com/MattJColes/feature-complete/commit/408b1034079cd59806e7f500c1999ddbd67663aace48cb7c504f65f51e95bddb))
* explain partial results and verify both gate policies ([03b007d](https://github.com/MattJColes/feature-complete/commit/03b007d65010eeebd1d11e6f1064290024939fd97d6efab48cdbbb9ab0fec709))
* **github:** reject changes to PR text during context reads ([1451e7e](https://github.com/MattJColes/feature-complete/commit/1451e7e0969f490b76d99c83f93ccc271a7c016fc997e100dbd86be1aeac70e0)), refs [#302](https://github.com/MattJColes/feature-complete/issues/302)
* guide recovery after repeated browser and assertion errors ([69ea5c7](https://github.com/MattJColes/feature-complete/commit/69ea5c784cddcbb56dda440560f85e48c974cf6d391804dfbcec70057334f870))
* guide recovery after repeated browser and assertion errors ([86c9e9c](https://github.com/MattJColes/feature-complete/commit/86c9e9cd80fe3e4cb4eacfb7b93f6809bb916cfa2f013f26a25e222e0bb13b4c))
* limit absence proof to unredacted command output ([e3651b5](https://github.com/MattJColes/feature-complete/commit/e3651b5ec729435062d83231b60187f91b2f13723ad8fbfa1c6247bc96134336))
* limit reconciliation to unconfirmed summary delivery ([d05d6ad](https://github.com/MattJColes/feature-complete/commit/d05d6ad677415aa377c75da4fe9b7265f651ac713f3a35c6cb2a68249963919f))
* pin observed controls and preserve incompatible saved runs ([19167aa](https://github.com/MattJColes/feature-complete/commit/19167aa25ac4c546e707b7e9fb44e8fba7cd2a311bc00a29296cb27fc06b2d06))
* post a blocking GitLab status for non-runnable checks ([4b5a0d3](https://github.com/MattJColes/feature-complete/commit/4b5a0d302f62c584ee57abcb9fe8631cfb74115d5f70f155539e3f7c6da7efb8))
* post a blocking GitLab status for non-runnable checks ([bfcc673](https://github.com/MattJColes/feature-complete/commit/bfcc67391739b190cbeccc77ebc34204f210f15a45a6f596bda804e1fb71a856))
* preserve fractional cents in budget warnings ([16620a6](https://github.com/MattJColes/feature-complete/commit/16620a664cb731f1f80999522abc6b5a35aea06f0150dc7fb670e0ff30596a84))
* preserve fractional cents in budget warnings ([c232927](https://github.com/MattJColes/feature-complete/commit/c232927a2c14fea2ddccaa941a6bf281f8987a703e7cf1d255bfdf540e9f6ea9))
* preserve published evidence on completed workflow replay ([cdc68b4](https://github.com/MattJColes/feature-complete/commit/cdc68b40fc53be4db208f51e562d3203462bf4cc84f53aa24a48f2c65945809c))
* preserve saved runs with inconsistent request identity ([6c720b1](https://github.com/MattJColes/feature-complete/commit/6c720b14e767307521e237a93a562b16790c8997e5354c96a25126c06c39ac5d)), refs [#335](https://github.com/MattJColes/feature-complete/issues/335)
* preserve the prior evidence diagnostic for malformed reruns ([bf79cc9](https://github.com/MattJColes/feature-complete/commit/bf79cc9094935dffae2dcb75b7bce36cc0b65752132ddc926b7d3aea7806718a))
* preserve the remote workspace when Docker loses SSH ([5d4764c](https://github.com/MattJColes/feature-complete/commit/5d4764c7f5987e4a12fdbd9c07514a17b220c8642a2d908ced886d2e9ce497c0))
* preserve the remote workspace when Docker loses SSH ([a02e9e2](https://github.com/MattJColes/feature-complete/commit/a02e9e2e038a88c63f3a77259f7e8935c8fc1cfa957d3db7696472df848e89d3))
* reap sandboxes after the runner container is removed ([bfb57c7](https://github.com/MattJColes/feature-complete/commit/bfb57c73414aec3e2006799914a2860fffd73c926521d69a51dfc19049444abd))
* reap sandboxes after the runner container is removed ([fe133ab](https://github.com/MattJColes/feature-complete/commit/fe133ab58a00699db81d12377d88404d8a0dcba437aea2e9547345780992cd04))
* reconcile interrupted correction posts against the accepted check ([4068692](https://github.com/MattJColes/feature-complete/commit/4068692f83704155477503d164677da6c4ded79c2ccf3e0186515193848d73f6))
* reconcile interrupted correction posts against the accepted check ([77bbd17](https://github.com/MattJColes/feature-complete/commit/77bbd1778cf429a4e377ad699e0d7200de5bb8cc335fa344acdf2d46ba19e4f7))
* refuse corrections requiring redaction before model calls ([3f770ab](https://github.com/MattJColes/feature-complete/commit/3f770ab5c2378a0f436bcd2a7699b2d409d79a5f2151398912187f758a8aaf78))
* refuse missing retained proof and verify mixed runs across the host boundary ([800732f](https://github.com/MattJColes/feature-complete/commit/800732f2020bafd03d22e7aa7376f8a4380a17d6e1014ce1f00b87ffb568690f))
* refuse selective runs without verified prior evidence ([e48990b](https://github.com/MattJColes/feature-complete/commit/e48990bffe963e590b006a3ab694b5591045b5f9b0b9de0cea462437e68bb61b))
* refuse unbound reruns and select changed criteria ([82c2d8c](https://github.com/MattJColes/feature-complete/commit/82c2d8cd50d607638c27a4000f48cc090c28c2f23cfce6a00e6aa80e5ba19e08))
* refuse unsafe calls after an interrupted submission ([13025d8](https://github.com/MattJColes/feature-complete/commit/13025d80fcb34e0a887dfc1dba8a63f2a7e25dcc29d7269d5d72b1042e3c275f))
* refuse unsafe calls after an interrupted submission ([7b5aa0f](https://github.com/MattJColes/feature-complete/commit/7b5aa0ff49a8320921bff183fec5dbfb71380518f601b80b613a5800a8e83252))
* reject corrected reports that diverge from the approved edit or retained proof ([170b67c](https://github.com/MattJColes/feature-complete/commit/170b67cbd7b438a7215151571aa43096f28fbb0e621686d52c124772598916d6))
* reject corrections on surfaces disabled by the base manifest ([8f7e708](https://github.com/MattJColes/feature-complete/commit/8f7e7081df2d59148b300f12288459a9795d31303e1074c25448bde1d4b87b49))
* release the scripted model fixture listener ([9deba96](https://github.com/MattJColes/feature-complete/commit/9deba966dd2f37fc44f2fbd1baf396c17531a93cd015c8905d5504165057e51b))
* release the scripted model fixture listener ([e963d72](https://github.com/MattJColes/feature-complete/commit/e963d72d829bcb34b4db7626c5a4c5ac63e3620b3a572290532d96e8530cd4ce))
* remove anonymous volumes with the test registry ([edb2902](https://github.com/MattJColes/feature-complete/commit/edb2902ac9fa42753c49b35e73860374858c36a6cc0b809635f59e7df285085c))
* remove anonymous volumes with the test registry ([cdd77df](https://github.com/MattJColes/feature-complete/commit/cdd77df93251552a22d3b7d8ead6a61841ef44833cdaf03308b3c36ec675cf6c))
* require citations for generated assumptions ([5d9f270](https://github.com/MattJColes/feature-complete/commit/5d9f27009e8c970ef6f04abac7bf1e737f31f88d38050c6b93a31161ce54cbe9))
* require citations for generated assumptions ([8a00ac9](https://github.com/MattJColes/feature-complete/commit/8a00ac956c61be8829c4b67430a3eec07d80ac3ef6908d676883ba9f646a5e81))
* require the expected process exit for transcript proof ([937b3a3](https://github.com/MattJColes/feature-complete/commit/937b3a3438ae205e6918cc980033231eae1393823b91820c8bd9599bb3f22449))
* resume stale parallel attempts in launch order ([de113f2](https://github.com/MattJColes/feature-complete/commit/de113f2e0ea05d14efb5c87fb35609e7ae1d116dc3c60824e37cb9f5fcff8d7f))
* resume stale parallel attempts in launch order ([0e2bf34](https://github.com/MattJColes/feature-complete/commit/0e2bf340a9b385c1fa86c003067efb4b23b9c510b27d4f2be4192c12ab803c1a)), refs [#395](https://github.com/MattJColes/feature-complete/issues/395)
* retain grounded citations and usage through intent retries ([1f48623](https://github.com/MattJColes/feature-complete/commit/1f48623de20f6d611b69e4e6aec49dc6a92830d97875e17025212196005c44bd))
* retain prior warnings when intent cannot satisfy its schema ([126bc2c](https://github.com/MattJColes/feature-complete/commit/126bc2cd7b40e911e6008f1cc09cfa6cd61c6ce20d9371aea822f0f7d0948fef))
* retain published evidence on completed workflow replay ([132cbe1](https://github.com/MattJColes/feature-complete/commit/132cbe1ac11a5cc2f99bd886ae78f8756d4f7c61559d216459dccf72781c599e))
* retain usage when intent fails schema validation ([8991270](https://github.com/MattJColes/feature-complete/commit/89912703aaa53d854bc18847e598da19d01a2f55e95ce536bcd6ac1d3516f4e2))
* reuse the Azure DevOps retry client ([4e9c9d3](https://github.com/MattJColes/feature-complete/commit/4e9c9d33d1f6bdebc6028f2c37aa935c950812384717e8c8fedfad4a8aacb15d))
* **sandbox:** bound each gateway and browser readiness dial ([9e6e9a3](https://github.com/MattJColes/feature-complete/commit/9e6e9a37ec0cab87575a8e791d7f3ae16da6b90da1d4dd75f57e78d0c3c86976))
* **sandbox:** bound each gateway and browser readiness dial ([5929c57](https://github.com/MattJColes/feature-complete/commit/5929c57f7c99d2d71ccfb27e14137047bb2e018008001d17aa90f12f44c133f0))
* **sandbox:** distinguish gateway reachability from startup ([a9ae76a](https://github.com/MattJColes/feature-complete/commit/a9ae76a8211f40243a91ef5e29078b18a64b610c3adb802d0e17958c2cee5356))
* **sandbox:** withhold command transcripts after client interruption ([c7ead68](https://github.com/MattJColes/feature-complete/commit/c7ead68bbf1809e77cf17c9c000b217d2245167c22bac675c7803f2d8371ac82))
* **sandbox:** withhold incomplete command output from transcripts ([93af4b9](https://github.com/MattJColes/feature-complete/commit/93af4b932bcb8f1b6674de6a2da32aedab82de30e453857bf82dc5d25e13c672))
* **sandbox:** withhold incomplete command transcripts ([f9d0de2](https://github.com/MattJColes/feature-complete/commit/f9d0de21b2182dfbd2691fde15917780c2009ae0e6cfaec7f68616a26a7afad9))
* show author edits alongside criterion sources ([cc03871](https://github.com/MattJColes/feature-complete/commit/cc0387162e58805ee0ead9050a432de51e6e712eeab9cc2488e3108e201e4824))
* show author edits alongside criterion sources ([5fc1005](https://github.com/MattJColes/feature-complete/commit/5fc10055876362d497bd8e86615ce07b2e13bfff9a16db52f8e602001cb336d6))
* start each sweep log window on the Docker clock ([fe17e14](https://github.com/MattJColes/feature-complete/commit/fe17e14ed0889996b1cb7bb5b194ad04348d89d8fa145242b7e6ffd6f8e4c784))
* start each sweep log window on the Docker clock ([8ad5e6e](https://github.com/MattJColes/feature-complete/commit/8ad5e6e8df13b5a339bd7ede1061f4394972931213f70cf3bdd6e2334373760d))
* **tests:** respect runner placement in Docker fixtures ([183307f](https://github.com/MattJColes/feature-complete/commit/183307f6b97625267b2f736c891703c3416f2b85220127cf403fce714fd1c6c9))
* **tests:** respect runner placement in Docker fixtures ([016581f](https://github.com/MattJColes/feature-complete/commit/016581f7978ae76150669891b7d2dc687988944a50360a1304efad6e8bfcfc71))
* **tests:** use the pinned BusyBox image for shell fixtures ([5736344](https://github.com/MattJColes/feature-complete/commit/5736344305c86f31d76a6b9a7a1142d33d4c5339d8b841ecffaaf384e258817a))
* tighten Gitea context validation and re-read checks ([dda02e1](https://github.com/MattJColes/feature-complete/commit/dda02e1a14f608bf2e6c2bf04793fed4d9a3a631327f02ca9054df6c39b348df))
* use pinned BusyBox for command and worker fixtures ([41f6659](https://github.com/MattJColes/feature-complete/commit/41f665907d18857901cd4472205a742aaccbdd70d872ac82fc7fe603d1073ae3))
* **verdict:** count runtime errors only within valid evidence windows ([a873a86](https://github.com/MattJColes/feature-complete/commit/a873a8607b4620b04428ee1841a038dd79b375c1a93cb3f513aea00c51ea2360))
* **verdict:** count runtime errors only within valid evidence windows ([166de7c](https://github.com/MattJColes/feature-complete/commit/166de7cd6395bd408708daab7c17e48591a9247d873b15c4550c0341e451a7e7))

## [0.25.0](https://github.com/MattJColes/feature-complete/compare/v0.24.4...v0.25.0) (2026-12-23)


### Features

* allow bounded parallel criteria in the base manifest ([a84e889](https://github.com/MattJColes/feature-complete/commit/a84e889fb59255dadb34eca5287e95beb3daeb5cb0c8b2374e4ed1cd55cb7b70))
* allow bounded parallel criteria in the base manifest ([66d33b6](https://github.com/MattJColes/feature-complete/commit/66d33b6365f3efdfd5258446869df2256668b7bc550d2c89d15471822f4c61bf))
* bound parallel criteria and drain attempts in report order ([ba53e8a](https://github.com/MattJColes/feature-complete/commit/ba53e8addd67ecb005d49e3e338e4a162bb9d1b6ae5e1aa1aaf6277db238fa39))
* bound parallel criteria and drain attempts in report order ([8f41f96](https://github.com/MattJColes/feature-complete/commit/8f41f9628d267f2a0cf333315e361ea007ff7f1c9e62b51d498c988a679135ad))
* guide CLI worker checks with job completion evidence ([93357f0](https://github.com/MattJColes/feature-complete/commit/93357f0c486e485374f60dd129b52922d03b83606497d7a9b66058b4e15f6626))
* guide CLI worker checks with job completion evidence ([4b5ff14](https://github.com/MattJColes/feature-complete/commit/4b5ff1448c45671367d2ad5eb1837375702354ad0b0501183f825bc08bebae36))
* isolate criterion attempts across independent app sessions ([1600752](https://github.com/MattJColes/feature-complete/commit/16007522b618ff662c01e8aff64ff16de271ca29228e3d28ccdeb7081bd811a4))
* isolate criterion attempts across independent app sessions ([6e4f38a](https://github.com/MattJColes/feature-complete/commit/6e4f38ac3784c8a38a8f894a1ea6a93234283e692312ff14556201a51f02898a))
* place the sandbox runner on a trusted remote Docker host ([a9fc1ff](https://github.com/MattJColes/feature-complete/commit/a9fc1ffce1e58b7294289e30d9ead46d9da053f798ced941b4fa088fcf982e54))
* place the sandbox runner on a trusted remote Docker host ([237aa22](https://github.com/MattJColes/feature-complete/commit/237aa225397907b1c7d1af10838ea0c47353159b62581ddfcccb2856c7d51e6b))
* relay one headed sandbox browser to a local VNC viewer ([7bc6018](https://github.com/MattJColes/feature-complete/commit/7bc6018f21731b3fa92f47252f4c80787bd1840a43350046cca9d79e0900b812))
* relay one headed sandbox browser to a local VNC viewer ([5b7e3fd](https://github.com/MattJColes/feature-complete/commit/5b7e3fd208f9059e3cb4dd3081a2e92d8daf659d22df804d7c17aed4b0b0fbd0))
* show evidence-backed test fixes as advisory text ([aacf413](https://github.com/MattJColes/feature-complete/commit/aacf41369aaaa6842e9e05da323ec2b21f0e02d5cc26d2a2a6b99a56965b01be))
* show evidence-backed test fixes as advisory text ([8358483](https://github.com/MattJColes/feature-complete/commit/8358483a61cdfa0a5fd3c5f2b3edf49d6b8af1ac3992b0ba98dab6c2f4f0e89d))


### Bug Fixes

* bound the remote workspace check and test Docker timeouts ([86051c7](https://github.com/MattJColes/feature-complete/commit/86051c7ffe82410b88ffbf8377a8820af332405580418789a07e21645c9a038e))
* preserve cancellation while waiting for a drive viewer ([6cccfba](https://github.com/MattJColes/feature-complete/commit/6cccfba582bff02afc68384ae18a363c7595e86614e1d524dfa81fa946f8deeb))
* reject misleading inner text evidence from form inputs ([68e45af](https://github.com/MattJColes/feature-complete/commit/68e45af65b669f3d0a0a56978f9967e9acf42a95b2b7e1c5585a0a4a99c2366b))
* reject misleading inner text evidence from form inputs ([2fa930a](https://github.com/MattJColes/feature-complete/commit/2fa930ac8deaac7996a473c374fcfb5ed83cbaed7ae4bba80f43836bc0aea7fd))
* require X authority for the sandbox viewer ([2c8acc1](https://github.com/MattJColes/feature-complete/commit/2c8acc13745e3a7ac8cfe65e154246b1a17a3d02da80d60e2ed5cf1d5a9fce11))

## [0.24.4](https://github.com/MattJColes/feature-complete/compare/v0.24.3...v0.24.4) (2026-12-23)


### Bug Fixes

* distinguish ambiguous browser targets with Playwright references ([47a7406](https://github.com/MattJColes/feature-complete/commit/47a7406be0878fe625d4ded4dd25fe91fc8b681bb274f7132bdbeed299c5b17e))
* distinguish ambiguous browser targets with Playwright references ([7eb0e71](https://github.com/MattJColes/feature-complete/commit/7eb0e71a42924f1fb4d2efa8d4bee66dcd36621d99398ca94de519a263164c9b))
* drain git archive padding before waiting for checkout ([fa1967f](https://github.com/MattJColes/feature-complete/commit/fa1967f96b79f857bfff06d9673b3b3cb8191f569eb7927fd1659e9b3cc43aae))
* drain git archive padding before waiting for checkout ([facb784](https://github.com/MattJColes/feature-complete/commit/facb7843930e6489aefc5d4ec30786c894e4036d0a622368fde0eba840efa6f6))
* guide the agent to inspect state by observed control role ([0a08b0d](https://github.com/MattJColes/feature-complete/commit/0a08b0d340f40abf12b7336ded69db9a32c7b211b3d3c4da91c15d4355d57788))
* guide the agent to inspect state by observed control role ([bf544b1](https://github.com/MattJColes/feature-complete/commit/bf544b154aab1a9a50c55690f1564ef6ae4abda1e782d0d68975b863b9e8590e))
* insert literal text into the focused editor without treating it as a key ([936ed08](https://github.com/MattJColes/feature-complete/commit/936ed082d2484b7ac4fa5a130969d4670da6647c53caa443074cd68e5a666613))
* insert literal text into the focused editor without treating it as a key ([710fa14](https://github.com/MattJColes/feature-complete/commit/710fa144fe86e061cad2d51136c8358c40eaaa8a5cd34c0e9f775f273f80c4ef))
* keep UI assertions scoped to the requested controls ([f1e5a23](https://github.com/MattJColes/feature-complete/commit/f1e5a23503fc480d25f877879b447abeeb74c29878a01377b1ee10bbb8ebed3d))
* keep UI assertions scoped to the requested controls ([a632107](https://github.com/MattJColes/feature-complete/commit/a6321072d164819cd5905a9ec145793668cfc6a03efa14d3a516361bf53a09cb))
* observe keyboard focus before interacting with a control ([1b57924](https://github.com/MattJColes/feature-complete/commit/1b57924bd3c9862ee197e3ac510b6bec6e95c62c529bb0fb466ae4d45411b1d7))
* observe keyboard focus before interacting with a control ([108211b](https://github.com/MattJColes/feature-complete/commit/108211b25e503ebb5ac96cfaebe54d28231758c925a0f4a928f54bd04d5bf980))
* observe textarea rows, placeholders and vertical overflow ([#242](https://github.com/MattJColes/feature-complete/issues/242)) ([35f5ed0](https://github.com/MattJColes/feature-complete/commit/35f5ed03786324ac20bdb8a4a23fdbd29bdc4380691a58702d80c61bbf3fec26))
* prompt for progress after three identical snapshots ([fc98ff4](https://github.com/MattJColes/feature-complete/commit/fc98ff4e96d6801320ea653adc8f6a78ef98442cab8a545b9e462e7f1a8cfe00))
* prompt for progress after three identical snapshots ([adba21b](https://github.com/MattJColes/feature-complete/commit/adba21bb59d5db3389fc142d3cde425f861cb1a3aa090e8637c4f0e050de421e))
* report tool error counts separately on exhausted attempts ([ac0afe3](https://github.com/MattJColes/feature-complete/commit/ac0afe37ed016aa941bf1692e79ebafc779a6feb855754c5017df40e9396c4ae))
* report tool error counts separately on exhausted attempts ([aaee722](https://github.com/MattJColes/feature-complete/commit/aaee72228104fb86e42c355cf04bbf5dc0f3f8a84d039dad23d91c3b9b5f4b3a))
* reserve the final criterion turn for an evidence-based proposal ([5fca3de](https://github.com/MattJColes/feature-complete/commit/5fca3de1bb344d2990d073c2a5c2f36a2fe3c0107baa89c22ba1505fbfe54e0e))
* reserve the final criterion turn for an evidence-based proposal ([a88ac38](https://github.com/MattJColes/feature-complete/commit/a88ac38190daa669dcb20b6e80e2e74a3bec9de86c468147238c8e014b5998f0))
* target plain snapshot text without guessing an ARIA role ([8756ccd](https://github.com/MattJColes/feature-complete/commit/8756ccd116ce7370f4ba8ef9cfa8b401d868538588197f31ef373d2954ab97ff))
* target plain snapshot text without guessing an ARIA role ([d40cfbb](https://github.com/MattJColes/feature-complete/commit/d40cfbb27bf4a6d80d3dc4d7967e0c1acde64040cf671192cb5fdb4734dd2dfb))
* upload a bounded in-memory fixture to a unique file input ([a2413c9](https://github.com/MattJColes/feature-complete/commit/a2413c90c4575fe7dca1f932ed5393bd2ef99b05c43ba4f8f3dc07beb8723bed))
* upload a bounded in-memory fixture to a unique file input ([302d673](https://github.com/MattJColes/feature-complete/commit/302d673fe5444f94d56d666504be16b3fcb116ffec6bbb647648e389edc7b6b4))

## [0.24.3](https://github.com/MattJColes/feature-complete/compare/v0.24.2...v0.24.3) (2026-12-22)


### Bug Fixes

* match displayed textbox and list item values in snapshots ([ff25fd1](https://github.com/MattJColes/feature-complete/commit/ff25fd19e751ce27b671717e04b5f4570914fc7e7519bc80ea975c66248a431a))
* match displayed textbox and list item values in snapshots ([a3d1ae6](https://github.com/MattJColes/feature-complete/commit/a3d1ae6a368a6134ffdb7d8b4e1ce6baf2af837e12b69e21bb82505f69209d6b))
* sync lgtmaybe redaction, comment and GitHub diff handling ([edbd0ae](https://github.com/MattJColes/feature-complete/commit/edbd0aeb004e917c38951da0eca60612385f3c67f27382c030e22beddd22c63a))
* sync lgtmaybe redaction, comment and GitHub diff handling ([4f43f9c](https://github.com/MattJColes/feature-complete/commit/4f43f9c5610070983ed953b5dfa0761ed50dc1ba02b9ca596e52c32fe5722d84))

## [0.24.2](https://github.com/MattJColes/feature-complete/compare/v0.24.1...v0.24.2) (2026-12-22)


### Bug Fixes

* validate probe evidence before publishing findings ([#217](https://github.com/MattJColes/feature-complete/issues/217)) ([fe3fc92](https://github.com/MattJColes/feature-complete/commit/fe3fc92df706a26686638daaf0bc74383958601f3fadcede15ac10ee8ed240bf))

## [0.24.1](https://github.com/MattJColes/feature-complete/compare/v0.24.0...v0.24.1) (2026-12-22)


### Bug Fixes

* run unmapped new tests in the mutation check ([45d5941](https://github.com/MattJColes/feature-complete/commit/45d59418eba4ba3b934c41de48af5c4e9d2cccc67c24207cab7bb83df5a06118))

## [0.24.0](https://github.com/MattJColes/feature-complete/compare/v0.23.0...v0.24.0) (2026-12-22)


### Features

* show exclusions and skipped checks in security reports ([#212](https://github.com/MattJColes/feature-complete/issues/212)) ([12a0de9](https://github.com/MattJColes/feature-complete/commit/12a0de94d31477c943535acad1a640267ca228b0accc8eefc197d22b78ccb0ca))
* show the mutation score in the report and recount it in the post job ([#210](https://github.com/MattJColes/feature-complete/issues/210)) ([d3b1dc0](https://github.com/MattJColes/feature-complete/commit/d3b1dc077c70dd0e2f85417c238c7e51464fb18393a01daef5c7ececb808b8f5))

## [0.23.0](https://github.com/MattJColes/feature-complete/compare/v0.22.0...v0.23.0) (2026-12-22)


### Features

* pin the mutation tools image by digest ([a10d809](https://github.com/MattJColes/feature-complete/commit/a10d8098ed55cb0c4b056d361be944f6121d4bc47035b5318f0359315dbbff9b))
* pin the mutation tools image by digest ([3be37ff](https://github.com/MattJColes/feature-complete/commit/3be37ff7c2761c5756537389851dfdf00adf10d5ab1c9aef7ca14e3d3c69a111))
* preserve exclusions and skipped checks in contract 4.4 results ([#202](https://github.com/MattJColes/feature-complete/issues/202)) ([bb3a087](https://github.com/MattJColes/feature-complete/commit/bb3a0879a04bbb0b065da5864246f0019474d952c9cb1c0b39d5ab442ce67341))
* read lgtmaybe's risk level from its summary on the head ([#206](https://github.com/MattJColes/feature-complete/issues/206)) ([334de20](https://github.com/MattJColes/feature-complete/commit/334de206081c5bdb5988dcb9eac7ce1af623c168fb6706648409c9faec518bec))
* run the mutation check on changed Python lines ([#199](https://github.com/MattJColes/feature-complete/issues/199)) ([f9cc384](https://github.com/MattJColes/feature-complete/commit/f9cc3847f245ae21472fb76eb89854b268cd31c4bf66f74cf5ee082d340d6e65))
* run the mutation check on changed TypeScript and JavaScript lines ([#203](https://github.com/MattJColes/feature-complete/issues/203)) ([531b568](https://github.com/MattJColes/feature-complete/commit/531b56879dfca16f24736d706ea23aac95886477d7ffa4df94735848d5422994))


### Bug Fixes

* assert recorded browser element properties and tab titles ([49c0c35](https://github.com/MattJColes/feature-complete/commit/49c0c355cc83347c4ba7a136cbbe9eb08ec17d44b60502a2c20e4c115a02c17b))
* assert recorded browser element properties and tab titles ([f9417cf](https://github.com/MattJColes/feature-complete/commit/f9417cf7ff817968b8ff121a51a757ebf858b0632ced0a17f702004fb0821ed4))
* drag and drop between browser targets ([#204](https://github.com/MattJColes/feature-complete/issues/204)) ([e128514](https://github.com/MattJColes/feature-complete/commit/e128514887c56f493d1ae10d699b29ac208747e1693c529eb0410c3799f2bbca))
* hover over browser targets without clicking ([d18d22e](https://github.com/MattJColes/feature-complete/commit/d18d22ed43e71a41dce90a1090b470b02340d80d67734c4f3f32b6d4403cdbf6))
* pin patched mutation dependencies and refresh the offline pytest fixture ([#205](https://github.com/MattJColes/feature-complete/issues/205)) ([64dbaeb](https://github.com/MattJColes/feature-complete/commit/64dbaeba04316d3c86e1d884501991d3fef68426e0622f0870ea6a3ba1fe056a))

## [0.22.0](https://github.com/MattJColes/feature-complete/compare/v0.21.0...v0.22.0) (2026-12-22)


### Features

* add the mutation trigger, manifest block and contract 4.3 ([#190](https://github.com/MattJColes/feature-complete/issues/190)) ([31566bf](https://github.com/MattJColes/feature-complete/commit/31566bf5fb2a5034e1dc6ce9b2e3e632a6acbcd6477646612412529e61d68a29))
* run each mutant as a durable step within the run's budget ([#198](https://github.com/MattJColes/feature-complete/issues/198)) ([940c538](https://github.com/MattJColes/feature-complete/commit/940c538fd0435adfabe765e23cf36707c8f6bca5cc8760a6057ad83eb196fb1b))
* run the mutation check on changed Go lines ([#196](https://github.com/MattJColes/feature-complete/issues/196)) ([8e01269](https://github.com/MattJColes/feature-complete/commit/8e012695f024345f21265dabcb144bb5ce829d4e4f3751fc00b3b4ae81c40157))
* ship the mutation tools in an image pinned by digest ([#194](https://github.com/MattJColes/feature-complete/issues/194)) ([47b5263](https://github.com/MattJColes/feature-complete/commit/47b5263489c135bd48fc4d82629aa213cf022c10fe894d29f7b0b209db8cc8bf))


### Bug Fixes

* **examples:** stamp the example events with contract 4.3 ([316c9f1](https://github.com/MattJColes/feature-complete/commit/316c9f15ab288b39a93450b26314bf7e6082df326b41cc4014c45adf7c7a5e47))
* **examples:** stamp the example events with contract 4.3 ([18eda24](https://github.com/MattJColes/feature-complete/commit/18eda247bfe401a0232192025c671c3025a99986e7ea1e8cfee07dfb166fe45e))

## [0.21.0](https://github.com/MattJColes/feature-complete/compare/v0.20.1...v0.21.0) (2026-12-21)


### Features

* **test-audit:** forward check for edited and deleted tests ([8b4237a](https://github.com/MattJColes/feature-complete/commit/8b4237a60a96402093fa6ffa8479079a1d4d89e327d10e650cf046a99f12f32a))
* **test-audit:** forward check for edited and deleted tests ([fcf2b28](https://github.com/MattJColes/feature-complete/commit/fcf2b286b270a3c9559fd88ef77a1dce57809fd6140494dbab2d8d2d5e4cb650))


### Bug Fixes

* **test-audit:** build total.go in the forward check fixtures ([aa39f1b](https://github.com/MattJColes/feature-complete/commit/aa39f1b65ee4a662277e0e323e2d98e6ef62eebc5fbbf05e7fa7bb2ab625e2c7))

## [0.20.1](https://github.com/MattJColes/feature-complete/compare/v0.20.0...v0.20.1) (2026-12-20)


### Bug Fixes

* keep generated JSON and XML examples paired ([1aea90b](https://github.com/MattJColes/feature-complete/commit/1aea90b16084bf6d42e5918f311fa362ef818b3d95fbb553abb9884f51d63e40))
* keep generated JSON and XML examples paired ([b6248c9](https://github.com/MattJColes/feature-complete/commit/b6248c9b348e03b65d3ca54798632a95b5ecc384d35559786e2678e2543dc77f))
* scope browser assertions to converter output ([0411ea8](https://github.com/MattJColes/feature-complete/commit/0411ea88ee1fd697a6887a21f011e23ce1ea854850e0b6fc4f2703fe62c5f555))
* scope browser assertions to converter output ([308a1b6](https://github.com/MattJColes/feature-complete/commit/308a1b6ce4c3b7c5a5e7e0eda8f50f2f804f776f26d9dd813665a4178a27b889))

## [0.20.0](https://github.com/MattJColes/feature-complete/compare/v0.19.5...v0.20.0) (2026-12-20)


### Features

* post bot-owned GitLab notes and commit statuses ([927e4de](https://github.com/MattJColes/feature-complete/commit/927e4deae7980ab324c127574c3480c7d0c44fb4575aa3a9d4c50346bc8d7ce0))
* post bot-owned GitLab notes and commit statuses ([2b12ee9](https://github.com/MattJColes/feature-complete/commit/2b12ee9a7460596947cc459321c4da2e1195482599e3a6330330ba0ef0e353f7))
* preserve manual feature map entries during refresh ([c2a21c1](https://github.com/MattJColes/feature-complete/commit/c2a21c1c659ea64de48b0dce1c1d0866b95d42b074b68c55781a919acdf00cff))
* preserve manual feature map entries during refresh ([20708e6](https://github.com/MattJColes/feature-complete/commit/20708e6d437899b02791c66f12e040327c6a5737d7921ee493647323b10d4566))
* propose feature map updates from the default branch ([c3451d9](https://github.com/MattJColes/feature-complete/commit/c3451d937bf6673041756d01422b8fab9485656091f0d139cef2b46e40f604cf))
* propose feature map updates from the default branch ([215ef30](https://github.com/MattJColes/feature-complete/commit/215ef30afffa1f9fadbec88d9835b3278eb5edf9d3fca42770944fc9b9a9270e))
* read GitLab merge request context at a stable revision ([0687bf5](https://github.com/MattJColes/feature-complete/commit/0687bf5a9bba5316d252d57299745e796aa682a40fdded0932e2255c2e591a62))
* read GitLab merge request context at a stable revision ([f819184](https://github.com/MattJColes/feature-complete/commit/f8191847f10aef4808304651ab05b73751609e07254651b506ef7dd4a1fa9255))
* report passive response redaction coverage in the sweep ([04143ba](https://github.com/MattJColes/feature-complete/commit/04143ba090cd58f8346fb322f2bfef07c8216456ebe0ae01b9172a91f0aab82e))
* report passive response redaction coverage in the sweep ([e5c914b](https://github.com/MattJColes/feature-complete/commit/e5c914b853a167c32c67a696d8ea2ad11cfed3167b4fbe6b839365cf04357cc8))
* upload validated GitLab previews and photos ([2e4b5d3](https://github.com/MattJColes/feature-complete/commit/2e4b5d396a3c0f2aa8b489135f393a024e2a0e527b9735fecdd3035fba956e44))
* upload validated GitLab previews and photos ([9017c69](https://github.com/MattJColes/feature-complete/commit/9017c69cc2b9bda377e0b5d5fa8c453fe267adaeb9b9231f06ec6144086d44de))
* verify and publish GitLab merge requests in separate jobs ([2464efc](https://github.com/MattJColes/feature-complete/commit/2464efc6edeeca5b4f7bcc4fe353f3fef400bb9b0c08306b4310dd2b5337a363))
* verify and publish GitLab merge requests in separate jobs ([c38853c](https://github.com/MattJColes/feature-complete/commit/c38853ca39f7956e1fb23449d147bf8762888f44f52ec7fb2d17e8cf7d00003d))


### Bug Fixes

* distinguish UI prerequisites from promised controls ([204d8d1](https://github.com/MattJColes/feature-complete/commit/204d8d1be9506592ae8b4e7ae2cc2d54a8bf31843b81d0e0fd5f96f83bdafef1))
* distinguish UI prerequisites from promised controls ([7b7233d](https://github.com/MattJColes/feature-complete/commit/7b7233df938a05ea56e32ec3943858a65f7c5a424be03f4b1199189ae40265e6))
* match displayed JSON in quoted browser snapshots ([957813c](https://github.com/MattJColes/feature-complete/commit/957813cfecde161cb13ba1159300e928439814232f34116f2226632f5ce68f88))
* match displayed JSON in quoted browser snapshots ([d819a1a](https://github.com/MattJColes/feature-complete/commit/d819a1a845b45bd1fac06b9a6890c9f72ca1912dc89d0d9232fc5979ebeac6be))
* reject script body searches as evidence of UI behaviour ([2a8db17](https://github.com/MattJColes/feature-complete/commit/2a8db17631852aa9cdcbd5b2e04744e21a2530ad576512aa3e0230d36c86705f))
* reject script body searches as evidence of UI behaviour ([bd0dc10](https://github.com/MattJColes/feature-complete/commit/bd0dc10c460477a323887e94ad76870f0b4e256665ae4e0ecb1b3c07b735cd04))
* skip visual comparisons when a base checkout is missing ([34d6128](https://github.com/MattJColes/feature-complete/commit/34d61284adf3054724cae082ccde7be42f328112f722fd37407a77b292c13a13))
* skip visual comparisons when a base checkout is missing ([452143d](https://github.com/MattJColes/feature-complete/commit/452143d079e482e85d53f0add82871858e8d1f2e53e62f9c47feee3cd7f46abe))

## [0.19.5](https://github.com/MattJColes/feature-complete/compare/v0.19.4...v0.19.5) (2026-12-19)


### Bug Fixes

* check navigation against the recorded browser URL ([5829bbf](https://github.com/MattJColes/feature-complete/commit/5829bbfebde8968e94202536df88e6f90e52020f993b27f6376eb3bae0beb7e2))
* check navigation against the recorded browser URL ([ea4d8e5](https://github.com/MattJColes/feature-complete/commit/ea4d8e527d3d19361ca7451a1c9b98d1141a102cade5a8fc238067af26c219c3))
* reject malformed URL assertions before recording a check ([fe8d075](https://github.com/MattJColes/feature-complete/commit/fe8d0754a0e69e17e86faf207e5650ba2c691fb9e2ee54ece6eebf023f91b881))
* use a purple viewfinder badge on GitHub Marketplace ([dd13880](https://github.com/MattJColes/feature-complete/commit/dd1388046571d52d46adb56a971e041f70a174a301d3a52da765c31f2a438c81))

## [0.19.4](https://github.com/MattJColes/feature-complete/compare/v0.19.3...v0.19.4) (2026-12-19)


### Bug Fixes

* distinguish API assertions from setup and conflicting routes ([ec1e9f3](https://github.com/MattJColes/feature-complete/commit/ec1e9f3d5af53f151ce466db45f74565cbd3084599a2ec5b75c5c11c4358fcd5))
* end incomplete hunks at the next Git file header ([78d70fa](https://github.com/MattJColes/feature-complete/commit/78d70fa17286e94d5e8e225502843526996e0c3dce9efc8f89b602480eab7db8))
* only post inline findings on lines in the GitHub diff ([016ff9f](https://github.com/MattJColes/feature-complete/commit/016ff9f563276b18bfdd11026434eea481ac9fb96a699525b5647394ab3d4573))
* only post inline findings on lines in the GitHub diff ([da4dff8](https://github.com/MattJColes/feature-complete/commit/da4dff825138c4f2e85efa482a63d1ae5c5d0d859c882f5ff8c6c8ffe7735c48))
* require generated criteria to cover named API responses ([111040d](https://github.com/MattJColes/feature-complete/commit/111040dc982ea9df002d9243746c6980aef08ced70d866c172e8e65f83fd513f))
* require generated criteria to cover named API responses ([514c8bf](https://github.com/MattJColes/feature-complete/commit/514c8bf930d65bb04c8e1d682a0f61ab9c03dcfaaa4a293921b7da3ce2cf4ccc))
* reset sandbox data between acceptance criteria ([90800f9](https://github.com/MattJColes/feature-complete/commit/90800f98b274f7b2aa2bd996e68c46f8758d5b5b2d6ba6868309e1f27f3b2f31))
* reset sandbox data between acceptance criteria ([da08270](https://github.com/MattJColes/feature-complete/commit/da08270c3ffa4907ed2c26e5dbc7f1f93ff657ee92c4cee5bcae5b77c139b4e4))

## [0.19.3](https://github.com/MattJColes/feature-complete/compare/v0.19.2...v0.19.3) (2026-12-18)


### Bug Fixes

* post writer dispatches from a dependent job ([29da5a6](https://github.com/MattJColes/feature-complete/commit/29da5a6456cfe9d113a090618c928ece73f131df3b0741a05abf7bf4dc67e1df))
* post writer dispatches from a dependent job ([e9bfb15](https://github.com/MattJColes/feature-complete/commit/e9bfb151aedc6819ffd278aa88b6ee5ba815b1333068327f7fcb92e656aaec6e))

## [0.19.2](https://github.com/MattJColes/feature-complete/compare/v0.19.1...v0.19.2) (2026-12-18)


### Bug Fixes

* handle workflow-only verification and record phase two gate cases ([70267e8](https://github.com/MattJColes/feature-complete/commit/70267e8bddb7f0ffcca8ea7dca6b3c0d515c3436d160bf01a2de6ebd4040d0b8))
* handle workflow-only verification and record phase two gate cases ([39a689d](https://github.com/MattJColes/feature-complete/commit/39a689dbc29af0d663bc5fbdd1ba8200adf244cf8ef56c2150aa4c53ed009370))

## [0.19.1](https://github.com/MattJColes/feature-complete/compare/v0.19.0...v0.19.1) (2026-12-18)


### Bug Fixes

* recover interrupted attempts and verify invoices on pull requests ([471c842](https://github.com/MattJColes/feature-complete/commit/471c842bee0adfa38ba5942a0b817882f4427b6be6a77238d79d81f43d9e47a4))
* recover interrupted attempts and verify invoices on pull requests ([4947a26](https://github.com/MattJColes/feature-complete/commit/4947a2690e7f0272c03d13a0ac0b3c95a08668303c478dd040ac92c6dd5485bb))

## [0.19.0](https://github.com/MattJColes/feature-complete/compare/v0.18.0...v0.19.0) (2026-12-18)


### Features

* add a local github app identity broker for post jobs ([e692d25](https://github.com/MattJColes/feature-complete/commit/e692d25783b2f5c111d4c14b0f2ef41265d37f5b9552918dd8a2485b2fa44f45))

## [0.18.0](https://github.com/MattJColes/feature-complete/compare/v0.17.0...v0.18.0) (2026-12-18)


### Features

* dispatch writer-approved github verification with fork isolation ([72b9052](https://github.com/MattJColes/feature-complete/commit/72b905276796b4449438e649fd8f5f12251f05f9953dd5b63d6c6ab5cc79b3ab))

## [0.17.0](https://github.com/MattJColes/feature-complete/compare/v0.16.0...v0.17.0) (2026-12-18)


### Features

* report revert checks and weak tests on github ([03dfc1c](https://github.com/MattJColes/feature-complete/commit/03dfc1c2dd0dfe03f0bd9c3eef04e45acb740fabff9614218ed94ed07c28ca94))

## [0.16.0](https://github.com/MattJColes/feature-complete/compare/v0.15.0...v0.16.0) (2026-12-18)


### Features

* publish evidence to google cloud storage and azure blob ([5e85301](https://github.com/MattJColes/feature-complete/commit/5e85301cb5a9f95f1d313052adfadb8474ffc8cde01c0dfa3d150c80e08d8783))
* resume github verification from cached state and evidence ([cdd1874](https://github.com/MattJColes/feature-complete/commit/cdd187402ab8c704a0095120a98204b9a7f596e9e52f54bad50feccc55bfa768))
* run github jobs through the versioned composite action ([d8baf74](https://github.com/MattJColes/feature-complete/commit/d8baf7427d69edb7b7d0c61a63d831483ebc81c0d50fc6f3496135a010ba1a97))

## [0.15.0](https://github.com/MattJColes/feature-complete/compare/v0.14.0...v0.15.0) (2026-12-18)


### Features

* publish evidence to s3 and r2 with lifecycle checks ([4fab317](https://github.com/MattJColes/feature-complete/commit/4fab3174091ee79c20dbf589b85627f87ad86e03517a39041afdbef068d1f364))

## [0.14.0](https://github.com/MattJColes/feature-complete/compare/v0.13.0...v0.14.0) (2026-12-18)


### Features

* publish inline evidence to a public branch ([786f7fb](https://github.com/MattJColes/feature-complete/commit/786f7fb7ab45aefb84f116e9ef917e23718904e8f417785116a9547ca432c60d))

## [0.13.0](https://github.com/MattJColes/feature-complete/compare/v0.12.0...v0.13.0) (2026-12-18)


### Features

* publish rechecked github results from a trusted workflow ([bc2a58d](https://github.com/MattJColes/feature-complete/commit/bc2a58d4b781a07a7d64c0990c3df7ee3aeac8b60090f8d1885aa411bd0006a7))

## [0.12.0](https://github.com/MattJColes/feature-complete/compare/v0.11.0...v0.12.0) (2026-12-18)


### Features

* verify github pull requests in a read-only job ([7d8840e](https://github.com/MattJColes/feature-complete/commit/7d8840e4e704b56360f381403653d9b47468a6b9c82e9999778431fe902ca68f))

## [0.11.0](https://github.com/MattJColes/feature-complete/compare/v0.10.0...v0.11.0) (2026-12-18)


### Features

* verify github pull requests locally and post checked results ([e137c77](https://github.com/MattJColes/feature-complete/commit/e137c7794ea97c5b1defa1d1ca11c77cfa9c6578853414d581ee2b5f877c7fb2))
* verify github pull requests locally and post checked results ([2dcdf76](https://github.com/MattJColes/feature-complete/commit/2dcdf76659602d56943b636c8980c0f0adc943260c62bdaf750091907b6fdbc9))

## [0.10.0](https://github.com/MattJColes/feature-complete/compare/v0.9.0...v0.10.0) (2026-12-18)


### Features

* read and post pull request results through the github adapter ([3b866ed](https://github.com/MattJColes/feature-complete/commit/3b866ed2566c74297e0b57dcb46213f98ad440cc5d870686c08ab2dc08eaf58c))

## [0.9.0](https://github.com/MattJColes/feature-complete/compare/v0.8.0...v0.9.0) (2026-12-18)


### Features

* recheck the verdict and render trusted reports on the host ([f4ce7a1](https://github.com/MattJColes/feature-complete/commit/f4ce7a1c8a73649bad2d37aba79885d73f8cb012a7944ce5f08b368ed49153c4))

## [0.8.0](https://github.com/MattJColes/feature-complete/compare/v0.7.0...v0.8.0) (2026-12-18)


### Features

* record attempt windows and share runtime evidence readers ([be85d8d](https://github.com/MattJColes/feature-complete/commit/be85d8db406f44637c853509af5da26fd209606283db71369794d4a8bed872d0))

## [0.7.0](https://github.com/MattJColes/feature-complete/compare/v0.6.0...v0.7.0) (2026-12-17)


### Features

* validate run artifacts before the post job reads evidence ([2388a4d](https://github.com/MattJColes/feature-complete/commit/2388a4d973844d1aa831826f8613220158029abad3d43334dc538f668b185731))
* validate run artifacts before the post job reads evidence ([a2a50e5](https://github.com/MattJColes/feature-complete/commit/a2a50e5dc7d5687a4ff6928d74a9413da15f9a7a02e9677e4ecc6a21277d8b5b))

## [0.6.0](https://github.com/MattJColes/feature-complete/compare/v0.5.0...v0.6.0) (2026-12-17)


### Features

* draft outside replies through durable model steps ([d666c91](https://github.com/MattJColes/feature-complete/commit/d666c918fb0b2797bbdeb842506ff00697d2a99e0cc2d47bdfadcc95a6e58e1a))
* sign in with test tokens and version the run contract ([8484194](https://github.com/MattJColes/feature-complete/commit/8484194e93a286d67953887070c406a6efb06ededa4f5c1190b8b38922550544))
* verify cli-only apps and fulfil browser requests from fakes ([7f7bde7](https://github.com/MattJColes/feature-complete/commit/7f7bde7225a428b5992822785aee4dd2382c2f32b775ebeb246c6e87b3dca607))

## [0.5.0](https://github.com/MattJColes/feature-complete/compare/v0.4.1...v0.5.0) (2026-12-17)


### Features

* answer outside calls from fake files through fc-gateway ([1255e22](https://github.com/MattJColes/feature-complete/commit/1255e22cc1ac3c48c4e44ccf39011b5393cf293c38a2dce792bd085b610a453a))


### Bug Fixes

* allow time for a concurrent helper image import to finish ([11b3bab](https://github.com/MattJColes/feature-complete/commit/11b3bab875e5bb7bcd8f40e96ca17ea4f79bbd97b47fbc57d82cd268098adbc1))

## [0.4.1](https://github.com/MattJColes/feature-complete/compare/v0.4.0...v0.4.1) (2026-12-17)


### Bug Fixes

* commit notes sessions before sending the login redirect ([8288fbd](https://github.com/MattJColes/feature-complete/commit/8288fbd1715f44cd0c615ad2858f57106f9daac9c21498a588e3b7de980ed3e8))
* use native tools on macos when no sandbox is needed ([3170806](https://github.com/MattJColes/feature-complete/commit/317080666dd2e0b3b63da6756531ebdd7c11f0622f13423fe1ee16b31ca3955d))
* use native tools on macos when the sandbox is not needed ([4d589ba](https://github.com/MattJColes/feature-complete/commit/4d589bac0a00a5c4e0ce2bf127ed8a8f41b57b2ae72ef9b9ef73c5f1f821967b))

## [0.4.0](https://github.com/MattJColes/feature-complete/compare/v0.3.0...v0.4.0) (2026-12-17)


### Features

* join fc-runner's container to each run network ([7224ba9](https://github.com/MattJColes/feature-complete/commit/7224ba9db1596b07d39e3602d09ccfb3e1613a357780369da58f2ff744b5310a))
* run fc-runner in the release image on a mac ([3e79686](https://github.com/MattJColes/feature-complete/commit/3e7968630bd334cfbb20e5865af8de4ef884c1eab2fe602230b1fe6fb8f9bef1))
* run fc-runner in the release image on a mac ([5e2d67b](https://github.com/MattJColes/feature-complete/commit/5e2d67b440d4aaa095358d9f66e35dad1a86c9c3df6065a13a52733a6ec71897))

## [0.3.0](https://github.com/MattJColes/feature-complete/compare/v0.2.3...v0.3.0) (2026-12-17)


### Features

* draft a Dockerfile in fcx init when the repo has none ([d4ecda2](https://github.com/MattJColes/feature-complete/commit/d4ecda2969880e8b92b5f1d920bda93631f91f459f1208a5a7c7e03c0a0da0a2))
* draft a Dockerfile in fcx init when the repo has none ([b80e4e7](https://github.com/MattJColes/feature-complete/commit/b80e4e7609a5abacb126b7ca3103931fcd98fefdd241b2aacb2062bb56b2e3f5))

## [0.2.3](https://github.com/MattJColes/feature-complete/compare/v0.2.2...v0.2.3) (2026-12-17)


### Bug Fixes

* never draft a data store as the app in fcx init ([c8b90ce](https://github.com/MattJColes/feature-complete/commit/c8b90ce3ec5d83762760a99430348e5eddc0a0dd040c63c7bd2028a6bf9afe13))
* never draft a data store as the app in fcx init ([8dbc1fd](https://github.com/MattJColes/feature-complete/commit/8dbc1fd6adc8b7941d2ae615e087608db8e547b58b043cec45def1aa145b0cb3))

## [0.2.2](https://github.com/MattJColes/feature-complete/compare/v0.2.1...v0.2.2) (2026-12-17)


### Bug Fixes

* write the cask quarantine hook in the install steps dsl ([b4287b0](https://github.com/MattJColes/feature-complete/commit/b4287b004264465f2cf8603c9924afcafd85e351c764611132a6f7823380de15))
* write the cask quarantine hook in the install steps dsl ([3a58182](https://github.com/MattJColes/feature-complete/commit/3a58182ec7230af693d47c0be4e66fdc3fe481e8262eea9a66f5a222c8054449))

## [0.2.1](https://github.com/MattJColes/feature-complete/compare/v0.2.0...v0.2.1) (2026-12-17)


### Bug Fixes

* hand the homebrew tap token to the release workflow ([e779c61](https://github.com/MattJColes/feature-complete/commit/e779c61ff649b5eb781e8bdcea47f9f160b0c500a6e9f15835e65e7ab90e7ad8))
* hand the homebrew tap token to the release workflow ([292f625](https://github.com/MattJColes/feature-complete/commit/292f625390205a2939042d585486f36422ebf8ba453bf980ca7d057af7114bc1))

## [0.2.0](https://github.com/MattJColes/feature-complete/compare/v0.1.1...v0.2.0) (2026-12-17)


### Features

* add feature maps to the demo apps ([2d6fc4d](https://github.com/MattJColes/feature-complete/commit/2d6fc4d2047b639f66c558c4639e00b8273ca63ffe14ccc023771c79e6f6f0e5))


### Bug Fixes

* ask for a criterion per stated behaviour and only named routes ([6d17776](https://github.com/MattJColes/feature-complete/commit/6d17776989911c190a0c66c6f4ce6e1f9fac42aaf1762a628a9b47661e4c5f46))
* keep the head sweep when the base branch cannot boot ([3e7a327](https://github.com/MattJColes/feature-complete/commit/3e7a3275a55887e700593b55348174c144185064f45595ec5fe3650e32fdc2e1))
* keep the sweep going without base photos, add demo maps and sharpen the intent prompt ([7c86b5a](https://github.com/MattJColes/feature-complete/commit/7c86b5ac96a5e78f2b4bef1bf196c51e7eb53150bbea76b5dd3611b696c59d46))
* keep the test audit on a bad mapping reply and record http redirects ([b935e98](https://github.com/MattJColes/feature-complete/commit/b935e98e05363d3b4494b5332466d720da7c4e116883c17420fb876ecdb9f7a8))
* keep the test audit when the mapping reply never fits its schema ([054bbb6](https://github.com/MattJColes/feature-complete/commit/054bbb644c5115a8b9a7648e53d61a34ec5ad99b67176793e2042c18d6e548e0))
* record an http redirect instead of following it ([0dd9994](https://github.com/MattJColes/feature-complete/commit/0dd999412fbaf9180349a76eee1c54f2b8844d792bef3aab875754d6845176b0))

## [0.1.1](https://github.com/MattJColes/feature-complete/compare/v0.1.0...v0.1.1) (2026-12-16)


### Bug Fixes

* say what an attempt did when it runs out of turns or budget ([1608f54](https://github.com/MattJColes/feature-complete/commit/1608f546795042199ea3888b66632c147fa3e90a6b4630e957edc88da4175d9a))

## 0.1.0 (2026-12-16)


### Features

* add a hidden fc drive that checks what it can ([1bbbf5e](https://github.com/MattJColes/feature-complete/commit/1bbbf5e8518ad02eb8b0d27febcda94581627817d2bc06ff7243cb78a06d8a11))
* add fc criteria to run only the intent stage ([94781d7](https://github.com/MattJColes/feature-complete/commit/94781d77db029d1e483794bf51c8029571abb3ed3868127b7875c01f1fbcdc26))
* add fc doctor --no-boot and use it in the image test ([62f67c3](https://github.com/MattJColes/feature-complete/commit/62f67c3d6f415e10590eff4889f2e215f42b16a12665a20a7734a0a51f145694))
* add fc init and fc doctor ([fc3b5fc](https://github.com/MattJColes/feature-complete/commit/fc3b5fc224c7324de4c6320dcd96f92ab9e6fa9a796a92bf931bf1d8a6240d2f))
* add fc init and fc doctor (task 21) ([6687c24](https://github.com/MattJColes/feature-complete/commit/6687c2477b9648e07ea915b8e37afaece4520e319ad7dfecaeb85a46e994548a))
* add fc report to re-render a run folder ([361cd07](https://github.com/MattJColes/feature-complete/commit/361cd0744af6a4f01895c49b514dfc3d778042ec2898da2506b5ca9fb2e97309))
* add fc report, fc criteria and a hidden fc drive (task 23) ([b229bd9](https://github.com/MattJColes/feature-complete/commit/b229bd9ddcb32f9c9ae4e8296f7ee067c4c356f8d28c82116a5634acb1849bbd))
* add fc verify for a local change ([426acd1](https://github.com/MattJColes/feature-complete/commit/426acd1bedbe59b2536a0f369d0760fd7f04643d11fe408bb3c8cdaf8e0fd162))
* add fc verify for a local change (task 20a) ([963d9ba](https://github.com/MattJColes/feature-complete/commit/963d9ba471a9934fecf13a5b65f4a50d4833047c26cd7e0787564b819c539bf6))
* add Feature Map lint and the fc map init crawl (task 22) ([#38](https://github.com/MattJColes/feature-complete/issues/38)) ([57c664b](https://github.com/MattJColes/feature-complete/commit/57c664b2bc3c61934f59664f0adaea1a6f73235d0ac1f59642d3ae41dac26681))
* add the contract types, embedded schemas and validation ([dbf5a36](https://github.com/MattJColes/feature-complete/commit/dbf5a36bc34843c66e23606c566c5d2b976747fab0f44af9d32f87d47b947ad1))
* add the Go module, package layout and trust boundary test ([f53cc73](https://github.com/MattJColes/feature-complete/commit/f53cc73e713f1260560793b31f8002b3099977661434df0c3675d0921a63639c))
* add the notes demo app ([7a2f143](https://github.com/MattJColes/feature-complete/commit/7a2f1435d4a34a0bbe6080a8d00a3af9a1f7c07dba08b7c011242189a0437d10))
* add the shop demo app ([32997c3](https://github.com/MattJColes/feature-complete/commit/32997c3f57be52cd05215e43700356a3a3c2732965838a706523399c04ee40f3))
* add the shop demo app and show failed criteria first ([13f2387](https://github.com/MattJColes/feature-complete/commit/13f23876f10db9e8167a7cae3e71838b3a04b5d030d0491d04f836e0b8109c0b))
* apply verdict rules v1 as pure functions ([7aaa2ac](https://github.com/MattJColes/feature-complete/commit/7aaa2ac19b4ee785ac400bb1969a0b8610fe891ee7271f60b90de60d876ca7c3))
* apply verdict rules v1 as pure functions ([f2a7858](https://github.com/MattJColes/feature-complete/commit/f2a78583cc927e26584119660e3df65420eabde0d840b7c751b967deffae16c9))
* boot the app in a hardened Docker sandbox ([6c2285d](https://github.com/MattJColes/feature-complete/commit/6c2285d2327c0ed6f286103c3fc13b5568572feb0c040edf2eb575de1cd79017))
* boot the app in a hardened Docker sandbox ([52f105e](https://github.com/MattJColes/feature-complete/commit/52f105e3ceb1b1006146d47b525e7e10ece5b4ecde3450b76a1a961c6f167d84))
* boot the app in fc doctor and add fc map init ([43c72d4](https://github.com/MattJColes/feature-complete/commit/43c72d4ad452a26f7b8cd810aed7ba5e577c2c109991e8c94bb40950fbde5009))
* boot the app in fc doctor and add fc map init (task 20c) ([29e0ff3](https://github.com/MattJColes/feature-complete/commit/29e0ff32a92474c559e29df87ee9d8c8064485fd34ecd5fe9a8b43f23776fbae))
* build releases with GoReleaser and a runner image ([a2293c2](https://github.com/MattJColes/feature-complete/commit/a2293c28550e4df873df7487991fe122297ffaef0acf246d58349a083915cffd))
* build releases with GoReleaser and a runner image (task 24) ([0bc5ef7](https://github.com/MattJColes/feature-complete/commit/0bc5ef770b1ace7077ab725075fe3abf203689287c0310c57091c6428eb04713))
* classify the change and restate it as criteria ([51ea179](https://github.com/MattJColes/feature-complete/commit/51ea179b3cffa108be4506e6d0ce86916428a33e0ccb214f3028f10a3fca4314))
* classify the change and restate it as criteria (task 14) ([5896bf3](https://github.com/MattJColes/feature-complete/commit/5896bf334c48c7045ec46635fa90d85445c1dd2d475ab0c81cc9e606b2b3f9d7))
* **config:** load the manifest from the base branch and layer settings ([ddf26ad](https://github.com/MattJColes/feature-complete/commit/ddf26ad3971b5e93aae68193e0f5f1bb105a3ce9a4eeef8247a7449803629f19))
* contract types, embedded schemas and validation (MVP task 2) ([db61a7e](https://github.com/MattJColes/feature-complete/commit/db61a7e32ceca6f9c8510b2cd6b1aff6da3ec2602dc1aa8d8c05c5e8777becfe))
* **contract:** type the manifest and list schema problems by place ([892539c](https://github.com/MattJColes/feature-complete/commit/892539ca01bb5c6c470c09c00972de43e7c887a04c7266a4debb7b267fb86fc9))
* drive a locked, recorded browser in the sandbox ([3757121](https://github.com/MattJColes/feature-complete/commit/3757121a1e400486f915ad269dc3ab9843ae2c63d63fe4d39af18386a64aa550))
* drive a locked, recorded browser in the sandbox ([7c6bcea](https://github.com/MattJColes/feature-complete/commit/7c6bcea254ee46e9f8237ff39eb3c5c573520d26661cfa3746d0193d8a986be5))
* durable runtime on DBOS (MVP task 9) ([435c3e6](https://github.com/MattJColes/feature-complete/commit/435c3e614697711a4a755c0f8addc8e027cb175278acf8cdc7ce2da72a5e1324))
* **forge:** add the Gateway port, Supports* capabilities and a fake ([ef69269](https://github.com/MattJColes/feature-complete/commit/ef692694f015c026bb298feb2afd817229263acdc5c599187fa69b4e7de44f8c))
* Go module, both commands and the trust boundary test (MVP task 1) ([1974f59](https://github.com/MattJColes/feature-complete/commit/1974f59e4cae1bf35b87e3b7ff06b2fe04991f09c8eeeecfc0c3f28aef239150))
* launch fc-runner with an allowlisted environment (MVP task 8) ([5e3165e](https://github.com/MattJColes/feature-complete/commit/5e3165e8fbc9d8fc7e8cb35cf1180b0174f8b452ad6ac6f46f2140d5d94af3e3))
* **launch:** start fc-runner with an allowlisted environment ([abd05e2](https://github.com/MattJColes/feature-complete/commit/abd05e2958798fe2fe637832dd1a48bfe4582d755c0c90b22389b01747596483))
* load the manifest from the base branch (MVP task 6) ([7e6638e](https://github.com/MattJColes/feature-complete/commit/7e6638ec5dcb4f7cc1b2a02cdc1e6a186db1617a50d43c08ccee4aa16caa5c79))
* local forge, Gateway port and run key (MVP task 7) ([2836f7f](https://github.com/MattJColes/feature-complete/commit/2836f7fdae10636015040b3663658b3799417f36de2139b12d619496be3a8cd4))
* **local:** read a worktree as a change and derive its run key ([54345ca](https://github.com/MattJColes/feature-complete/commit/54345ca687599791f22bb24322c480f6828e4cd65ff990641337226d7ce8f1b6))
* port lgtmaybe injection defence with our marker families ([eccc30a](https://github.com/MattJColes/feature-complete/commit/eccc30adf897c4ed2266a170ffcd5b3ec58c80e14bb0185e3bb9687791af3968))
* port lgtmaybe injection defence with our marker families ([fbdd79b](https://github.com/MattJColes/feature-complete/commit/fbdd79b71c32b01afc3843a658f7a5f7c658623db512e279cad2ff3fc1895429))
* port lgtmaybe redaction to Go with byte-identical parity ([ea1eeeb](https://github.com/MattJColes/feature-complete/commit/ea1eeeb937efff95216886faaa28794ce33bc1b725cf195e9516999ec8635ebd))
* port lgtmaybe redaction to Go with fixture parity ([1d91d15](https://github.com/MattJColes/feature-complete/commit/1d91d1521c0ee27f35155567aa7db900f9eab64b50212b9f033c145eff2b3a87))
* print the agent, human and SARIF formats from fc verify ([fb0106a](https://github.com/MattJColes/feature-complete/commit/fb0106a8a6717a973e635c03e788ef20bc6f5b1a476915c26bca802d88c4a322))
* reach every model provider through one client port ([2609ae9](https://github.com/MattJColes/feature-complete/commit/2609ae97023874d7e76668357f81a2f36d5669aade5dcd37ac8b8ba67b8c4a2a))
* reach every model provider through one client port (MVP task 13) ([6c3b27e](https://github.com/MattJColes/feature-complete/commit/6c3b27e1d53cab08ec53d1fa601c2fc926746790af209c914d5dc4c6cd3c1211))
* render report.html as one offline file ([87e5e9b](https://github.com/MattJColes/feature-complete/commit/87e5e9b521ad15a80db636513d45d0ad03c76f57f629d20df490b86e3a4b1fda))
* render report.html as one offline file ([18f7efa](https://github.com/MattJColes/feature-complete/commit/18f7efaca0d50eda2f52eaf83539e7a2de17d40713a3fca1448486a76dea967c))
* render report.md and the JSON result ([873be91](https://github.com/MattJColes/feature-complete/commit/873be9160175eea0cc8c793de0258dd68c61c11cd0a40f3e51b34b48d7bcc05f))
* render report.md and the JSON result ([4f584e8](https://github.com/MattJColes/feature-complete/commit/4f584e8d5e22db242c013b370a6e597c7ed905f0128444d47e60a10d0426fb22))
* render SARIF 2.1.0, agent and human output ([cbfc2ea](https://github.com/MattJColes/feature-complete/commit/cbfc2ea96f0fef3f6495d5fe253ff282300694ee809c8343aeffb0c5430fae45))
* render SARIF 2.1.0, agent and human output ([71364fb](https://github.com/MattJColes/feature-complete/commit/71364fbd2a9db56c4daa4b2d0b7ade43c4efbc99590747869536b22c788f9bcf))
* run requests end to end with fc-runner run ([2bd6493](https://github.com/MattJColes/feature-complete/commit/2bd649364b1ef4334126c9374227fe19d846878d13097735bd50efce1eee32c6))
* run requests end to end with fc-runner run ([a9fad9d](https://github.com/MattJColes/feature-complete/commit/a9fad9d007ddd5b5a513c20393772ba8b90ab59c410e5e16ab3bcaac2e6a9e0d))
* **runner:** add the verdict stage, budget checks and spend estimate ([98965dd](https://github.com/MattJColes/feature-complete/commit/98965ddd5cb6affe2635df755546c69b902340195db125076b9817191c311766))
* **runner:** add the verdict stage, budget checks and spend estimate ([cc31e64](https://github.com/MattJColes/feature-complete/commit/cc31e64b10fee1d2c00ea0cbae7db58d25f06dbb3b36d8cb7c281e617c0ac2d2))
* **runner:** baseline sweep of touched pages and endpoints ([469998f](https://github.com/MattJColes/feature-complete/commit/469998fd9b67e4cddb39075cbdfcfe3e17abe4e00a27734b1c1de6c0356d0c49))
* **runner:** baseline sweep of touched pages and endpoints ([2cf378d](https://github.com/MattJColes/feature-complete/commit/2cf378d4bc57460b942a7369ea1b4abd50d9a3e106a3503857cbe3257b540d18))
* **runner:** durable criterion attempts with a sandbox epoch ([cbe480e](https://github.com/MattJColes/feature-complete/commit/cbe480e4fa5d4cdad65e4f4c0c3c00c056aa5527db980570b0bdca71837a8cae))
* **runner:** durable criterion attempts with a sandbox epoch ([0818a14](https://github.com/MattJColes/feature-complete/commit/0818a1492a8907ddec84343a31ec4a880222bf085b1bcc167a53aee559598067))
* **runner:** exercise loop and the http, shell, check and browser tools ([c06d849](https://github.com/MattJColes/feature-complete/commit/c06d849fa2042f14dbccdf36b140280958fb94af982c17339a8fc11e50c9d69b))
* **runner:** exercise loop and the http, shell, check and browser tools ([db841a5](https://github.com/MattJColes/feature-complete/commit/db841a544912f7d3688aec36c8c5808f0bb7404537bec70f4a6690117f60a41b))
* **runner:** find new tests and judge the revert check ([8fdd46a](https://github.com/MattJColes/feature-complete/commit/8fdd46a19c8c17f40e2f873d9f14a79e7ec2efbf10737e6b0e48ab0dd1c6c973))
* **runner:** find new tests and judge the revert check ([82f97a3](https://github.com/MattJColes/feature-complete/commit/82f97a306ede0ae9a68c46696fcf946fdbcdb6d3b4be789a29e4249eb0427e7d))
* **runner:** map new tests to criteria and flag weak tests ([a11c1b9](https://github.com/MattJColes/feature-complete/commit/a11c1b9b9b6270887eb84b23a19f357c9da0636d7f3b1fda76e5814346fafc30))
* **runner:** map new tests to criteria and flag weak tests ([0642ec5](https://github.com/MattJColes/feature-complete/commit/0642ec5d102bca5f83b6804f16124742b7c3be522a715b44113c1a2de9bcb21b))
* **runner:** run every stage under the budget and write the result ([c4386ab](https://github.com/MattJColes/feature-complete/commit/c4386ab76c88cf34f70bc4d6e26995f0d755d2dcf39ea6424a6c98065d0e9a89))
* **runner:** run every stage under the budget and write the result ([49a7daf](https://github.com/MattJColes/feature-complete/commit/49a7daf5e569ce3dd3de5fe32ed46cd214ff5abe9653d66f5ab2a2a6d8131560))
* **runner:** run the test audit and revert check in the sandbox ([1ac8877](https://github.com/MattJColes/feature-complete/commit/1ac8877a97edfe609d557f2ab7a8ef67bff593922318a6787601f14719e11d30))
* **runner:** run the test audit and revert check in the sandbox ([26d3d35](https://github.com/MattJColes/feature-complete/commit/26d3d359c4767cd9feabc48ccb052496aaf5a83d8862030971c339df38704da9))
* **runner:** the model judges visual changes against the criteria ([6babf9d](https://github.com/MattJColes/feature-complete/commit/6babf9d1847ad7ac2e6f6f8feb1edd9efe0849ce6201c6ae66033fe076a5b7aa))
* **runner:** the model judges visual changes against the criteria ([a57074f](https://github.com/MattJColes/feature-complete/commit/a57074f26a496c457962ff68fb113c29b6e5cc666dab33d6ebf4a51225dc2d67))
* **runner:** ui attempts, the playwright page and feature map entries ([d48bfe2](https://github.com/MattJColes/feature-complete/commit/d48bfe2e305b5c20cd3c4739cede5b25534fe044ed7aad621a709e6391489df5))
* **runner:** ui attempts, the playwright page and feature map entries ([a50a6b1](https://github.com/MattJColes/feature-complete/commit/a50a6b1ee3591636f34a9818ba82e204f4db4b95d58bde1ae01c8d7343202429))
* **runner:** visual comparison of base and head with a base photo cache ([12c22ec](https://github.com/MattJColes/feature-complete/commit/12c22ec15b4c2445be469e6922d4539a8f253839f6acfeb6473cf82f34820d54))
* **runner:** visual comparison of base and head with a base photo cache ([bb1e782](https://github.com/MattJColes/feature-complete/commit/bb1e7828c278ed5fe14e6a36148de1726cfa32da0eb649c81cad0e42dfb09f2c))
* **runtime:** add the Runtime port and an in-memory runtime ([765f913](https://github.com/MattJColes/feature-complete/commit/765f9134b47c4ed876acaaf037425e9e35479a7df6bfda3be51ae93a7d19bea9))
* **runtime:** run each run as a DBOS workflow on SQLite ([3ac02d7](https://github.com/MattJColes/feature-complete/commit/3ac02d7468181cbeab499bb925a6489b7145d7ba6dc24ba1049a72142539f8c6))
* verify a seeded CSV export end to end ([75de722](https://github.com/MattJColes/feature-complete/commit/75de72292867880b36d91ac672cef01a843cb788feef9d5aa01004536cf640b1))
* verify a seeded CSV export end to end (task 20b) ([f54510d](https://github.com/MattJColes/feature-complete/commit/f54510d9ffa76bdfe0ee8de1565eabb438039d148906b851a6177a44ee8a5d5d))
* warn feature_map_missing when the base has no Feature Map ([da408c6](https://github.com/MattJColes/feature-complete/commit/da408c659efde33a19b0f3975720ae4fe08d96bdf897765451722bd4bef30e97))
* write, redact, index and transcode evidence ([294fc73](https://github.com/MattJColes/feature-complete/commit/294fc739115c85b312d8208c3bb3f56d85ec129f3ff94eb2fd9f9607539514d9))
* write, redact, index and transcode evidence (MVP task 12) ([192b25b](https://github.com/MattJColes/feature-complete/commit/192b25b1370e248af8165e897e3aa36fa9c9a47d3b4fb140166ff5af52352806))


### Bug Fixes

* a failed check under a verified proposal leaves the criterion unverified ([0f3a747](https://github.com/MattJColes/feature-complete/commit/0f3a747e3104ccb7a2c0b120cb6bbef40ab0e2d1bdb8ac07515d70be9e76f46e))
* a failed check under a verified proposal leaves the criterion unverified ([a4c2d7f](https://github.com/MattJColes/feature-complete/commit/a4c2d7f4355da5632343d0c4b2b7ab583c876de8b0de55f034aa8ff33e6dbae1))
* allow both Docker Hub CDN hosts in the build allowlists ([c2a43a7](https://github.com/MattJColes/feature-complete/commit/c2a43a7e369e69d998842908ee14389a4974f1f36ba5f7ae7caa935ea7755c42))
* allow the S3 host Docker Hub now redirects layers to ([c51ba09](https://github.com/MattJColes/feature-complete/commit/c51ba09ea035bc7999f9f1c849b913a223f229545512db3881b6d1fe8f0bc8b1))
* carry on past evidence over its size cap ([3343fed](https://github.com/MattJColes/feature-complete/commit/3343fed15482bcf44576d12fde7f17005d3a51636c2b1ae37ed1806108d32cca))
* carry on when a ui attempt's final photo is dropped ([8cac25f](https://github.com/MattJColes/feature-complete/commit/8cac25fb6575a2b9d1eb3f787d61e840a385c76c6d6b826644f8c7552cd89b84))
* close the gaps the task 23 mutation batch found ([cfbc7fb](https://github.com/MattJColes/feature-complete/commit/cfbc7fb5180b2eb2ef9fb05d5a4ecb154e36c5eecd269f6b91337947e87f4ee3))
* commit sweep and test-audit evidence so a resume keeps it ([9de3743](https://github.com/MattJColes/feature-complete/commit/9de374396b5a6511db3daa5ce5760f822c9ebe56ffd067bf8d3ce1a5232855bb))
* count a finished attempt's spend when a resumed run skips it ([8a5d8ac](https://github.com/MattJColes/feature-complete/commit/8a5d8ac6c5a8ca44ec66d3132ab79ef58e686ce3dc620af330c3de7c22d55890))
* count openrouter's reported cost in the budget ([3f0e3d0](https://github.com/MattJColes/feature-complete/commit/3f0e3d00bc3504fbf8b528491223d191262e40cc22892d60a91baf572dbabaf7))
* count openrouter's reported cost in the budget ([dcc6e6e](https://github.com/MattJColes/feature-complete/commit/dcc6e6e12099971a02769f9ad7bc86350009c01488eef1dc6fc6e64a9484c244))
* do not fail the gate on a 5xx the base branch also gives ([af894c4](https://github.com/MattJColes/feature-complete/commit/af894c46345195f671a4b4749b6c25773b602531a139057fb492662804d5e09b))
* do not link evidence whose redaction failed in the HTML report ([c5ff11a](https://github.com/MattJColes/feature-complete/commit/c5ff11aafa2e7d8931bff6341d195d856c2f85335238d108008faac127ef697b))
* drop the evidence store line from fcx doctor ([e69b906](https://github.com/MattJColes/feature-complete/commit/e69b9065ae6331b088ad0e6434808be2f9502f87812153a08f12a8512c413531))
* emit run_resumed and set resumed when a run picks up saved progress ([37f19fa](https://github.com/MattJColes/feature-complete/commit/37f19fa3ec71079db013d5f18d94976ddc7eb81b5baf1b7dea3db09d8602e49a))
* end a run not_runnable when the model rejects its key ([2f79b48](https://github.com/MattJColes/feature-complete/commit/2f79b4878f72e4c79530bc0a4d051088c3c2a74770d93dddf68eefd26091e070))
* exit 2 from fcx criteria when fc-runner is missing ([0d8c71c](https://github.com/MattJColes/feature-complete/commit/0d8c71c98df5b1f21194c139a79a795dcfb1b8f5546aac7c95fb90fb240dde05))
* fail closed on text too long to scan for keys, and cap workspace reads ([27a743e](https://github.com/MattJColes/feature-complete/commit/27a743e2da17ff192b41bc576c099a5ab57b259dfe886db71c009011331539c5))
* give a failing suite a verdict and fix the Next.js tests command ([eb4b53b](https://github.com/MattJColes/feature-complete/commit/eb4b53bae93c626e644f732a81611d5748ec5849078498dfe23e4bde0d1b5e29))
* give test audit findings for tests outside go a line ([faeb613](https://github.com/MattJColes/feature-complete/commit/faeb61351ec0db10e1d6de73423740ff715c96d62c5101aece7f3ab57d2cd676))
* give the browser user a writable home in its container ([639b944](https://github.com/MattJColes/feature-complete/commit/639b944090f8a8b3e3878224f58c2f17f18c2f436330daad481854beecb978ac))
* keep a ui attempt going when ffmpeg is missing ([c93eb0d](https://github.com/MattJColes/feature-complete/commit/c93eb0d2dd56f326413b047401cfb253ab13de8d57d4a5a4cbe1b968ab956c9a))
* keep names intact in a stage's progress reason ([9118a40](https://github.com/MattJColes/feature-complete/commit/9118a40304c33544ed945a02dd9a4c110e63e78f228425d323b16344ea616b1f))
* keep other boots off the reaper test's orphan while it is made ([a0bdc5b](https://github.com/MattJColes/feature-complete/commit/a0bdc5bc48ad592a6c7b6717d128dacb0003f47e021d8d0b9c0392084a54b76f))
* keep the demo annotate script inside ruff's line length ([f4f6944](https://github.com/MattJColes/feature-complete/commit/f4f6944339cb17a8611ea94e293f29557091cd00b7c93fdc935614a391d9bd36))
* keep the PEM scanner free of size arithmetic ([0d4d4df](https://github.com/MattJColes/feature-complete/commit/0d4d4df2f4596e5cc0b3436e51dcb5e3707911bff28c3c8b2474078130af94ff))
* leave a run that fc-runner crashed in to resume, not to start again ([de9b001](https://github.com/MattJColes/feature-complete/commit/de9b001085fa25f606b7a623291e79c7307e29dc01957f40a67e1d6651357991))
* let a rerun replace the files a crashed step left behind ([0ab2688](https://github.com/MattJColes/feature-complete/commit/0ab26882e885953ef066b83cb4bab982c40ce3ce965c1e83d4b5a3171c65e630))
* let a stopped runner remove its sandbox before fcx kills it ([59283d7](https://github.com/MattJColes/feature-complete/commit/59283d7896e418356933ccc46428ba03413ed03f975355a2b95f82d2ae90e3da))
* let a stopped runner remove its sandbox before fcx kills it ([b212bfb](https://github.com/MattJColes/feature-complete/commit/b212bfb7899e1dd9f872fb9f16ba8450bf04b89ed498d75b08b4d1feaf15c726))
* let the build proxy reach fc's own registry mirrors ([926d2a3](https://github.com/MattJColes/feature-complete/commit/926d2a34cd963ac5e0abcde3084b2bcc742cb8e3cada5a5344d9ef95bd161c02))
* let the build proxy reach fc's own registry mirrors ([2f82d1d](https://github.com/MattJColes/feature-complete/commit/2f82d1dc01e28800ce5528e8ed153d960abc438d9bb8b123aa5faf44135eee0e))
* let the check tool assert response headers ([dff3cca](https://github.com/MattJColes/feature-complete/commit/dff3cca451af189a151ce1b5aa0b6aaafbfe1248986d1abe51cbee30ecd3b331))
* let the check tool assert response headers ([241f8b6](https://github.com/MattJColes/feature-complete/commit/241f8b60eadb2d5539a6fc88ccef73633de8baa0407bea5706bb3d295bdb4f7b))
* make a ui attempt's scratch folder before recording into it ([c52aff7](https://github.com/MattJColes/feature-complete/commit/c52aff7ed3b2b9e57b524e8a4e4188a323be2b2e908343786af7c729edcee85e))
* make fc verify's checkouts readable and its run reusable ([8bf3537](https://github.com/MattJColes/feature-complete/commit/8bf3537e06cde0b3172e50fbc52bff6a7cab39d4860711caf6254413e9b24e33))
* make the revert tree's parent folders ([4160bba](https://github.com/MattJColes/feature-complete/commit/4160bba9eafffd9cebf93632a675ba5bee3f103c37fcefef412bdcbe4f1f7d0a))
* make ui criteria run end to end in fc verify ([c635369](https://github.com/MattJColes/feature-complete/commit/c635369e64dd58f6be13a1f08067d1e327ceda105480a93bc067803b0f46d8f2))
* name the recovery limit when a run crashes too often to finish ([88ef166](https://github.com/MattJColes/feature-complete/commit/88ef16640e5246885c76133b1420c40efca925adcde3e496c69f9c6bde4475de))
* never hash the unredacted bytes of a failed evidence item ([0bcc1e9](https://github.com/MattJColes/feature-complete/commit/0bcc1e98a1e8bfb31d3571a111ca1da362f27942ba968530c681f620775973fa))
* parse the proxy port as 16 bits so it cannot wrap ([95d0696](https://github.com/MattJColes/feature-complete/commit/95d0696a553246fbea12d3bdb05a92600ca063f6f09b2a0893ce5fbcadcaa06f))
* pass the installed Playwright driver through to fc-runner ([77ee27c](https://github.com/MattJColes/feature-complete/commit/77ee27c3dbef807202bc897b115384f1b9bafd87e76e1dac3948976a7bc54e54))
* point a local report.md at its report.html and drop "not probed" ([672c970](https://github.com/MattJColes/feature-complete/commit/672c970eccd3bb2a6ce389b136f6372d1289879b6f35f3906256cd6b1cf69687))
* point a suite finding at a test reported by its sandbox path ([c667520](https://github.com/MattJColes/feature-complete/commit/c6675205342d0e535193bbb20f87cc490753c93f3abb0c8bdf6bffab51c9e705))
* point the failing-suite finding at a test or the manifest ([a5d2c0e](https://github.com/MattJColes/feature-complete/commit/a5d2c0eca9a385ceecfaa53f0857ab4125440ef91204664c9ca60feb05f1e7f6))
* price Bedrock model IDs that end in an API version ([d39592f](https://github.com/MattJColes/feature-complete/commit/d39592f1e98bf6942cbe6f6b4333bf3a2ae704f2bbbc8b8e5d19adc05dc29771))
* raise evidence_dropped, and send evidence warnings as they happen ([bf9ec1f](https://github.com/MattJColes/feature-complete/commit/bf9ec1f3855d6a2e314971baffcc298449c61046d73d9d8c0d7cd4765cdae47c))
* rebuild the sample report from what fc-runner really writes ([82bfc2a](https://github.com/MattJColes/feature-complete/commit/82bfc2ae2ad544dd65721396455b2e4c4b3a2bc06dadcac25ca5a2dada1f3c58))
* record ui attempt evidence that meets the contract ([7bbf6a8](https://github.com/MattJColes/feature-complete/commit/7bbf6a8f658fefdff9dde850f1694d973b8e476b9a955cb466506140062ac94e))
* redact seeded passwords everywhere and keep evidence honest ([3659703](https://github.com/MattJColes/feature-complete/commit/365970372a1b5bd522d1a3f0077c9913ec5a3d67164b9754eb7985d50f1f8f68))
* redact test users' passwords from tool results the model reads ([a08f60a](https://github.com/MattJColes/feature-complete/commit/a08f60a363e6f16d48bf3b907877da6b526e3702f39eab8ec0df6b2304e63057))
* redact the run's known secrets everywhere text leaves the runner ([290491e](https://github.com/MattJColes/feature-complete/commit/290491efdf2c1734adc69b95b073bf3d2d2aa276caf8d4f84f8edfb60bb7b918))
* **redact:** check hostile input grows linearly, not a fixed time ([6938b8a](https://github.com/MattJColes/feature-complete/commit/6938b8a5e8287ab684365f799581ed4831d5d42e346ad0342e75a201ea4969c9))
* **redact:** check the linear bound with fixed times ([ba1a2f7](https://github.com/MattJColes/feature-complete/commit/ba1a2f7ed857b15e34c60d46b79653cd8740709805fe148ad5a3c35e2309c76e))
* refuse a config value the schema does not allow ([2229f61](https://github.com/MattJColes/feature-complete/commit/2229f61ee3afb128fd6b8a7bcaf8358c5e846ba5ca2525cca367ea0fed1a3f7d))
* remove a sandbox at once when the run that made it has died ([db0ee4c](https://github.com/MattJColes/feature-complete/commit/db0ee4c178bda7adb2dd87a4400c6cd207a24b4ed3dce24a2bec8b7d35524241))
* remove a sandbox at once when the run that made it has died ([696af2a](https://github.com/MattJColes/feature-complete/commit/696af2a0adcdb1b4f9594a84cb84727bdbe27b947ec4f49d583fcb604aa03119))
* remove a stopped run's sandbox before fc-runner exits ([257849f](https://github.com/MattJColes/feature-complete/commit/257849f5b66bca22b04563f9e453f797c39e2b36b54c82b6f80606d66c334dc7))
* remove every container a sandbox labelled when it closes ([b09faac](https://github.com/MattJColes/feature-complete/commit/b09faac4d7620980d86b901725f8e6ceff08393d32baddd889641aa1e6f06f3f))
* remove evidence files whose redaction failed and warn about them ([90f6783](https://github.com/MattJColes/feature-complete/commit/90f67832bcfe7be207c54478b114d80b80e8458e322066040419220c04cfa5e5))
* remove unindexed evidence before the index is written ([03fd027](https://github.com/MattJColes/feature-complete/commit/03fd027b9a56b111069d5dbe3da562ef23f85a45b8e257db187fb28bbdb2c205))
* rename the host binary from fc to fcx ([c67b824](https://github.com/MattJColes/feature-complete/commit/c67b8243ab46a663ae920f138af53d96591af01975029dec64fe20a521a5441b))
* rename the host binary from fc to fcx ([41696e5](https://github.com/MattJColes/feature-complete/commit/41696e510e6e2942292b5801d43648f5e6a623a207ea565d27048ee28f7ad11e))
* report a rejected model key, finish the leftovers and add demo runs ([895ab0a](https://github.com/MattJColes/feature-complete/commit/895ab0a46960346734ca7be40f033e6372dcb1d6ebe4762bd516d2352a6be2d2))
* rerun not_runnable results, honest pricing and clearer CLI text ([0d7b22a](https://github.com/MattJColes/feature-complete/commit/0d7b22a60ae0fa7b7267831e9de2d9e6017aec902ed04213b87944a732b090c5))
* resolve the temp folder in fc verify tests for macOS ([e866b85](https://github.com/MattJColes/feature-complete/commit/e866b85c58b66e51a166ae8fc5346e1a7cf94eedf5ee37dac09ba9c0271ce444))
* resume a run stopped with Ctrl-C instead of starting it again ([7db3506](https://github.com/MattJColes/feature-complete/commit/7db350674558158809e7b71befa1304e9f34bba2dbbd81332ebdcb4262f423ae))
* resume stopped and crashed runs, keep evidence honest and fix doctor and examples ([e7076e4](https://github.com/MattJColes/feature-complete/commit/e7076e494ab476b99d6ed0280cba874374dea1a399ca7023710c2eb5552751c0))
* run a not_runnable result again instead of reusing it ([0b4fa22](https://github.com/MattJColes/feature-complete/commit/0b4fa220a39c7b0cb399b38859f448184579707e94b00566288dbf6bb1543921))
* run again when the budget differs from the last run ([5e2a9ed](https://github.com/MattJColes/feature-complete/commit/5e2a9ed56869fb551a5184f715278038dca0a525cedc876598b310b7fa4beae6))
* run again when the model or manifest source differs from the last run ([4b62c93](https://github.com/MattJColes/feature-complete/commit/4b62c93eeb65a01d3b63b7f9e3f36cdf48cd205441cb4aa23a0883e98f0dd20f))
* run again when the run folder holds a run against another base ([cc755d0](https://github.com/MattJColes/feature-complete/commit/cc755d0a7ca82ac5af251d30ba4b5fc04c7fed95f66055dbd723f553c1bc9d0d))
* run each shell tool command in a fresh container ([7942778](https://github.com/MattJColes/feature-complete/commit/79427787b29751e80fe74c73561c9b5f1db6e2eb920278cd33686abf39c2a11e))
* run each shell tool command in a fresh container ([609d4f8](https://github.com/MattJColes/feature-complete/commit/609d4f8cec83ee0500b2ff15549525cee234803338bff4847cbbd07236032732))
* run the Next.js example tests command through docker compose ([65143d1](https://github.com/MattJColes/feature-complete/commit/65143d1de818aba8e8663a0693472283e74ef100cd4f18bcc44e0a8bf7401f81))
* **runner:** take turns installing the Playwright driver ([3b08892](https://github.com/MattJColes/feature-complete/commit/3b08892e09137ec1c8f8768764635d276f51c054d264d7f9600bb6d48337b645))
* show only built keys and commands in the examples users copy ([60e6b88](https://github.com/MattJColes/feature-complete/commit/60e6b88e6a9234e9523b5e9b2671292a6d7541a5eb0b37e1a11edd745021cccb))
* stop an attempt before its next model turn when the budget runs out ([12298dc](https://github.com/MattJColes/feature-complete/commit/12298dcd213dcb3e4ffbf849794da66a0f53c060997cf550a2b8d504a61769eb))
* stop inventing a price for models fc-runner cannot price ([1c5824c](https://github.com/MattJColes/feature-complete/commit/1c5824ca26c68aef8d1d9ebefab82265422efbb3d030906e9c3468de72cef620))
* stop the sandbox leaking Docker resources ([dfd66bb](https://github.com/MattJColes/feature-complete/commit/dfd66bb4257bba1c08618034a11a2bbc2f635ea007e7a381241399a8c2d11a9f))
* stop the sandbox leaking Docker resources ([8c2741b](https://github.com/MattJColes/feature-complete/commit/8c2741b27551e99d7d49195ad2490988f341ee49761586fbe5f0dc3777559b73))
* tolerate a concurrent import of the same helper image ([5fafbc1](https://github.com/MattJColes/feature-complete/commit/5fafbc162219a4578701b77e37c0689399c6eb4c8273c1dc5e65bbb5b145af15))
* use major 3 as the other major in the runner's request test ([db77f45](https://github.com/MattJColes/feature-complete/commit/db77f45a0a23db36aa749cd34179e71fcc5187749095e666453f0e4f43d1ff71))
* wait for every sandbox to be removed before a stopped fc-runner exits ([6e2f5da](https://github.com/MattJColes/feature-complete/commit/6e2f5da778284cc35e9c07c1f349212b1947ac2bb019ef7963bf527af0df0785))
* wait for the runtime before a resumed run's workflow starts ([7670bb5](https://github.com/MattJColes/feature-complete/commit/7670bb5ee04ca3d5138a91efdbda262089f27478b4a923a9416b1a4b39e81cf3))
* warn config_changed when the head commit edits the manifest or Feature Map ([2c7d32e](https://github.com/MattJColes/feature-complete/commit/2c7d32e97d7ab0153860785f9f150bc628a85db4c5046e56a6a7f2f88e8526b8))
* warn, not fail, when the browser image is not pulled yet ([4fc87e0](https://github.com/MattJColes/feature-complete/commit/4fc87e01624fef3bf6caad8bb2869f85b0b621e8a525dc4dcdb8d8c4a09075fe))
* wrap the unbuilt-feature list in the homepage test ([4ee42be](https://github.com/MattJColes/feature-complete/commit/4ee42be25f8cdcd30c2a0937da94137cc334bee5dac986b7a4de547bde86ae1d))
* write no result for a run the user interrupted ([d26ace6](https://github.com/MattJColes/feature-complete/commit/d26ace6f54b1413a8039c33bc990cad21cfcd84403603dca03fe14332b3c420f))

## Changelog
