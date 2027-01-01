"""The release pipeline is wired the way docs/how-to/releasing.md says.

release-please tags vX.Y.Z and calls release.yml, which runs GoReleaser,
attests what it built and keeps the generated Homebrew cask. Its homebrew
job installs that cask on macOS before it pushes it to the tap. ci.yml runs
the same GoReleaser config as a snapshot on every pull request, so a broken
config fails before a release does.
"""

from __future__ import annotations

import os
import re
import shutil
import subprocess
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


def test_release_please_queues_pushes_until_publication_finishes() -> None:
    concurrency = _load("release-please.yml")["concurrency"]
    assert concurrency["group"] == "release-please-main"
    assert concurrency["queue"] == "max"
    assert concurrency["cancel-in-progress"] is False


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
    assert checkout["with"]["ref"] == "refs/tags/${{ inputs.tag }}"
    (release,) = _steps(job, "goreleaser/goreleaser-action")
    assert release["with"]["args"] == "release --clean"
    assert re.fullmatch(r"v2\.\d+\.\d+", release["with"]["version"]), "GoReleaser is not pinned"
    attest = _steps(job, "actions/attest-build-provenance")
    subjects = {s["with"].get("subject-checksums") or s["with"].get("subject-name") for s in attest}
    assert subjects == {"dist/checksums.txt", "ghcr.io/mattjcoles/feature-complete"}
    (cask,) = _steps(job, "actions/upload-artifact")
    assert cask["with"]["path"] == "dist/homebrew/Casks/feature-complete.rb"


def test_release_checks_the_latest_stable_tag_before_either_job_writes(tmp_path: Path) -> None:
    data = _load("release.yml")
    queue = data["concurrency"]
    assert queue["group"] == "release-publish"
    assert queue["cancel-in-progress"] is False
    assert queue["queue"] == "max"
    # A maintainer can retry just the failed cask job after a newer release.
    checkout, guard = data["jobs"]["goreleaser"]["steps"][:2]
    assert data["jobs"]["homebrew"]["steps"][:2] == [checkout, guard]
    assert checkout["with"]["fetch-depth"] == 0
    assert guard["env"]["TAG"] == "${{ inputs.tag }}"

    def git(*args: str) -> None:
        subprocess.run(["git", *args], cwd=tmp_path, check=True, timeout=5)

    def allowed(tag: str = "v1.10.0", ref: str = "refs/heads/main") -> bool:
        result = subprocess.run(
            ["/bin/bash", "-c", guard["run"]],
            cwd=tmp_path,
            env={"PATH": os.environ["PATH"], "TAG": tag, "GITHUB_REF": ref},
            timeout=5,
            check=False,
        )
        return result.returncode == 0

    git("init", "-b", "main")
    git("config", "user.name", "Test")
    git("config", "user.email", "t@example.org")
    git("config", "commit.gpgSign", "false")
    manifest = tmp_path / ".release-please-manifest.json"
    manifest.write_text('{".":"1.10.0"}')
    git("add", ".")
    git("commit", "-m", "Release")
    git("update-ref", "refs/remotes/origin/main", "HEAD")
    git("update-ref", "refs/remotes/origin/v1.10.0", "HEAD")
    assert not allowed()
    git("tag", "v1.10.0")
    assert not allowed()
    git("update-ref", "-d", "refs/remotes/origin/v1.10.0")
    git("tag", "v1.9.0")
    git("tag", "v2.0.0-rc.1")
    assert allowed()
    assert not allowed(ref="refs/heads/other")
    assert not allowed("v2.0.0-rc.1")
    manifest.write_text('{".":"1.9.0"}')
    assert not allowed()
    manifest.write_text('{".":"1.10.0"}')
    git("tag", "v2.0.0")
    assert not allowed()
    git("tag", "-d", "v2.0.0")
    git("commit", "--allow-empty", "-m", "Later")
    git("update-ref", "refs/remotes/origin/main", "HEAD")
    assert not allowed()
    git("checkout", "--detach", "v1.10.0")
    assert allowed(), "main can advance after tagging"
    git("update-ref", "-d", "refs/remotes/origin/main")
    assert not allowed()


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
    _, tap = _steps(job, "actions/checkout")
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


