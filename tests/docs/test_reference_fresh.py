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


def test_keys_for_unbuilt_features_stay_off_the_page() -> None:
    """The schema already accepts security, triggers and evidence, but the
    probe, CI triggers and evidence stores are not built, so a user reading
    the reference must not be told to set them."""
    page = generate_manifest()
    for key in ("security", "triggers", "evidence"):
        assert f"| `{key}" not in page, f"the manifest reference documents unbuilt `{key}`"


def test_unbuilt_nested_keys_stay_off_the_page() -> None:
    """surfaces.api.openapi is accepted but nothing reads it yet: the API
    tool and the probe do not use an OpenAPI document."""
    page = generate_manifest()
    assert "| `surfaces.api.openapi`" not in page
    # The mutation check is not built yet, so nothing under it is either.
    assert "| `tests.mutation" not in page
    assert "| `tests.timeout` |" in page
    api_row = next(line for line in page.splitlines() if line.startswith("| `surfaces.api` |"))
    assert "adds an OpenAPI document" not in api_row, (
        f"surfaces.api promises an unbuilt OpenAPI document: {api_row}"
    )
