"""The site documents only what runs.

A page for a planned feature is written in the pull request that builds it,
so no page on the site is an outline: none carries the "Outline" note or a
``TODO(...)`` placeholder. See docs/how-to/write-docs.md.
"""

from __future__ import annotations

import re
from pathlib import Path

import pytest

_ROOT = Path(__file__).parents[2]
_MARKER = re.compile(r"TODO\(([^)]*)\)")


def _prose(path: Path) -> str:
    """The page without fenced code or inline code, where markers are examples."""
    text = path.read_text(encoding="utf-8")
    text = re.sub(r"^(```|~~~).*?^\1", "", text, flags=re.MULTILINE | re.DOTALL)
    return re.sub(r"`[^`\n]*`", "", text)


def _pages() -> list[str]:
    return sorted(p.relative_to(_ROOT).as_posix() for p in (_ROOT / "docs").rglob("*.md"))


@pytest.mark.parametrize("page", _pages())
def test_no_page_is_an_outline(page: str) -> None:
    path = _ROOT / page
    assert '!!! note "Outline"' not in path.read_text(encoding="utf-8"), (
        f"{page} is an outline; document a feature once it runs"
    )
    markers = _MARKER.findall(_prose(path))
    assert not markers, f"{page} has placeholders: {markers}"
