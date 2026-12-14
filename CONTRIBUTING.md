# Contributing

Thanks for looking. The specification is done and the MVP is being built one
task at a time, in the order of
[`openspec/changes/0001-mvp/tasks.md`](openspec/changes/0001-mvp/tasks.md).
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
