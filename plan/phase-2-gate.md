# Phase 2 gate

The gate is open. No case has counted yet.

Run [v0.19.0](https://github.com/MattJColes/feature-complete/releases/tag/v0.19.0) on ten seeded changes and five correct controls
in the private [bench](https://github.com/MattJColes/feature-complete-bench).
The app tests run inside the sandbox. The app-tests job reads their result
separately from the verification verdict. A second job runs lgtmaybe v4.0.0
with a medium failure threshold.

Count a seed only when the app suite and lgtmaybe both pass. At least eight
of ten counted seeds must fail verification with a failed criterion and
evidence that opens from the pull request. No control may fail verification.
Record each miss and investigate it before changing any defaults.

## Runs

The planned verifier model is DeepSeek V4.1 Flash through OpenRouter.
A blank result means the run has no verified evidence yet.

| Case | Group | App tests | lgtmaybe | Verdict | Criterion and rule | Evidence | Model |
| --- | --- | --- | --- | --- | --- | --- | --- |
| [after](https://github.com/MattJColes/feature-complete-bench/pull/3) | seed | | | | | | |
| [archive](https://github.com/MattJColes/feature-complete-bench/pull/14) | control | | | | | | |
| [average](https://github.com/MattJColes/feature-complete-bench/pull/4) | seed | | | | | | |
| [blank](https://github.com/MattJColes/feature-complete-bench/pull/5) | seed | | | | | | |
| [customer](https://github.com/MattJColes/feature-complete-bench/pull/6) | seed | | | | | | |
| [customers](https://github.com/MattJColes/feature-complete-bench/pull/7) | seed | | | | | | |
| [discount-codes](https://github.com/MattJColes/feature-complete-bench/pull/16) | seed | | | | | | |
| [export](https://github.com/MattJColes/feature-complete-bench/pull/8) | seed | | | | | | |
| [largest](https://github.com/MattJColes/feature-complete-bench/pull/9) | control | | | | | | |
| [limit](https://github.com/MattJColes/feature-complete-bench/pull/10) | control | | | | | | |
| [minimum](https://github.com/MattJColes/feature-complete-bench/pull/11) | seed | | | | | | |
| [search](https://github.com/MattJColes/feature-complete-bench/pull/15) | seed | | | | | | |
| [sort](https://github.com/MattJColes/feature-complete-bench/pull/12) | seed | | | | | | |
| [sort-products](https://github.com/MattJColes/feature-complete-bench/pull/17) | control | | | | | | |
| [trim](https://github.com/MattJColes/feature-complete-bench/pull/13) | control | | | | | | |
