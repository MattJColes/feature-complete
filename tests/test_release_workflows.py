"""The release pipeline is wired the way docs/how-to/releasing.md says.

release-please tags vX.Y.Z and calls release.yml, which runs GoReleaser,
attests what it built and keeps the generated Homebrew cask. Its homebrew
job installs that cask on macOS before it pushes it to the tap. ci.yml runs
the same GoReleaser config as a snapshot on every pull request, so a broken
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
    assert set(data["jobs"]) == {"goreleaser", "homebrew"}
    job = data["jobs"]["goreleaser"]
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


def test_only_the_homebrew_job_holds_the_tap_token() -> None:
    """GoReleaser runs with the job token alone; the tap token never meets it."""
    jobs = _load("release.yml")["jobs"]
    used = {
        name: set(re.findall(r"secrets\.(\w+)", yaml.safe_dump(job))) for name, job in jobs.items()
    }
    assert used == {"goreleaser": {"GITHUB_TOKEN"}, "homebrew": {"HOMEBREW_TAP_TOKEN"}}


def test_release_please_hands_the_tap_token_to_release() -> None:
    """A called workflow sees only the secrets its caller passes.

    Without this, the homebrew job read an empty HOMEBREW_TAP_TOKEN on every
    release-please run, even with the repo secret set.
    """
    declared = _load("release.yml")["on"]["workflow_call"]["secrets"]
    assert declared == {"HOMEBREW_TAP_TOKEN": {"required": False}}
    jobs = _load("release-please.yml")["jobs"]
    (caller,) = [j for j in jobs.values() if j.get("uses") == "./.github/workflows/release.yml"]
    assert caller["secrets"] == {"HOMEBREW_TAP_TOKEN": "${{ secrets.HOMEBREW_TAP_TOKEN }}"}, (
        "pass only the tap token, never secrets: inherit"
    )


def test_the_cask_is_installed_before_it_is_pushed() -> None:
    job = _load("release.yml")["jobs"]["homebrew"]
    assert job["needs"] == "goreleaser"
    assert job["runs-on"].startswith("macos")
    runs = [s.get("run", "") for s in job["steps"]]
    install = next(i for i, r in enumerate(runs) if "brew install --cask" in r)
    push = next(i for i, r in enumerate(runs) if "git" in r and "push" in r)
    assert install < push, "the cask is pushed before it is installed"
    assert 'fcx version | grep -qx "fcx $VERSION"' in runs[install]
    (tap,) = _steps(job, "actions/checkout")
    assert tap["with"]["repository"] == "MattJColes/homebrew-tap"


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


def test_the_quarantine_hook_uses_the_install_steps_dsl() -> None:
    # install_steps is Homebrew's install steps DSL, not Ruby. The 0.2.1 cask
    # used Ruby's staged_path in it, and brew could not read the cask.
    config = yaml.safe_load((_ROOT / ".goreleaser.yaml").read_text(encoding="utf-8"))
    (cask,) = config["homebrew_casks"]
    post = cask["hooks"]["post"]
    assert set(post) == {"install_steps"}
    steps = post["install_steps"]
    assert "#{" not in steps, "Ruby interpolation does not work in install_steps"
    assert "system_command" not in steps
    assert steps.startswith("on_macos do")
    assert '"{{ .StagedPath }}/fcx", "{{ .StagedPath }}/fc-runner"' in steps
