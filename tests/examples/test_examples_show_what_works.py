"""The manifests and Feature Map users copy show only what works today.

Planned manifest keys live in one reference manifest, named as such, so the
schema check still covers them.
"""

import re
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[2]
EXAMPLES = ROOT / "examples"
MANIFESTS = EXAMPLES / "manifests"
REFERENCE = MANIFESTS / "full-schema.reference.yml"

# Keys the schema accepts but nothing reads yet. docs/generate_reference.py
# keeps the top-level ones off the manifest reference page for the same
# reason.
PLANNED_KEYS = (
    ("security",),
    ("triggers",),
    ("evidence",),
    ("surfaces", "api", "openapi"),
    ("app", "stop"),
    ("tests", "mutation"),
)


def _has(doc, path):
    for key in path:
        if not isinstance(doc, dict) or key not in doc:
            return False
        doc = doc[key]
    return True


def _copyable():
    paths = sorted(p for p in MANIFESTS.glob("*.yml") if p != REFERENCE)
    assert paths, "no example manifests"
    return paths


def test_copyable_manifests_use_only_built_keys():
    for path in _copyable():
        doc = yaml.safe_load(path.read_text(encoding="utf-8"))
        used = [".".join(k) for k in PLANNED_KEYS if _has(doc, k)]
        assert not used, f"{path.name} uses planned keys {used}"


def test_reference_manifest_keeps_every_planned_key_covered():
    doc = yaml.safe_load(REFERENCE.read_text(encoding="utf-8"))
    missing = [".".join(k) for k in PLANNED_KEYS if not _has(doc, k)]
    assert not missing, f"{REFERENCE.name} lacks {missing}"
    assert "Do not copy" in REFERENCE.read_text(encoding="utf-8")


def test_copyable_examples_name_no_planned_command():
    planned = yaml.safe_load((ROOT / "docs" / "cli-planned.yml").read_text(encoding="utf-8"))
    names = [c["name"] for c in planned["commands"]]
    assert names, "docs/cli-planned.yml lists no commands"
    for path in [EXAMPLES / "feature-map.md", *_copyable()]:
        text = path.read_text(encoding="utf-8")
        for name in names:
            assert not re.search(rf"{re.escape(name)}\b", text), (
                f"{path.name} names {name}, which is not built"
            )
