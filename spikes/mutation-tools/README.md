# Mutation Tools Spike

A throwaway spike for task 59 of the
[mutation testing change](../../openspec/changes/archive/2026-12-22-0005-mutation-testing/tasks.md).
It answers four questions about each tool at the version the tools image
will pin, before any adapter is built:

1. Can the tool limit itself to the lines a change touched?
2. Does it install and run with no network?
3. Can it run a chosen subset of mutants?
4. What does it keep when a run stops early?

The tools are gremlins for Go, mutmut for Python and Stryker for TypeScript
and JavaScript. Results are in [FINDINGS.md](FINDINGS.md).

## The Samples

Each sample has the same change: `discount` gained `&& amount < 10000`. Its
test checks 200 and 50, so nothing pins the new upper bound. A tool that
works should report the `<` to `<=` mutant on that line as survived.

| Folder | Language | Test runner |
|---|---|---|
| `go/` | Go | `go test` |
| `py/` | Python | pytest |
| `ts/` | TypeScript | Vitest |

## What You Need

- Linux with Docker running.
- Network access to the Go module proxy, PyPI and the npm registry for the
  fetch step. Every run step uses `--network none`.

## Run It

```sh
./run.sh
```

It ends with `== PASS`, or `FAIL: <reason>` and a non-zero exit. Two
variables help behind a proxy or a registry rate limit:

| Variable | What it sets |
|---|---|
| `FC_SPIKE_REGISTRY` | A prefix for the base images, such as `mirror.gcr.io/library/` |
| `FC_SPIKE_FETCH_ARGS` | Extra `docker run` arguments for the fetch step only, such as a proxy and its CA bundle |

Output goes to `output/`, which git ignores: the fetched tools and one
transcript per language.
