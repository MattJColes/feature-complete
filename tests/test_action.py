"""Exercise the composite action's shell against a recording Docker executable."""

from __future__ import annotations

import json
import re
import shutil
import subprocess
from pathlib import Path

import pytest
import yaml

_ROOT = Path(__file__).parents[1]
_INPUTS = {
    "FC_COMMAND": "command",
    "FC_BASE_PATH": "base-path",
    "FC_HEAD_PATH": "head-path",
    "FC_OUTPUT": "output",
    "FC_INPUT": "input",
    "FC_RUN_ID": "run-id",
    "FC_HEAD_SHA": "head-sha",
    "FC_POST_IDENTITY": "post-identity",
}
_GITHUB = {
    "GITHUB_TOKEN",
    "GITHUB_EVENT_NAME",
    "GITHUB_REPOSITORY",
    "GITHUB_EVENT_PATH",
    "GITHUB_RUN_ID",
}
_CLOUD = set(
    """
AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY AWS_SESSION_TOKEN AWS_REGION
AWS_ROLE_ARN GCP_WIF_PROVIDER GCP_SERVICE_ACCOUNT
AZURE_CLIENT_ID AZURE_TENANT_ID
ACTIONS_ID_TOKEN_REQUEST_URL ACTIONS_ID_TOKEN_REQUEST_TOKEN
""".split()
)
_MODEL = set(
    """
ANTHROPIC_API_KEY ANTHROPIC_BASE_URL OPENAI_API_KEY OPENAI_BASE_URL OPENAI_ORG_ID
OPENAI_PROJECT_ID OPENROUTER_API_KEY ZAI_API_KEY ZAI_API_BASE AZURE_API_KEY AZURE_API_BASE
AZURE_API_VERSION AZURE_OPENAI_API_KEY AZURE_OPENAI_ENDPOINT AZURE_CLIENT_SECRET
GOOGLE_CLOUD_PROJECT VERTEXAI_PROJECT VERTEXAI_LOCATION GOOGLE_CLOUD_LOCATION GOOGLE_CLOUD_REGION
""".split()
)
_STORE = {
    "FC_POST_IDENTITY",
    "R2_ACCESS_KEY_ID",
    "R2_SECRET_ACCESS_KEY",
    "AZURE_STORAGE_ACCOUNT",
}


def test_marketplace_badge_matches_the_purple_viewfinder() -> None:
    action = yaml.safe_load((_ROOT / "action.yml").read_text(encoding="utf-8"))
    assert action["branding"] == {"icon": "maximize", "color": "purple"}


def _step() -> dict:
    action = yaml.safe_load((_ROOT / "action.yml").read_text())
    assert action["runs"]["using"] == "composite"
    for step in action["runs"]["steps"]:
        if "uses" in step:
            assert re.fullmatch(r"[\w./-]+@[0-9a-f]{40}", step["uses"])
    (shell,) = action["runs"]["steps"]
    assert shell["shell"] == "bash"
    for var, name in _INPUTS.items():
        assert name in action["inputs"]
        assert shell["env"][var] == "${{ inputs." + name + " }}"
    assert "${{ inputs." not in shell["run"]
    return shell


