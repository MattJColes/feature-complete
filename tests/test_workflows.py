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
_PINNED = re.compile(r"^[\w.-]+/[\w./-]+@[0-9a-f]{40}(?:[0-9a-f]{24})? # v\d")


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


@pytest.mark.parametrize(
    "workflow",
    [
        "examples/github/verify.yml",
        ".github/workflows/fc-verify.yml",
        ".github/workflows/action-e2e.yml",
    ],
)
def test_verify_restores_same_head_and_saves_every_attempt(workflow: str) -> None:
    steps = yaml.safe_load((_ROOT / workflow).read_text())["jobs"]["verify"]["steps"]
    cache = [s for s in steps if s.get("uses", "").startswith("actions/cache")]
    assert len(cache) == 2, "restore and save must be separate steps"
    restore, save = cache
    (verify,) = [s for s in steps if s.get("with", {}).get("command") == "verify"]
    assert steps.index(restore) < steps.index(verify) < steps.index(save)
    assert save["if"] in {"always()", "${{ always() }}"}
    for step, operation in ((restore, "restore"), (save, "save")):
        assert step["uses"] == f"actions/cache/{operation}@55cc8345863c7cc4c66a329aec7e433d2d1c52a9"
        paths = step["with"]["path"].splitlines()
        assert {p.strip().rstrip("/") for p in paths} == {
            ".fc-verify/.fc/state",
            ".fc-verify/evidence",
        }

    # A retry can only recover an earlier attempt of this workflow run.
    (prefix,) = restore["with"]["restore-keys"].strip().splitlines()
    assert prefix.startswith("fc-state-v1-${{ github.event_name }}-")
    if "workflow_dispatch" in yaml.safe_load((_ROOT / workflow).read_text())[True]:
        assert prefix.endswith(
            "${{ inputs.pr || github.event.pull_request.number }}-"
            "${{ inputs.head_sha || github.event.pull_request.head.sha }}-"
            "${{ github.run_id }}-"
        )
    else:
        assert prefix.endswith(
            "${{ github.event.pull_request.number }}-${{ github.event.pull_request.head.sha }}-"
            "${{ github.run_id }}-"
        )
    key = prefix + "${{ github.run_attempt }}"
    assert restore["with"]["key"] == save["with"]["key"] == key


@pytest.mark.parametrize(
    "workflow",
    [
        "examples/github/post.yml",
        ".github/workflows/action-e2e-post.yml",
        ".github/workflows/fc-post.yml",
    ],
)
def test_post_never_restores_or_saves_pull_request_state(workflow: str) -> None:
    jobs = yaml.safe_load((_ROOT / workflow).read_text())["jobs"]
    for job in jobs.values():
        for step in job["steps"]:
            assert not step.get("uses", "").startswith("actions/cache")


def test_dogfood_jobs_use_one_published_action_and_keep_the_model_in_verify() -> None:
    pins = set()
    for command in ("verify", "post", "comment"):
        path = _ROOT / ".github/workflows" / f"fc-{command}.yml"
        job = yaml.safe_load(path.read_text())["jobs"][command]
        (step,) = [s for s in job["steps"] if s.get("with", {}).get("command") == command]
        assert re.fullmatch(
            r"MattJColes/feature-complete@[0-9a-f]{40}(?:[0-9a-f]{24})?", step["uses"]
        )
        pins.add(step["uses"])
        assert ("secrets.OPENROUTER_API_KEY" in path.read_text()) == (command == "verify")
        if command != "verify":
            assert not _steps_using_checkout(job)
    assert len(pins) == 1


def _steps_using_checkout(job: dict) -> list[dict]:
    return [s for s in job["steps"] if s.get("uses", "").startswith("actions/checkout@")]


def test_writer_dispatch_can_reply_on_the_pull_request() -> None:
    for filename in ("examples/github/comment.yml", ".github/workflows/fc-comment.yml"):
        workflow = yaml.safe_load((_ROOT / filename).read_text())
        assert workflow["permissions"]["pull-requests"] == "write"


