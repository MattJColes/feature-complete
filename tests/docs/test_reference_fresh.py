"""Verify that the generated reference pages match the committed files.

If a test fails, run `uv run python docs/generate_reference.py` and commit the
updated files.
"""

import sys
from pathlib import Path

# Allow importing the generator without it being a package.
sys.path.insert(0, str(Path(__file__).parent.parent.parent / "docs"))

from generate_reference import CLI_OUT, MANIFEST_OUT, generate_cli, generate_manifest  # noqa: E402


def test_manifest_reference_matches_committed_file() -> None:
    assert generate_manifest() == MANIFEST_OUT.read_text(encoding="utf-8"), (
        "docs/reference/manifest.md is stale. "
        "Run `uv run python docs/generate_reference.py` and commit the result."
    )


def test_cli_reference_matches_committed_file() -> None:
    assert generate_cli() == CLI_OUT.read_text(encoding="utf-8"), (
        "docs/reference/cli.md is stale. "
        "Run `uv run python docs/generate_reference.py` and commit the result."
    )


def test_every_manifest_key_is_described() -> None:
    """A key with no description renders as a blank cell, which reads as a gap."""
    for line in MANIFEST_OUT.read_text(encoding="utf-8").splitlines():
        if line.startswith("| `"):
            assert not line.rstrip().endswith("|  |"), f"undescribed key: {line}"
