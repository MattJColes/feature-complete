"""Living specs keep lgtmaybe's OpenSpec shape.

openspec validate checks most of this. These tests add the rules it does not:
a 40-line cap per requirement section, and WHEN and THEN in every scenario.
Anchors binding requirements to code are checked in test_anchors.py.
"""

import re
from pathlib import Path

import pytest

SPECS = sorted((Path(__file__).resolve().parents[2] / "openspec" / "specs").glob("*/spec.md"))
MAX_SECTION_LINES = 40
EXPECTED = {
    "cli-and-local",
    "run-contract",
    "manifest-and-boot",
    "feature-map",
    "intent-and-criteria",
    "exercise-and-evidence",
    "evidence-delivery",
    "test-audit",
    "security-probe",
    "verdict-and-gating",
    "forge-posting",
    "slash-commands",
    "durability",
    "sandbox-hardening",
    "cost-and-budget",
    "distribution",
    "dependencies",
}


def sections(text: str) -> list[tuple[str, list[str]]]:
    out: list[tuple[str, list[str]]] = []
    for line in text.splitlines():
        if line.startswith("### Requirement:"):
            out.append((line, []))
        elif line.startswith("## ") and out:
            out.append(("(end)", []))
        elif out:
            out[-1][1].append(line)
    return [s for s in out if s[0] != "(end)"]


def test_every_capability_exists():
    assert {p.parent.name for p in SPECS} == EXPECTED


@pytest.mark.parametrize("path", SPECS, ids=lambda p: p.parent.name)
def test_spec_shape(path: Path):
    text = path.read_text(encoding="utf-8")
    assert text.startswith(f"# {path.parent.name} Specification\n")
    assert "## Purpose" in text and "## Requirements" in text
    secs = sections(text)
    assert secs, "no requirements"
    for heading, body in secs:
        assert len(body) + 1 <= MAX_SECTION_LINES, f"{heading} is {len(body) + 1} lines"
        first = next(line for line in body if line.strip())
        assert re.search(r"\b(SHALL|MUST)\b", first), f"{heading}: first line lacks SHALL/MUST"
        scenarios = "\n".join(body).split("#### Scenario:")[1:]
        assert scenarios, f"{heading}: no scenario"
        for sc in scenarios:
            assert "- **WHEN**" in sc and "- **THEN**" in sc, f"{heading}: scenario lacks WHEN/THEN"


@pytest.mark.parametrize("path", SPECS, ids=lambda p: p.parent.name)
def test_no_em_dashes(path: Path):
    assert "—" not in path.read_text(encoding="utf-8")