@pytest.mark.parametrize("prefix", ["examples/github/", ".github/workflows/fc-"])
@pytest.mark.parametrize(("job", "artifact"), [("verify", "fc-result"), ("post", "fc-report")])
def test_github_evidence_expires_after_fourteen_days(prefix: str, job: str, artifact: str) -> None:
    workflow = yaml.safe_load((_ROOT / f"{prefix}{job}.yml").read_text())
    steps = workflow["jobs"][job]["steps"]
    (upload,) = [
        s["with"] for s in steps if s.get("uses", "").startswith("actions/upload-artifact@")
    ]
    assert upload["name"] == artifact
    assert upload["retention-days"] == 14


@pytest.mark.parametrize("prefix", ["examples/github/", ".github/workflows/fc-"])
def test_writer_dispatch_posts_after_a_failed_or_successful_verification(prefix: str) -> None:
    verify = yaml.safe_load((_ROOT / f"{prefix}verify.yml").read_text())["jobs"]
    call = verify["post"]
    assert call["needs"] == "verify"
    assert call["uses"] == "./.github/workflows/fc-post.yml"
    assert "secrets" not in call
    assert "!cancelled()" in call["if"]
    assert "github.event_name == 'workflow_dispatch'" in call["if"]
    assert "github.event.repository.default_branch" in call["if"]
    assert "write" not in (
        verify["verify"]["permissions"].get("pull-requests"),
        verify["verify"]["permissions"].get("checks"),
    )
    post = yaml.safe_load((_ROOT / f"{prefix}post.yml").read_text())
    assert "workflow_call" in post[True]
    job = post["jobs"]["post"]
    assert "github.event.workflow_run.event == 'pull_request'" in job["if"]
    assert "github.event.workflow_run.event == 'workflow_dispatch'" not in job["if"]
    assert "github.event_name == 'workflow_dispatch'" in job["if"]
    assert not _steps_using_checkout(job)
    assert job["permissions"] == call["permissions"]
    (step,) = [s for s in job["steps"] if s.get("with", {}).get("command") == "post"]
    assert "github.run_id" in step["with"]["run-id"]
    assert "github.sha" in step["with"]["head-sha"]


def test_refresh_proposes_only_the_map_on_one_review_branch() -> None:
    path = _ROOT / "examples/github/map-refresh.yml"
    workflow = yaml.safe_load(path.read_text(encoding="utf-8"))
    assert workflow[True] == {"push": None}
    assert workflow["permissions"] == {"contents": "read"}
    job = workflow["jobs"]["refresh"]
    assert "github.ref_name == github.event.repository.default_branch" in job["if"]
    assert "github.ref_type == 'branch'" in job["if"]
    assert job["concurrency"] == "fc-map-refresh"
    checkout, install, crawl, create = job["steps"]
    assert checkout["with"]["persist-credentials"] is False
    assert "sha256sum --check" in install["run"]
    assert "fcx map refresh" in crawl["run"]
    assert "git apply" in crawl["run"]
    assert "github.token" not in str(crawl)
    assert create["uses"].startswith("peter-evans/create-pull-request@")
    assert create["with"]["add-paths"] == ".feature-complete/feature-map.md"
    assert create["with"]["base"] == "${{ github.event.repository.default_branch }}"
    assert create["with"]["branch"] == "codex/fc-map-refresh"
    assert "github.ref_name != 'codex/fc-map-refresh'" in job["if"]
    assert all(_PINNED.match(line) for line in _uses_lines(path))


def test_gitlab_posts_only_from_the_verify_artifact() -> None:
    template = _ROOT / "examples/gitlab/.gitlab-ci.yml"
    jobs = yaml.safe_load(template.read_text(encoding="utf-8"))
    rule = jobs["workflow"]["rules"][0]["if"]
    assert "$CI_MERGE_REQUEST_SOURCE_PROJECT_ID == $CI_PROJECT_ID" in rule
    assert '$CI_MERGE_REQUEST_EVENT_TYPE == "detached"' in rule
    verify, post = jobs["fc-verify"], jobs["fc-post"]
    assert verify["environment"]["name"] == "fc-verify"
    assert post["environment"]["name"] == "fc-post"
    assert post["variables"]["GIT_STRATEGY"] == "empty"
    assert post["needs"] == [{"job": "fc-verify", "artifacts": True}]
    assert verify["artifacts"]["when"] == "always"
    (folder,) = verify["artifacts"]["paths"]
    assert post["script"] == [f"fcx gitlab-ci post --input {folder.rstrip('/')}"]
    assert post["artifacts"]["paths"] == ["fc-report/"]


