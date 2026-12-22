# Mutation Tools Spike: Findings

Run on 21 December 2026 with `run.sh`, on Linux with Docker 29. All three
tools found the planted boundary mutant on the changed line and reported it
as survived. Every run step used `--network none`.

## Versions

| Tool | Version | Needs |
|---|---|---|
| gremlins | v0.9.2 | Go 1.27 to build. It runs against an app on Go 1.26, because it calls the app's own `go` |
| mutmut | 3.10.0 | Python 3.10 or later, and pip in the app image |
| Stryker | 10.2.0, with `@stryker-mutator/vitest-runner` 10.2.0 | Node 22 or later, and `ps` in the app image |

gremlins v0.7.0 and later need Go 1.27 to build. The tools image builds it
with Go 1.27 as a static binary (`CGO_ENABLED=0`), so the app's Go version
does not matter.

## 1. Limiting to Changed Lines

**gremlins.** `--diff <ref>` limits mutants to changed lines, but it needs
git and the base commit in the tree. The mutation tree has no `.git`. A dry
run does not need git: `gremlins unleash --dry-run -o list.json .` lists
every mutant with its ID, line and column, offline. `fc-runner` filters that
list to changed lines.

**mutmut.** It has no line filter. Mutants are named per function, such as
`shop.total.x_discount__mutmut_3`. `mutmut show <name>` prints a diff whose
line numbers count from the start of the function, not the file. To map a
mutant to its file line, the adapter adds the function's first line from
the original source to the hunk's line. That needs a small helper that runs
inside the container, where Python is.

**Stryker.** `--mutate "src/total.ts:2-2"` limits mutants to a line range.
Its JSON report gives each mutant's start and end line and column. In the
spike, every mutant it made was on line 2.

## 2. Installing With No Network

**gremlins.** A static binary, mounted read-only, runs with no network. It
needs only the app's `go` and the module dependencies the app's own tests
need, which the test image already has.

**mutmut.** `pip install --no-index --find-links <wheelhouse>` works. Three
of its dependencies (libcst, coverage and setproctitle) are compiled
wheels. The tools image needs one set for each Python minor (3.10 to 3.14)
and each CPU architecture it supports.

**Stryker.** Installing it in a separate folder and loading the Vitest
runner by path failed: the runner must load the app's own Vitest. Installing
it into the throwaway copy works: `npm install --offline --cache <cache>
--no-save @stryker-mutator/core @stryker-mutator/vitest-runner`. The cache
for both is 144 MB. Stryker also needs `ps`: on `node:24-slim`, which lacks
procps, it crashed with `spawn ps ENOENT`.

## 3. Running a Subset

**gremlins.** `--mutant <ID>` runs one mutant. The exit code is the
verdict: 0 killed, 13 lived, 14 not covered, 15 timed out. The JSON output
holds the original and mutated line. Each run gathers coverage again, about
6 seconds on the sample, mostly the build. Reusing a coverage profile with
`--coverage-profile` did not work with `--mutant`: no profile was saved.

**mutmut.** `mutmut run <name> <name>` runs only those mutants. Results go to
`mutants/<file>.meta` under `exit_code_by_key`, where `null` is not run and
`0` survived.

**Stryker.** It cannot run a mutant by ID. A subset is a narrower
`--mutate` range.

## 4. Stopping Early

None of the tools was killed mid-run in the spike. Each gives a way to work
in small batches, so a stopped check keeps every finished batch:

- gremlins: one mutant per run.
- mutmut: a list of mutant names per run.
- Stryker: one line range per run. Its JSON report is written only at the
  end of a run.

## Test Selection

**gremlins** has no flag to run named tests. It runs the tests of the
mutated package. That is wider than the tests the audit mapped to criteria,
so it can only kill more mutants. A Go finding then means the package's
tests miss the line.

**mutmut** takes pytest node IDs in `pytest_add_cli_args_test_selection`.
With only `test_discount` selected, the `fee` mutants were marked
`no tests`.

**Stryker** takes `--testFiles`.

## What Changes in the Design

1. Decision 2: the Go adapter lists mutants with a dry run, not `--diff`.
   The Python adapter maps lines with a helper in the container.
2. Decision 3: Go runs the mutated package's tests, which can only kill
   more mutants than the mapped tests would.
3. Decision 5: Stryker installs into the mutation tree from the offline
   cache, and an app image without `ps` skips TypeScript with that reason.
   The mutmut wheelhouse covers Python 3.10 to 3.14.
4. Decision 6: a batch is one mutant for Go, a list of names for Python and
   one line range for Stryker.
