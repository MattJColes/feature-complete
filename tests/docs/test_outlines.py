"""Outline pages and the MVP task plan stay in step.

Tutorial and how-to pages are outlines until their feature exists. A
placeholder reads ``TODO(task-N)`` for an MVP task, or ``TODO(phase-2)``,
``TODO(phase-3)``, ``TODO(phase-4)`` or ``TODO(later)`` for work after the
MVP. A ``TODO(task-N)`` may only sit on a page that task N's **Docs:** line in
openspec/changes/0001-mvp/tasks.md names, so the task that builds a feature
finds every placeholder it has to fill.
"""

from __future__ import annotations

import re
from pathlib import Path

import pytest

_ROOT = Path(__file__).parents[2]
_TASKS = _ROOT / "openspec/changes/0001-mvp/tasks.md"
_MARKER = re.compile(r"TODO\(([^)]*)\)")
_VALID_LATER = {"phase-2", "phase-3", "phase-4", "later"}


def _task_docs() -> dict[int, set[str]]:
    """Map each MVP task number to the docs pages its Docs line names."""
    docs: dict[int, set[str]] = {}
    current: int | None = None
    for line in _TASKS.read_text(encoding="utf-8").splitlines():
        heading = re.match(r"^## (\d+)\. ", line)
        if heading:
            current = int(heading.group(1))
            docs[current] = set()
        elif current is not None and line.startswith("- **Docs:**"):
            docs[current] |= set(re.findall(r"`(docs/[^`]+\.md)`", line))
    return docs


def _prose(page: str) -> str:
    """The page without fenced code or inline code, where markers are examples."""
    text = (_ROOT / page).read_text(encoding="utf-8")
    text = re.sub(r"^(```|~~~).*?^\1", "", text, flags=re.MULTILINE | re.DOTALL)
    return re.sub(r"`[^`\n]*`", "", text)


def _outline_pages() -> list[str]:
    pages = [*(_ROOT / "docs/how-to").glob("*.md"), *(_ROOT / "docs/tutorial").glob("*.md")]
    return sorted(p.relative_to(_ROOT).as_posix() for p in pages)


_DOCS = _task_docs()


def test_the_task_plan_parses() -> None:
    assert sorted(_DOCS) == list(range(1, 25))
    assert all(_DOCS.values()), "every MVP task names at least one docs page"


def test_every_page_a_task_names_exists() -> None:
    missing = sorted(p for pages in _DOCS.values() for p in pages if not (_ROOT / p).is_file())
    assert not missing, f"tasks.md names pages that do not exist: {missing}"


@pytest.mark.parametrize("page", _outline_pages())
def test_todo_markers_name_a_task_that_owns_the_page(page: str) -> None:
    for marker in _MARKER.findall(_prose(page)):
        if marker in _VALID_LATER:
            continue
        match = re.fullmatch(r"task-(\d+)", marker)
        assert match, f"{page}: TODO({marker}) is not task-N, phase-2..4 or later"
        task = int(match.group(1))
        assert task in _DOCS, f"{page}: TODO({marker}) names no MVP task"
        assert page in _DOCS[task], f"{page}: task {task}'s Docs line does not name this page"


@pytest.mark.parametrize("page", _outline_pages())
def test_an_outline_says_so(page: str) -> None:
    """A page with placeholders carries the Outline note, and the reverse."""
    text = (_ROOT / page).read_text(encoding="utf-8")
    has_markers = bool(_MARKER.search(_prose(page)))
    has_note = '!!! note "Outline"' in text
    assert has_markers == has_note, (
        f"{page}: {'TODO markers without' if has_markers else 'an Outline note without'} "
        "the other. Remove the note once every placeholder is filled."
    )
