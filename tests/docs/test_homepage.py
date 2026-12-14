import re
from pathlib import Path

_ROOT = Path(__file__).parents[2]


def test_homepage_shows_the_pipeline() -> None:
    homepage = (_ROOT / "docs/index.md").read_text(encoding="utf-8")

    assert "```mermaid\nflowchart LR" in homepage
    for stage in ("Intent", "Boot", "Exercise", "Test audit", "Security probe", "Verdict"):
        assert stage in homepage


def test_homepage_overview_is_concise_without_hiding_features() -> None:
    homepage = (_ROOT / "docs/index.md").read_text(encoding="utf-8")
    overview = homepage.split("## Start Here", 1)[0].casefold()

    assert len(re.findall(r"\b[\w'-]+\b", overview)) <= 450
    for feature in (
        "criteria",
        "sandbox",
        "browser",
        "revert check",
        "security",
        "evidence",
        "lgtmaybe",
    ):
        assert feature in overview


def test_homepage_lists_every_verdict() -> None:
    homepage = (_ROOT / "docs/index.md").read_text(encoding="utf-8")
    for verdict in ("verified", "partially_verified", "failed", "not_runnable", "not_applicable"):
        assert f"`{verdict}`" in homepage


def test_homepage_says_nothing_is_built_yet() -> None:
    """Remove this test, and the warning, when the first release ships."""
    homepage = (_ROOT / "docs/index.md").read_text(encoding="utf-8")
    assert "not built yet" in homepage
