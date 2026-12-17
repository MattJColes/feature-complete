# Contributing

Thanks for looking. The MVP, the local CLI, is done and released. Phase 2, CI
and GitHub, is being built one task at a time, in the order of
[`openspec/changes/0002-ci-and-github/tasks.md`](openspec/changes/0002-ci-and-github/tasks.md).
Issues that challenge a design decision are welcome; the decisions and their
reasons are in [`docs/decisions/`](docs/decisions/).

Once code lands:

- Work test first: write the failing acceptance test, then the code.
- Use [conventional commits](https://www.conventionalcommits.org/) for commit
  messages and pull request titles.
- Keep docs in the same pull request as the behaviour they describe, and
  follow [`docs/how-to/write-docs.md`](docs/how-to/write-docs.md). The docs
  checks run with `uv run --group dev pytest tests -q` and
  `uv run --group docs mkdocs build --strict`.
- Report security problems privately, as described in [SECURITY.md](SECURITY.md).

[AGENTS.md](AGENTS.md) has the rules that coding agents and humans both follow.
