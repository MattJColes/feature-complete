---
description: What each fcx exit code means, how the verdict maps to it, and how CI should treat code 3.
---

# Exit Codes

Every `fcx` command that produces a [verdict](glossary.md#verdict) exits with
the [gate](glossary.md#gate)'s code. CI can fail a job on the code alone. The
rules that pick the verdict are on [Verdict rules](verdict-rules.md). The
mapping is the `Gate` function in `internal/core/verdict`.

| Code | Meaning | Verdicts |
|---|---|---|
| 0 | Pass | `verified`, `not_applicable`, and `partially_verified` when `gate.partial` is `pass` |
| 1 | The change failed | `failed`, and `partially_verified` when `gate.partial` is `fail` (the default) |
| 2 | The change could not be run | `not_runnable` |
| 3 | The tool broke, or the command was used wrongly | None. Never a verdict |

## Code 1

A [criterion](glossary.md#criterion) failed, or a confirmed finding is at or
above `gate.fail_on`, which defaults to `high`. A `partially_verified` run
also exits 1 unless the manifest sets `gate.partial: pass`. The default is
`fail` because "some of it is proven" is not a pass. Open question 4 tracks
whether to change it.

## Code 2

The run could not prove anything. The result names a reason, such as
`no_manifest`, `boot_failed`, `no_model_credentials`, `sandbox_unavailable`
or `no_criteria_attempted`. A fork pull request without the opt-in ends here
with `no_model_credentials`. Treat code 2 as "needs a person", not as a pass.

## Code 3

A usage error, such as an unknown flag or format, or a failure inside `fcx` or
`fc-runner` itself. stderr says what went wrong. It is kept apart from 1 and
2 so CI can tell "the tool broke" from "the change failed". Retrying a code 3
is reasonable. Retrying a code 1 is not.

## On a Forge

The post job maps the same verdict to a check run conclusion and a commit
status on the [forge](glossary.md#forge).

| Verdict | GitHub check conclusion | Commit status |
|---|---|---|
| `verified` | `success` | `success` |
| `not_applicable` | `neutral` | `success` |
| `partially_verified` | `failure`, or `neutral` with `gate.partial: pass` | `failure`, or `success` |
| `failed` | `failure` | `failure` |
| `not_runnable` | `action_required` | `error` |