def _docker_args(tmp_path: Path, command: str) -> list[str]:
    step = _step()
    tools = tmp_path / "tools"
    tools.mkdir()
    workspace = tmp_path / "work tree"
    workspace.mkdir()
    for name, script in {
        "docker": """printf '%s\\0' "$@" >> "$RECORD"
printf '\\0' >> "$RECORD" """,
        "stat": "echo 4321",
    }.items():
        exe = tools / name
        exe.write_text("#!/bin/sh\n" + script + "\n")
        exe.chmod(0o700)
    # No checkout code or network clients should run on the host.
    for tool in ("jq", "bash", "id"):
        path = shutil.which(tool)
        assert path, f"test needs {tool}"
        (tools / tool).symlink_to(path)
    record = tmp_path / "invocations"
    event = tmp_path / "event.json"
    event.write_text("{}")
    env = {
        "PATH": str(tools),
        "RECORD": str(record),
        "GITHUB_WORKSPACE": str(workspace),
        "GITHUB_ACTION_PATH": str(_ROOT),
        "GITHUB_REPOSITORY": "acme/app",
        "GITHUB_EVENT_PATH": str(event),
        "GITHUB_EVENT_NAME": {
            "verify": "pull_request",
            "post": "workflow_run",
            "comment": "issue_comment",
        }[command],
        "GITHUB_RUN_ID": "999",
        "GITHUB_TOKEN": "fixture-forge",
        "ANTHROPIC_API_KEY": "fixture-model",
        "R2_ACCESS_KEY_ID": "fixture-store-id",
        "R2_SECRET_ACCESS_KEY": "fixture-store-key",
        "AWS_ACCESS_KEY_ID": "fixture-access",
        "AWS_SECRET_ACCESS_KEY": "fixture-secret",
        "ACTIONS_ID_TOKEN_REQUEST_TOKEN": "fixture-oidc",
        "ACTIONS_ID_TOKEN_REQUEST_URL": "https://issuer.invalid",
        "AWS_UNRELATED": "fixture-private",
        "GITHUB_OTHER_SECRET": "fixture-other",
        "UNRELATED_SECRET": "fixture-other",
        "FC_COMMAND": command,
        "FC_BASE_PATH": "base",
        "FC_HEAD_PATH": "head",
        "FC_OUTPUT": "fc-out",
        "FC_INPUT": "fc-in",
        "FC_RUN_ID": "777",
        "FC_HEAD_SHA": "a" * 40,
        "FC_POST_IDENTITY": "github-app",
    }
    subprocess.run(
        ["bash", "-eo", "pipefail", "-c", step["run"]],
        cwd=workspace,
        env=env,
        check=True,
        timeout=10,
    )
    data = record.read_bytes()
    assert data.count(b"\0\0") == 1, "expected exactly one Docker invocation"
    args = data.rstrip(b"\0").decode().split("\0")
    assert args[0] == "run"
    assert not any(
        arg.startswith(("--env-file", "--env=", "--privileged", "--entrypoint")) for arg in args
    )
    assert not any("fixture-" in arg for arg in args), "credential exposed in Docker arguments"
    assert any(f"{workspace}:{workspace}" in arg for arg in args)
    if command == "verify":
        assert "/var/run/docker.sock:/var/run/docker.sock" in " ".join(args)
        assert "4321" in args
    return args


@pytest.mark.parametrize("command", ["verify", "post", "comment"])
def test_action_runs_the_release_image_with_job_credentials(tmp_path: Path, command: str) -> None:
    args = _docker_args(tmp_path, command)
    version = json.loads((_ROOT / ".release-please-manifest.json").read_text())["."]
    image = f"ghcr.io/mattjcoles/feature-complete:{version}"
    head = args.index(image)
    assert "--entrypoint" not in args[:head]
    cli = args[head + 1 :]
    assert cli[:2] == ["github", command]
    expected = {
        "verify": {"--base-path": "base", "--head-path": "head", "--output": "fc-out"},
        "post": {"--input": "fc-in", "--run-id": "777", "--head-sha": "a" * 40},
        "comment": {},
    }[command]
    assert len(cli) == 2 + len(expected) * 2
    assert dict(zip(cli[2::2], cli[3::2], strict=True)) == expected
    forwarded = set()
    for i, arg in enumerate(args[:head]):
        if arg in {"-e", "--env"}:
            key, sep, _ = args[i + 1].partition("=")
            assert not sep or key in {"HOME", "FC_SELF_CONTAINER"}
            forwarded.add(key)
        elif arg.startswith("-e"):
            pytest.fail(f"unexpected environment flag {arg}")
    allowed = _GITHUB | {
        "HOME",
    }
    if command == "verify":
        allowed |= _CLOUD | _MODEL | {"FC_SELF_CONTAINER"}
        assert "ANTHROPIC_API_KEY" in forwarded
    elif command == "post":
        allowed |= _CLOUD | _STORE
        assert _STORE | {"GITHUB_RUN_ID"} <= forwarded
    if command != "comment":
        assert {
            "ACTIONS_ID_TOKEN_REQUEST_URL",
            "ACTIONS_ID_TOKEN_REQUEST_TOKEN",
            "AWS_ACCESS_KEY_ID",
            "AWS_SECRET_ACCESS_KEY",
        } <= forwarded
    assert _GITHUB <= forwarded <= allowed


@pytest.mark.parametrize(
    "workflow", ["examples/github/verify.yml", ".github/workflows/action-e2e.yml"]
)
def test_merge_base_accepts_both_git_hash_formats(workflow: str, tmp_path: Path) -> None:
    steps = yaml.safe_load((_ROOT / workflow).read_text())["jobs"]["verify"]["steps"]
    script = next(s["run"] for s in steps if s.get("id") == "merge")
    gh = tmp_path / "gh"
    gh.write_text('#!/bin/sh\necho "$BASE"\n')
    gh.chmod(0o700)
    for length in (40, 41, 64):
        result = subprocess.run(
            ["/bin/bash", "-eo", "pipefail", "-c", script],
            env={
                "PATH": str(tmp_path),
                "BASE": "a" * length,
                "HEAD": "b" * length,
                "GITHUB_EVENT_NAME": "pull_request",
                "GITHUB_REPOSITORY": "acme/app",
                "GITHUB_OUTPUT": str(tmp_path / "output"),
            },
            timeout=5,
            check=False,
        )
        assert (result.returncode == 0) == (length in (40, 64))
