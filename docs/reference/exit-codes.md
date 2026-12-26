---
description: What each fcx exit code means, how the verdict maps to it, and what to do about each one.
---

# Exit Codes

`fcx verify` exits with a code set by the [verdict](glossary.md#verdict). A
script or a Git hook can act on the code alone. The rules that pick the
verdict are on [Verdict rules](verdict-rules.md).

| Code | Meaning | Verdicts |
|---|---|---|
| 0 | Pass | `verified`, `not_applicable`, and `partially_verified` when `gate.partial` is `pass` |
| 1 | The gate blocked the run | `failed`, and `partially_verified` when `gate.partial` is `fail` (the default) |
| 2 | The change could not be run | `not_runnable` |
| 3 | `fcx` or `fc-runner` itself failed, the run was interrupted, or the command was used wrongly | None. Code 3 is never a verdict |

`fcx report` re-renders a finished run and exits with the same code the run
did. A finished run is reused for the same [run key](glossary.md#run-key),
so running `fcx verify` again on the same commit gives the same code. Delete
the run folder under `.fc/runs/` to run it afresh. A `not_runnable` run, code
2, is never reused: the next `fcx verify` runs it again.

## Code 0

Every [criterion](glossary.md#criterion) is `verified`, or the change has
nothing to run, such as a docs-only change. With `gate.partial: pass` in the
[manifest](glossary.md#manifest), a `partially_verified` run also exits 0.

## Code 1

At least one of these is true:

- a criterion is `failed`;
- a confirmed [finding](glossary.md#finding) is at or above `gate.fail_on`, which defaults to `high`;
- the run is `partially_verified`, and `gate.partial` is `fail`, the default.

A partial result leaves a question open. Read the reasons in `report.html`
before changing the code. Suggested test fixes are advice. Only the rules
above can block the run. After you address a gap, keep the old evidence
and try a new folder with `fcx verify --output .fc/retry`.

## Code 2

The run could not prove anything. The result names a reason, and stderr says
what went wrong. The reasons are:

- `no_manifest`
- `manifest_invalid`
- `boot_failed`
- `no_model_credentials`
- `sandbox_unavailable`
- `no_criteria_attempted`

Each one, with what to do, is on [Verdict rules](verdict-rules.md#reasons).
Treat code 2 as "needs a person", never as a pass.

## Code 3

`fcx` exits 3 when it cannot produce a trustworthy result. stderr says why,
after `fcx:`. Common causes are:

- an unknown flag, or a `--format` that is not `human`, `json`, `markdown` or `agent`;
- `--use-head-manifest` when the `CI` environment variable is set;
- `fc-runner` sent a broken event stream, or a result that fails its schema;
- `fcx report` given a folder whose files are missing, invalid or from different runs;
- one Ctrl-C stopped the run before `fc-runner` wrote a result. `fcx verify` writes no result then, so running it again resumes the run;
- `fc-runner` crashed part way through the run, from a panic or a signal `fcx` did not send. Its progress is saved, so `fcx verify` writes no result and running it again resumes the run.

Code 3 is kept apart from 1 and 2, so you can tell "the tool broke" from "the
change failed". Retrying a code 3 is reasonable once you fix the cause.
Retrying a code 1 without a change is not.

`fcx verify` does not exit 3 when `fc-runner` is missing, cannot start, or
stops without writing a result, unless you stopped it or it crashed part way
through the run. It writes a `not_runnable` result with reason
`sandbox_unavailable` and exits 2. So does a run that crashed on each of its
5 restarts, a default to tune, so a crash never asks to be resumed for ever. stderr
says what happened and where `runner.log` is. `fcx criteria` also exits 2 when
`fc-runner` is missing or cannot start, and stderr names `sandbox_unavailable`.

## Other Commands

| Command | Exit codes |
|---|---|
| `fcx verify` | 0, 1 or 2 from the verdict, as above. 3 when `fcx` itself failed |
| `fcx report <run folder>` | The code the run's verdict gives. 3 when the folder cannot be read |
| `fcx criteria` | 0 with the criteria, or when the change has nothing to run. 2 when the change cannot run, or `fc-runner` is missing or cannot start. 3 when `fcx` or `fc-runner` failed |
| `fcx doctor` | 0 when every check passes. 2 when any check fails. 3 when `fcx` itself failed |
| `fcx map lint` | 0 when the [Feature Map](glossary.md#feature-map) has no problems. 1 when it has any. 3 when the file cannot be read |
| `fcx init`, `fcx map init`, `fcx config`, `fcx version` | 0 on success. 3 on any error |

`fcx config set` exits 3 when you give it a key that holds an API key or
token. Keys come from the environment or your cloud sign-in, never the
config file. It also exits 3, and leaves the file as it was, for a setting
the [manifest](glossary.md#manifest) does not have, or for a value its
schema does not allow. For a setting with a fixed list of values, such as
`model.provider`, stderr lists the values it allows.

## GitHub Checks

The verify job exits with the gate code. A verified change earns
`success`. A failed change earns `failure`. A partial result gives
`failure` by default or `neutral` when `gate.partial` is `pass`.
A change outside the scope of verification gives `neutral`.
A run that cannot start gives `action_required`.

The post job exits zero after it posts the result, even when the check
fails. If it refuses the evidence it exits 3 and sets the check to
`action_required`.
