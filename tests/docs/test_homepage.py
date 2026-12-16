import re
from pathlib import Path

_ROOT = Path(__file__).parents[2]


def test_homepage_shows_the_pipeline() -> None:
    homepage = (_ROOT / "docs/index.md").read_text(encoding="utf-8")

    assert "```mermaid\nflowchart LR" in homepage
    for stage in ("Intent", "Boot", "Exercise", "Sweep", "Test audit", "Verdict"):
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
        "no secrets",
        "evidence",
        "lgtmaybe",
    ):
        assert feature in overview


def test_homepage_lists_every_verdict() -> None:
    homepage = (_ROOT / "docs/index.md").read_text(encoding="utf-8")
    for verdict in ("verified", "partially_verified", "failed", "not_runnable", "not_applicable"):
        assert f"`{verdict}`" in homepage


def test_homepage_says_how_to_get_it() -> None:
    """No release has shipped: the home page says fcx is built from source and
    runs on your machine. Update this test when the first release ships."""
    homepage = (_ROOT / "docs/index.md").read_text(encoding="utf-8")
    assert "from source" in homepage
    assert "your own machine" in homepage


def test_homepage_claims_only_what_runs() -> None:
    """Posting to forges, CI and the security probe are not built yet."""
    homepage = (_ROOT / "docs/index.md").read_text(encoding="utf-8").casefold()
    unbuilt_features = (
        "github action",
        "gitlab",
        "gitea",
        "azure devops",
        "security probe",
        "probes for",
    )
    for unbuilt in unbuilt_features:
        assert unbuilt not in homepage, f"the home page claims {unbuilt!r}"
