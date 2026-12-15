---
description: How to write feature-complete's docs so an engineer new to the project can follow them, and the checks that keep them that way.
---

# Write the Docs

These docs are for every engineer, including one who has never used
feature-complete and is new to testing tools. Write so the reader can follow
along the first time, without a second tab open to look things up.

## The Reader

Picture an engineer who knows git, a terminal and their own app, but not this
project. They do not know our words for things yet. They want to get
something working, then understand why it works.

## Where a Page Goes

The site follows [Diátaxis](https://diataxis.fr/). Pick the section by what
the reader is doing.

| Section | The reader wants to | Example |
|---|---|---|
| Tutorial | Learn by doing, start to finish | Verify your first change |
| How-to | Get one job done | Store evidence in S3 or R2 |
| Reference | Look up an exact fact | Exit codes |
| Explanation | Understand why | Security model |
| Decisions | See what was decided and the options weighed | ADR 0007 |

Do not mix them. A how-to links to the explanation instead of arguing the
design, and a reference page links to the how-to instead of walking through
steps.

## Outlines

Until a feature exists, its tutorial and how-to pages are outlines. An
outline has its real steps, with a placeholder wherever a detail depends on
code that does not exist yet:

```markdown
1. Add the model block to the manifest. TODO(task-13): the exact key for the triage model.
```

The marker names the MVP task whose **Docs** line lists the page, from
[`openspec/changes/0001-mvp/tasks.md`](https://github.com/MattJColes/feature-complete/blob/main/openspec/changes/0001-mvp/tasks.md).
Use `TODO(phase-2)`, `TODO(phase-3)` or `TODO(phase-4)` for later phases, and
`TODO(later)` when no phase fits. `tests/docs/test_outlines.py` checks that
each task marker sits on a page that task names. The task that builds the
feature replaces its markers and removes the "Outline" note.

## How to Write

- **Put one idea in each paragraph.** If a paragraph needs a second idea, it needs a second paragraph.
- **Keep sentences short.** Aim for under 25 words. Split a sentence that has more than one "and", "which" or "because" in it.
- **Explain a term the first time you use it,** or link it to the [glossary](../reference/glossary.md). Project words such as "[criterion](../reference/glossary.md#criterion)", "[verdict](../reference/glossary.md#verdict)" and "[run key](../reference/glossary.md#run-key)" must link to their glossary entry on every page that uses them.
- **Show before you explain.** Give the command or the config first, then say what it does and why.
- **Use the active voice.** Write "fcx posts a comment", not "a comment is posted".
- **Use a list for anything that is a list.** Three or more items in a sentence usually read better as bullets.
- **Keep facts exact.** Never change a config key, a default value, a command or an example to make a sentence shorter. Shorter wording, never fewer facts.
- **Say what the reader will see.** "The run ends `not_runnable` with reason `boot_failed`" beats "an error occurs".
- **Mark numbers we have not measured.** A cap, timeout or budget is "a default to tune" until something measured it. Never present a guess as a measurement.
- **Leave out how the docs are made.** Readers want to use feature-complete, not know how this site is built.

## House Style

- Headings use Title Case.
- Spelling is Australian English: "behaviour", "colour", "organise", "licence" (the noun). A CI artifact keeps GitHub's spelling.
- Write fcx, fc-runner, feature-complete, lgtmaybe and ollama in lowercase, even at the start of a sentence.
- A code host is a [forge](../reference/glossary.md#forge). A model has a provider. Never call a code host a provider.
- Posted output names the model, never a cost. Docs follow the same rule for screenshots and examples.
- Use " - " or a full stop, never an em dash.
- Skip filler such as "it's worth noting", "simply" and "just". Skip "not only X but also Y" and lists of three padded to sound complete.
- Do not end a section by restating what it said.

## Links

- Link pages inside `docs/` with relative paths that end in `.md`.
- Link anything outside `docs/`, such as specs, schemas, examples or code, with a full GitHub URL. A relative link outside `docs/` fails the strict build.
- Link to a heading only when the heading is stable. A renamed heading breaks every link to it, and the strict build reports it.

## What the Checks Enforce

`tests/docs/test_readability.py` reads each page's prose (not its code,
tables or headings) and fails when a page has:

- an average sentence over 18 words;
- any sentence over 35 words;
- an em dash;
- a key project term with no link to its glossary entry.

Run the checker yourself to see every problem on a page, with the sentence
that caused it:

```bash
uv run python scripts/doc_readability.py docs/how-to/your-page.md
```

Run it with no arguments for a summary of every page. Pages that do not pass
yet are listed in `NOT_YET_PASSING` in the test. That list can only shrink:
when you fix a page, the test fails until you take it off the list.

## Generated Pages

Some pages are generated. Edit the source, never the page.

| Page | Source | Command |
|---|---|---|
| `docs/reference/manifest.md` | `schemas/manifest.schema.json` | `uv run python docs/generate_reference.py` |
| `docs/reference/cli.md` | `docs/cli-tree.json`, dumped from the Cobra command tree, and `docs/cli-planned.yml` | `FC_UPDATE_GOLDEN=1 go test ./internal/host/cli -run TestCLITreeIsCurrent`, then `uv run python docs/generate_reference.py` |
| `docs/llms.txt`, `docs/llms-full.txt` | The nav and every page | `uv run python docs/generate_llms_txt.py` |
| The changelog page and the homepage's What's New list | `CHANGELOG.md`, at build time | none |

Freshness tests fail when a generated file is stale.

## Glossary and Tooltips

- Add a term to the [glossary](../reference/glossary.md) when a page needs it and it is not there yet. Keep the entry to two or three short sentences, and link to the page where the term matters.
- Acronyms such as OIDC and SARIF also get a hover tooltip on every page. Add one line to `includes/abbreviations.md`, and give it a glossary entry too.

## Before You Open a Pull Request

1. Run `uv run python docs/generate_reference.py` if you changed the manifest schema or the CLI surface.
2. Run `uv run python docs/generate_llms_txt.py` so `docs/llms.txt` and `docs/llms-full.txt` match the pages.
3. Run `uv run --group docs mkdocs build --strict`. It also fails on a link to a heading that no longer exists.
4. Run `uv run --group dev pytest tests/docs -q`.
