"""Anchors bind living spec requirements to the code that implements them.

A requirement section in openspec/specs/<capability>/spec.md carries an
anchor comment once the task that builds it lands:

    <!-- anchor: run-contract.versions -->

The capability's anchors.yml maps each anchor id to an ast-grep rule. These
tests hold the convention ported from lgtmaybe:

- the anchor ids in a spec.md and its anchors.yml are the same set, and every
  id is unique across specs
- every anchor sits inside a requirement section
- every rule matches exactly one place in the Go code (none means the code
  moved and nobody re-pointed the rule; more than one means it is too loose)

Sections whose code does not exist yet have no anchor. Unlike lgtmaybe, that
is allowed, because the specs here were written before the code.
"""

from __future__ import annotations

import json
import re
import shutil
import subprocess
from pathlib import Path

import pytest
import yaml

ROOT = Path(__file__).resolve().parents[2]
SPECS = ROOT / "openspec" / "specs"
ANCHOR = re.compile(r"^<!-- anchor: (?P<id>[a-z0-9.-]+) -->$")
SCAN_TARGETS = ("cmd/", "internal/", "schemas/")


def _spec_anchors(spec: Path) -> list[tuple[str, int, str | None]]:
    """Return (id, line, enclosing requirement heading) for each anchor."""
    found = []
    heading = None
    for n, line in enumerate(spec.read_text(encoding="utf-8").splitlines(), 1):
        if line.startswith("### Requirement:"):
            heading = line
        elif line.startswith("## "):
            heading = None
        if m := ANCHOR.match(line.strip()):
            found.append((m["id"], n, heading))
    return found


def _sidecar_rules() -> dict[str, tuple[Path, dict]]:
    rules: dict[str, tuple[Path, dict]] = {}
    for sidecar in sorted(SPECS.glob("*/anchors.yml")):
        for anchor_id, rule in (yaml.safe_load(sidecar.read_text(encoding="utf-8")) or {}).items():
            assert anchor_id not in rules, f"anchor {anchor_id} is defined twice"
            rules[anchor_id] = (sidecar, rule)
    return rules


def test_spec_and_sidecar_anchor_ids_match() -> None:
    rules = _sidecar_rules()
    seen: set[str] = set()
    for spec in sorted(SPECS.glob("*/spec.md")):
        ids = [a[0] for a in _spec_anchors(spec)]
        assert len(ids) == len(set(ids)), f"{spec}: an anchor id repeats"
        assert not seen & set(ids), f"anchor ids reused across specs: {sorted(seen & set(ids))}"
        seen |= set(ids)
        sidecar = spec.parent / "anchors.yml"
        in_sidecar = {k for k, (path, _) in rules.items() if path == sidecar}
        assert set(ids) == in_sidecar, (
            f"{spec.parent.name}: only in spec.md {sorted(set(ids) - in_sidecar)}, "
            f"only in anchors.yml {sorted(in_sidecar - set(ids))}"
        )
    assert set(rules) == seen, f"rules with no spec: {sorted(set(rules) - seen)}"


def test_anchors_sit_inside_a_requirement() -> None:
    for spec in sorted(SPECS.glob("*/spec.md")):
        for anchor_id, line, heading in _spec_anchors(spec):
            assert heading, f"{spec}:{line}: anchor {anchor_id} is outside a requirement"


def test_every_rule_matches_exactly_one_place() -> None:
    rules = _sidecar_rules()
    if not rules:
        pytest.skip("no anchors yet")
    binary = shutil.which("ast-grep")
    assert binary, "ast-grep is missing; it comes with the dev group (uv sync --group dev)"
    problems = []
    for anchor_id, (sidecar, rule) in rules.items():
        inline = yaml.safe_dump(
            {
                "id": anchor_id,
                "language": rule.get("language", "go"),
                "files": rule["files"],
                "rule": rule["rule"],
            },
            sort_keys=False,
        )
        out = subprocess.run(
            [binary, "scan", "--inline-rules", inline, "--json=compact", *SCAN_TARGETS],
            cwd=ROOT,
            capture_output=True,
            text=True,
            check=True,
            timeout=120,
        ).stdout
        hits = [f"{m['file']}:{m['range']['start']['line'] + 1}" for m in json.loads(out or "[]")]
        if len(hits) != 1:
            problems.append(f"{anchor_id} ({sidecar.name}) matched {', '.join(hits) or 'nothing'}")
    assert not problems, "each anchor rule must match exactly one place:\n  " + "\n  ".join(
        problems
    )