def test_openspec_uses_the_locked_install() -> None:
    workflow = yaml.safe_load((_ROOT / ".github/workflows/ci.yml").read_text())
    steps = workflow["jobs"]["specs"]["steps"]
    script = next(step["run"] for step in steps if "openspec-archives" in step.get("run", ""))
    assert "npm ci --prefix .github/scripts --ignore-scripts" in script
    assert ".github/scripts/node_modules/.bin" in script


def test_ci_isolates_linux_integration_tests_and_runs_the_full_suite() -> None:
    workflow = yaml.safe_load((_ROOT / ".github/workflows/ci.yml").read_text())
    job = workflow["jobs"]["go"]
    assert job["strategy"]["matrix"]["include"] == [
        {"os": "ubuntu-latest", "suite": "packages"},
        {"os": "ubuntu-latest", "suite": "integration"},
        {"os": "ubuntu-latest", "suite": "audit"},
        {"os": "macos-latest", "suite": "all"},
    ]
    test = next(step for step in job["steps"] if step.get("name") == "Test")
    assert test["env"]["SUITE"] == "${{ matrix.suite }}"
    assert test["shell"] == "bash"
    script = test["run"]
    assert "integration) set -- ./tests" in script
    assert "all) set -- ./tests ./internal/runner/stages/testaudit ./..." in script
    assert "audit) set -- ./internal/runner/stages/testaudit" in script
    assert "isolated=$(go list ./tests ./internal/runner/stages/testaudit)" in script
    assert 'go list ./... | grep -Fxv "$isolated"' in script
    assert 'mapfile -t args <<< "$packages"' in script
    assert 'set -- "${args[@]}"' in script
    assert "*) exit 1" in script
    assert 'go test -race -p 2 -parallel 2 -timeout 30m "$@"' in script
    assert "go" in workflow["jobs"]["check"]["needs"]


def test_docker_acceptance_is_manual_and_runs_one_trusted_suite() -> None:
    path = _ROOT / ".github/workflows/docker-acceptance.yml"
    workflow = yaml.safe_load(path.read_text())
    assert workflow[True] == {"workflow_dispatch": None}
    assert workflow["permissions"] == {"contents": "read"}
    assert "secrets." not in path.read_text()
    (job,) = workflow["jobs"].values()
    assert job["if"] == "github.ref == 'refs/heads/main'"
    assert job["runs-on"] == "ubuntu-latest"
    assert "strategy" not in job
    (checkout,) = _steps_using_checkout(job)
    assert checkout["with"]["ref"] == "${{ github.sha }}"
    versions, suite = job["steps"][-2:]
    for command in (
        "git rev-parse HEAD",
        "go version",
        "docker version",
        "google-chrome",
        "ffmpeg",
    ):
        assert command in versions["run"]
    assert suite["shell"] == "bash"
    assert suite["env"] == {
        "FC_REQUIRE_DOCKER": "1",
        "FC_REQUIRE_FFMPEG": "1",
        "FC_REQUIRE_BROWSER": "1",
    }
    script = suite["run"]
    assert script.count("go test ") == 1
    test = "go test -race -p 2 -parallel 2 -count=1 -timeout 30m -json ./..."
    assert script.index("snapshot before") < script.index(test) < script.index("snapshot after")
    assert "docker network ls --quiet --no-trunc" in script
    assert "docker container ls --all --quiet --no-trunc" in script
    assert "docker volume ls" in script
    assert "dev.feature-complete.mutation-tools" in script
    assert 'tee "$RUNNER_TEMP/volumes.$1"' in script
    assert "for kind in networks containers volumes; do" in script
    assert "GITHUB_STEP_SUMMARY" in script
    assert '.Action == "fail" or .Action == "skip"' in script
    assert "|| status=$?" in script
    assert 'diff -u "$RUNNER_TEMP/$kind.before" "$RUNNER_TEMP/$kind.after"' in script
    assert 'exit "$status"' in script


