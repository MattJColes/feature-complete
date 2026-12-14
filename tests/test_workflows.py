"""Repo workflows follow the supply-chain rules the examples follow.

Every third-party action is pinned by a full commit SHA with a version
comment, so Dependabot can move both and a moved tag cannot change what runs.
Every workflow sets top-level permissions, so no job gets the default
read-write token by accident.
"""

from __future__ import annotations

import re
from pathlib import Path

import pytest
import yaml

_ROOT = Path(__file__).parents[1]
_WORKFLOWS = sorted((_ROOT / ".github/workflows").glob("*.yml"))
_PINNED = re.compile(r"^[\w.-]+/[\w./-]+@[0-9a-f]{40} # v\d")


def _uses_lines(path: Path) -> list[str]:
    return [
        line.split("uses:", 1)[1].strip()
        for line in path.read_text(encoding="utf-8").splitlines()
        if re.match(r"^\s*(-\s+)?uses:", line)
    ]


def test_there_are_workflows() -> None:
    names = {p.name for p in _WORKFLOWS}
    assert {"ci.yml", "docs.yml", "commitlint.yml", "release-please.yml"} <= names


@pytest.mark.parametrize("path", _WORKFLOWS, ids=lambda p: p.name)
def test_actions_are_pinned_by_sha(path: Path) -> None:
    for uses in _uses_lines(path):
        if uses.startswith("./"):
            continue
        assert _PINNED.match(uses), f"{path.name}: not pinned by SHA with a version comment: {uses}"


@pytest.mark.parametrize("path", _WORKFLOWS, ids=lambda p: p.name)
def test_workflows_set_permissions(path: Path) -> None:
    data = yaml.safe_load(path.read_text(encoding="utf-8"))
    assert "permissions" in data, f"{path.name}: no top-level permissions"


@pytest.mark.parametrize("path", _WORKFLOWS, ids=lambda p: p.name)
def test_checkouts_do_not_keep_the_token(path: Path) -> None:
    """A checkout that keeps credentials leaves the token on disk for later steps."""
    data = yaml.safe_load(path.read_text(encoding="utf-8"))
    for job_name, job in data.get("jobs", {}).items():
        for step in job.get("steps", []):
            if str(step.get("uses", "")).startswith("actions/checkout@"):
                assert step.get("with", {}).get("persist-credentials") is False, (
                    f"{path.name} {job_name}: checkout without persist-credentials: false"
                )


def test_the_ci_gate_needs_every_job() -> None:
    data = yaml.safe_load((_ROOT / ".github/workflows/ci.yml").read_text(encoding="utf-8"))
    jobs = set(data["jobs"]) - {"check"}
    assert set(data["jobs"]["check"]["needs"]) == jobs