def test_release_moves_the_action_major_tag_only_after_publishing_the_image(tmp_path: Path) -> None:
    job = _load("release.yml")["jobs"]["goreleaser"]
    steps = job["steps"]
    (release,) = _steps(job, "goreleaser/goreleaser-action")
    (digest,) = [s for s in steps if s.get("id") == "image"]
    (move,) = [s for s in steps if "gh api" in s.get("run", "") and "refs" in s["run"]]
    assert steps.index(release) < steps.index(digest) < steps.index(move)
    assert move["env"]["TAG"] == "${{ inputs.tag }}"
    script = move["run"]
    # Reject a checkout that no longer matches the release tag before
    # making any write. Keep all API traffic inside the test.
    for command, body in {
        "git": """case "$*" in
          "rev-parse HEAD") echo "$HEAD_SHA" ;;
          "rev-parse $TAG^{commit}") echo "$TAG_SHA" ;;
          "tag --list "*) echo "$LATEST" ;;
          "show-ref --verify --quiet refs/tags/v12") exit "$EXISTS" ;;
          *) exit 2 ;;
        esac""",
        "gh": 'echo "$*" >> "$RECORD"',
    }.items():
        exe = tmp_path / command
        exe.write_text("#!/bin/sh\n" + body + "\n")
        exe.chmod(0o700)
    for tool in ("jq", "sed"):
        path = shutil.which(tool)
        assert path
        (tmp_path / tool).symlink_to(path)
    (tmp_path / ".release-please-manifest.json").write_text('{".":"12.3.4"}')
    record = tmp_path / "writes"
    env = {
        "PATH": str(tmp_path),
        "GITHUB_REPOSITORY": "acme/app",
        "RECORD": str(record),
        "TAG": "v12.3.4",
        "LATEST": "v12.3.4",
        "EXISTS": "0",
        "HEAD_SHA": "a" * 40,
        "TAG_SHA": "b" * 40,
    }
    args = ["/bin/bash", "-eo", "pipefail", "-c", script]
    mismatch = subprocess.run(args, env=env, cwd=tmp_path, timeout=5, check=False)
    assert mismatch.returncode != 0
    assert not record.exists()
    env["HEAD_SHA"] = env["TAG_SHA"]
    subprocess.run(args, env=env, cwd=tmp_path, timeout=5, check=True)
    writes = record.read_text().splitlines()
    assert any("refs/tags/v12 " in line and "force=true" in line for line in writes)
    assert all("sha=" + env["TAG_SHA"] in line for line in writes if "force=true" in line)
    assert not any("v12.3.4" in line and "force=true" in line for line in writes)
    record.unlink()
    env["EXISTS"] = "1"
    subprocess.run(args, env=env, cwd=tmp_path, timeout=5, check=True)
    create = record.read_text()
    assert "ref=refs/tags/v12 " in create and "force=true" not in create
    record.unlink()
    env["LATEST"] = "v12.3.5"
    subprocess.run(args, env=env, cwd=tmp_path, timeout=5, check=True)
    assert not record.exists(), "publishing an older release must not roll back the major tag"


def test_release_please_uses_a_repository_scoped_app_token() -> None:
    workflow = _load("release-please.yml")
    job = workflow["jobs"]["release-please"]
    assert workflow["permissions"] == {"contents": "read"}
    (mint,) = _steps(job, "actions/create-github-app-token")
    assert mint["with"] == {
        "client-id": "${{ vars.RELEASE_PLEASE_APP_CLIENT_ID }}",
        "private-key": "${{ secrets.RELEASE_PLEASE_APP_PRIVATE_KEY }}",
    }
    (release,) = _steps(job, "googleapis/release-please-action")
    assert job["steps"].index(mint) < job["steps"].index(release)
    assert release["with"]["token"] == "${{ steps." + mint["id"] + ".outputs.token }}"