def test_recovery_proof_requires_a_fresh_dispatch_then_restores_only_its_attempt() -> None:
    source = (_ROOT / ".github/workflows/cache-recovery.yml").read_text()
    workflow = yaml.safe_load(source)
    assert workflow[True] == {"workflow_dispatch": None}
    assert workflow["permissions"] == {"contents": "read"}
    assert "secrets." not in source
    (job,) = workflow["jobs"].values()
    assert job["if"] == "github.ref == 'refs/heads/main'"
    (checkout,) = _steps_using_checkout(job)
    assert checkout["with"]["ref"] == "${{ github.sha }}"
    restore, save = [
        step for step in job["steps"] if step.get("uses", "").startswith("actions/cache/")
    ]
    verify = yaml.safe_load((_ROOT / ".github/workflows/fc-verify.yml").read_text())
    production = [
        step
        for step in verify["jobs"]["verify"]["steps"]
        if step.get("uses", "").startswith("actions/cache/")
    ]
    for proof, live in zip((restore, save), production, strict=True):
        assert proof["uses"] == live["uses"]
        assert proof["with"]["path"] == live["with"]["path"]
    prefix = "fc-proof-v1-${{ github.sha }}-${{ github.run_id }}-"
    assert restore["with"]["restore-keys"].strip() == prefix
    assert restore["with"]["key"] == save["with"]["key"] == prefix + "${{ github.run_attempt }}"
    assert save["if"] == "github.run_attempt == 1"


def test_correction_commands_only_use_the_opted_in_default_branch() -> None:
    workflows = _ROOT / ".github/workflows"
    workflow = yaml.safe_load((workflows / "fc-correction.yml").read_text())
    triggers = workflow[True]
    assert set(triggers) == {"issue_comment", "workflow_dispatch"}
    assert triggers["issue_comment"] == {"types": ["created"]}
    inputs = triggers["workflow_dispatch"]["inputs"]
    assert set(inputs) == {"pr", "head_sha"}
    assert all(v["required"] and v["type"] == "string" for v in inputs.values())
    assert "fc parent {0}" in workflow["run-name"]
    assert "fc edit {0} {1}" in workflow["run-name"]
    assert "'ignored'" in workflow["run-name"]
    assert workflow["concurrency"]["cancel-in-progress"] is False
    assert "inputs.pr || github.event.issue.number" in workflow["concurrency"]["group"]
    jobs = workflow["jobs"]
    assert set(jobs) == {"intake", "verify", "post"}
    for job in jobs.values():
        assert "github.run_attempt == 1" in job["if"]
    gate = jobs["intake"]["if"]
    assert "vars.FC_CORRECTIONS == 'enabled'" in gate
    assert "github.ref == format('refs/heads/{0}', github.event.repository.default_branch)" in gate
    assert "github.event.issue.pull_request" in gate
    assert "startsWith(github.event.comment.body, '/fc criteria')" in gate
    old = yaml.safe_load((workflows / "fc-comment.yml").read_text())["jobs"]["comment"]["if"]
    assert "vars.FC_CORRECTIONS" not in old
    disabled = yaml.safe_load((workflows / "fc-comment.yml").read_text())["jobs"]["criteria"]
    assert "vars.FC_CORRECTIONS != 'enabled'" in disabled["if"]
    assert "startsWith(github.event.comment.body, '/fc criteria')" in disabled["if"]
    assert disabled["permissions"] == {
        "contents": "read",
        "pull-requests": "read",
        "issues": "write",
    }
    (checkout,) = _steps_using_checkout(disabled)
    assert checkout["with"]["ref"] == "${{ github.sha }}"
    assert disabled["steps"][-1]["run"] == "./fcx github comment"
    assert "!startsWith(github.event.comment.body, '/fc criteria')" in old


def test_corrections_keep_the_model_and_checkouts_out_of_post() -> None:
    path = _ROOT / ".github/workflows/fc-correction.yml"
    workflow = yaml.safe_load(path.read_text())
    jobs = workflow["jobs"]
    intake, verify, post = (jobs[name] for name in ("intake", "verify", "post"))
    assert workflow["permissions"] == {"contents": "read"}
    assert verify["needs"] == "intake"
    assert set(post["needs"]) == {"intake", "verify"}
    assert all(value == "read" for value in verify["permissions"].values())
    assert not _steps_using_checkout(post)
    (trusted,) = _steps_using_checkout(intake)
    assert trusted["with"]["ref"] == "${{ github.sha }}"
    assert {s["with"]["path"]: s["with"]["ref"] for s in _steps_using_checkout(verify)} == {
        "base": "${{ needs.intake.outputs.base }}",
        "head": "${{ needs.intake.outputs.head }}",
    }
    assert "actions/cache" not in path.read_text()
    assert "cache: false" in path.read_text()
    assert path.read_text().count("secrets.") == 1
    (run,) = [s for s in verify["steps"] if "./fcx github correction verify" in s.get("run", "")]
    assert run["env"]["OPENROUTER_API_KEY"] == "${{ secrets.OPENROUTER_API_KEY }}"
    for job in (verify, post):
        (restore,) = [s for s in job["steps"] if "sha256sum" in s.get("run", "")]
        assert restore["run"].index("sha256sum") < restore["run"].index("tar ")
        assert restore["env"]["BINARY_SHA"] == "${{ needs.intake.outputs.sha }}"


