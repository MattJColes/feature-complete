"""The release pipeline is wired the way docs/how-to/releasing.md says.

release-please tags vX.Y.Z and calls release.yml, which runs GoReleaser,
attests what it built and keeps the generated Homebrew cask. ci.yml runs the
same GoReleaser config as a snapshot on every pull request, so a broken
config fails before a release does.
"""

from __future__ import annotations

import re
from pathlib import Path

import yaml

_ROOT = Path(__file__).parents[1]
_WORKFLOWS = _ROOT / ".github/workflows"


def _load(name: str) -> dict:
    data = yaml.safe_load((_WORKFLOWS / name).read_text(encoding="utf-8"))
    # PyYAML reads the bare key `on` as True.
    data["on"] = data.pop(True, data.get("on"))
    return data


def _steps(job: dict, action: str) -> list[dict]:
    return [s for s in job.get("steps", []) if str(s.get("uses", "")).startswith(action + "@")]


def test_release_please_calls_release_once_it_tags() -> None:
    jobs = _load("release-please.yml")["jobs"]
    callers = [j for j in jobs.values() if j.get("uses") == "./.github/workflows/release.yml"]
    assert len(callers) == 1, "release-please.yml does not call release.yml exactly once"
    job = callers[0]
    assert job["needs"] == "release-please"
    assert "release_created == 'true'" in job["if"]
    assert job["with"]["tag"] == "${{ needs.release-please.outputs.tag_name }}"
    assert job["permissions"] == {
        "contents": "write",
        "packages": "write",
        "id-token": "write",
        "attestations": "write",
    }


def test_release_publishes_and_attests() -> None:
    data = _load("release.yml")
    assert data["permissions"] == {"contents": "read"}
    assert data["on"]["workflow_call"]["inputs"]["tag"]["required"] is True
    assert "workflow_dispatch" in data["on"]
    (job,) = data["jobs"].values()
    (checkout,) = _steps(job, "actions/checkout")
    assert checkout["with"]["ref"] == "${{ inputs.tag }}"
    (release,) = _steps(job, "goreleaser/goreleaser-action")
    assert release["with"]["args"] == "release --clean"
    assert re.fullmatch(r"v2\.\d+\.\d+", release["with"]["version"]), "GoReleaser is not pinned"
    attest = _steps(job, "actions/attest-build-provenance")
    subjects = {s["with"].get("subject-checksums") or s["with"].get("subject-name") for s in attest}
    assert subjects == {"dist/checksums.txt", "ghcr.io/mattjcoles/feature-complete"}
    (cask,) = _steps(job, "actions/upload-artifact")
    assert cask["with"]["path"] == "dist/homebrew/Casks/feature-complete.rb"


def test_release_uses_no_secret_but_the_job_token() -> None:
    text = (_WORKFLOWS / "release.yml").read_text(encoding="utf-8")
    assert set(re.findall(r"secrets\.(\w+)", text)) == {"GITHUB_TOKEN"}


def test_ci_builds_every_target_as_a_snapshot() -> None:
    jobs = _load("ci.yml")["jobs"]
    snapshot = [
        name
        for name, job in jobs.items()
        for step in _steps(job, "goreleaser/goreleaser-action")
        if "--snapshot" in step["with"]["args"]
    ]
    assert snapshot == ["release-snapshot"]
    assert "release-snapshot" in jobs["check"]["needs"]
