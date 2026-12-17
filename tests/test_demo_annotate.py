"""scripts/demo_annotate.py says why a demo run was not_runnable."""

from __future__ import annotations

import json
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SCRIPT = ROOT / "scripts" / "demo_annotate.py"


def annotate(out: Path, expected: str = "verified", code: str = "2") -> str:
    proc = subprocess.run(
        [sys.executable, "-I", str(SCRIPT), str(out), "notes", "archive", expected, code],
        capture_output=True,
        text=True,
        check=False,
        env={},
    )
    assert proc.returncode == 0, proc.stderr
    return proc.stdout


def write_result(out: Path, verdict: str, reason: str | None) -> None:
    out.mkdir(parents=True, exist_ok=True)
    result: dict = {"verdict": verdict, "criteria": [], "usage": {"minutes": 0}}
    if reason:
        result["reason"] = reason
    (out / "run-result.json").write_text(json.dumps(result), encoding="utf-8")


def test_a_not_runnable_run_names_its_reason(tmp_path: Path) -> None:
    write_result(tmp_path, "not_runnable", "sandbox_unavailable")
    first = annotate(tmp_path).splitlines()[0]
    assert "verdict not_runnable (expected verified)" in first
    assert "reason sandbox_unavailable" in first


def test_a_not_runnable_run_quotes_the_end_of_its_logs(tmp_path: Path) -> None:
    write_result(tmp_path, "not_runnable", "sandbox_unavailable")
    early = [f"early line {i}" for i in range(50)]
    (tmp_path / "fcx.stderr.log").write_text(
        "\n".join([*early, "fcx: fc-runner failed without a result: pull denied"]) + "\n",
        encoding="utf-8",
    )
    (tmp_path / "runner.log").write_text("runner: image pull failed\n", encoding="utf-8")
    out = annotate(tmp_path)
    assert "fc-runner failed without a result: pull denied" in out
    assert "runner: image pull failed" in out
    assert "early line 0" not in out


def test_a_run_with_a_verdict_adds_no_logs(tmp_path: Path) -> None:
    write_result(tmp_path, "verified", None)
    (tmp_path / "fcx.stderr.log").write_text("fcx: noisy progress\n", encoding="utf-8")
    out = annotate(tmp_path)
    assert "noisy progress" not in out
    assert "reason" not in out.splitlines()[0]