def test_corrections_bind_artifacts_to_the_approved_run() -> None:
    jobs = yaml.safe_load((_ROOT / ".github/workflows/fc-correction.yml").read_text())["jobs"]
    for name, job in jobs.items():
        prior = "steps.source" if name == "intake" else "needs.intake"
        downloads = [
            s for s in job["steps"] if s.get("uses", "").startswith("actions/download-artifact@")
        ]
        assert all("artifact-ids" in s["with"] and "name" not in s["with"] for s in downloads)
        (parent,) = [s for s in downloads if s["with"]["path"] == "fc-parent"]
        assert parent["with"]["artifact-ids"] == "${{ " + prior + ".outputs.artifact }}"
        assert parent["with"]["run-id"] == "${{ " + prior + ".outputs.run }}"
        assert parent["if"] == prior + ".outputs.artifact != '0'"
        if name != "intake":
            (tools,) = [s for s in downloads if s["with"]["path"] == "."]
            assert tools["with"]["artifact-ids"] == "${{ needs.intake.outputs.binaries }}"
        if name == "post":
            (bundle,) = [s for s in downloads if s["with"]["path"] == "fc-in"]
            assert bundle["with"]["artifact-ids"] == "${{ needs.verify.outputs.result }}"
    result = jobs["verify"]["steps"][-1]["with"]
    assert result["path"].splitlines() == ["fc-out/run-result.json", "fc-out/evidence/"]
    check, checked, report, publish = jobs["post"]["steps"][-4:]
    assert check["run"] == "./fcx github correction check"
    assert checked["with"]["name"] == "fc-checked-${{ needs.intake.outputs.pr }}"
    assert report["with"]["name"] == "fc-report"
    for upload in (result, checked["with"], report["with"]):
        assert upload["retention-days"] == "${{ needs.intake.outputs.days }}"
        assert upload["if-no-files-found"] == "error"
    assert publish["run"] == "./fcx github correction publish"
    assert publish["env"] == check["env"]
    assert publish["env"]["FC_BINDING"] == "${{ needs.intake.outputs.binding }}"


def test_correction_rehearsal_cannot_publish() -> None:
    path = _ROOT / ".github/workflows/correction-proof.yml"
    source = path.read_text()
    workflow = yaml.safe_load(source)
    assert set(workflow[True]) == {"workflow_dispatch"}
    assert workflow["permissions"] == {"contents": "read"}
    assert "secrets." not in source and "fc-checked-" not in source
    for job in workflow["jobs"].values():
        assert "permissions" not in job
        assert _steps_using_checkout(job)[0]["with"]["ref"] == "${{ github.sha }}"
        assert "github.ref == 'refs/heads/main'" in job["if"]
    assert "FC_FIXTURE_TO:" in source and "FC_FIXTURE_FROM:" in source
    assert "artifact-ids: ${{ needs.parent.outputs.artifact }}" in source


def test_rejected_corrections_receive_a_safe_reply_and_do_not_share_the_ignored_queue() -> None:
    workflow = yaml.safe_load((_ROOT / ".github/workflows/fc-correction.yml").read_text())
    group = workflow["concurrency"]["group"]
    assert "github.run_id" in group and "startsWith(github.event.comment.body" in group
    (reply,) = [
        s for s in workflow["jobs"]["intake"]["steps"] if s.get("run") == "./fcx github comment"
    ]
    assert "failure()" in reply["if"] and "github.event_name == 'issue_comment'" in reply["if"]
    assert "github.event.comment.body" not in reply["run"]
