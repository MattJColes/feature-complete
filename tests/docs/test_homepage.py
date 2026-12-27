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
    homepage = (_ROOT / "docs/index.md").read_text(encoding="utf-8")
    assert "from source" in homepage
    assert "your own machine" in homepage
    assert "(how-to/install-the-cli.md)" in homepage


def test_homepage_claims_only_what_runs() -> None:
    homepage = (_ROOT / "docs/index.md").read_text(encoding="utf-8").casefold()
    assert "(how-to/verify-pull-requests-in-github-actions.md)" in homepage
    assert "(how-to/verify-merge-requests-in-gitlab.md)" in homepage
    assert "preview" in homepage
    assert "come next" not in " ".join(homepage.split())
    for unbuilt in ("gitea", "azure devops", "security probe", "probes for"):
        assert unbuilt not in homepage, f"the home page claims {unbuilt!r}"


def test_tutorial_keeps_doctor_evidence_out_of_the_change() -> None:
    tutorial = (_ROOT / "docs/tutorial/verify-your-first-change.md").read_text()
    assert tutorial.index("'.fc/' >> .gitignore") < tutorial.index("git add -A")
