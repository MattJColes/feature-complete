---
description: How feature-complete relates to lgtmaybe - one reads the diff, the other runs it - and what the two share.
---

# Relation to lgtmaybe

[lgtmaybe](https://lgtmaybe.coles.codes/) is a sister project from the same
author. Its code is at
[MattJColes/lgtmaybe](https://github.com/MattJColes/lgtmaybe).

**lgtmaybe reads the diff. feature-complete runs it.**

## Two Tools, Two Questions

**lgtmaybe** asks a model "does this code look right?" It reviews the diff
and never runs the code. That makes it cheap enough to run on every change.

**feature-complete** asks "does this feature work?" It boots the change in a
[sandbox](../reference/glossary.md#sandbox), drives it and records
[evidence](../reference/glossary.md#evidence) for each
[criterion](../reference/glossary.md#criterion). That costs more per run.

Each catches what the other cannot. lgtmaybe can spot a missing permission
check in a handler it reads. feature-complete can show that the export button
does nothing when clicked. The two run separately, and you can use either one
on its own.

## What They Share

feature-complete is written in Go and lgtmaybe in Python, so nothing is
imported. A few pieces of lgtmaybe are ported to Go instead, where matching
its behaviour matters to you:

- **[Redaction](../reference/glossary.md#redaction).** feature-complete
  removes the same secret shapes as lgtmaybe. A test checks the port against
  lgtmaybe's own cases and requires the same output, byte for byte.
- **Injection defence.** Untrusted text is wrapped in marker blocks the same
  way, with feature-complete's own block names
  ([Security model](security-model.md#prompt-injection)).
- **Model credentials.** feature-complete reads each provider's credentials
  from the same environment variables as lgtmaybe
  ([Connect a model](../how-to/connect-a-model.md)).
- **GitHub.** Both tools read the title, body, commits, files and diff
  through the GitHub API. They check write access before they trust a
  command. If GitHub cannot confirm access, the check fails.
- **Repeat runs.** Both tools match inline comments by title and path,
  or by the code they point to. Each tool edits its own comments.
  feature-complete uses the `fc-` [marker family](../reference/glossary.md#marker-family)
  and one `feature-complete` check per head commit.

The GitHub tests replay [recorded replies from lgtmaybe](https://github.com/MattJColes/lgtmaybe/tree/700e63c/tests/github/fixtures).
A weekly job compares those files and the sources for the other test cases
with lgtmaybe's main branch. It opens an issue when they change.
