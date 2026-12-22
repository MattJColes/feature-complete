# Mutation Tools Image

The inputs to `Dockerfile.mutation-tools`. See
[ADR 0016](../../docs/decisions/0016-mutation-tools-in-a-pinned-image.md).

To bump a tool, change its version here and in
`internal/runner/sandbox/mutationtools.go`, then regenerate the locks.
`TestToolVersionsMatchTheImage` fails until both agree.

mutmut, one hashed lock per Python minor, because pip reads a lock's markers
for the Python it runs on:

```bash
for m in 3.10 3.11 3.12 3.13 3.14; do
  uv pip compile python/requirements.in --python-version "$m" --python-platform linux \
    --generate-hashes --no-header -o "python/requirements-$m.txt"
done
```

Stryker uses the same lock for the image build and offline install. Keep the
scoped overrides until Stryker and typed-rest-client accept patched versions.
Regenerate the lock with

```bash
cd node && npm install --package-lock-only --legacy-peer-deps --ignore-scripts
```

Once the image is published on `main`, pin the digest the workflow's
summary prints in `internal/core/buildinfo.MutationToolsImage`.
