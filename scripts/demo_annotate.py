"""Turn one demo run's result into GitHub annotations and a job summary.

Usage: demo_annotate.py <output folder> <app> <change> <expected verdict> <exit code>

Prints one workflow command for the run and one per criterion, failures
first as errors, so the verdicts show on the run's page and through the
check run annotations API. A not_runnable run also gets its reason and the
last lines of fcx's stderr and the runner's log, because nothing else on
the run's page says why. Then it appends report.md to
$GITHUB_STEP_SUMMARY when that is set. It exits 1 when the run did not
produce a result, and 0 otherwise: a verdict that differs from the
expected one is a warning, because a model run is not deterministic and
one run proves little either way.
"""

from __future__ import annotations

import json
import os
import sys
from pathlib import Path


def escape(text: str) -> str:
    """Escape a workflow command's message, as the runner's toolkit does."""
    return text.replace("%", "%25").replace("\r", "%0D").replace("\n", "%0A")


def escape_property(text: str) -> str:
    return escape(text).replace(":", "%3A").replace(",", "%2C")


def command(kind: str, title: str, message: str) -> str:
    return f"::{kind} title={escape_property(title)}::{escape(message)}"


def log_tail(path: Path, lines: int = 15) -> str:
    """The last lines of a log, cut to fit one annotation, or empty."""
    if not path.is_file():
        return ""
    text = path.read_text(encoding="utf-8", errors="replace")
    return "\n".join(text.splitlines()[-lines:])[-2000:]


def main(argv: list[str]) -> int:
    out, app, change, expected, exit_code = argv[1:6]
    name = f"{app}/{change}"
    result_path = Path(out) / "run-result.json"
    if not result_path.is_file():
        print(command("error", f"demo {name}", f"no run-result.json; fcx exited {exit_code}"))
        return 1
    result = json.loads(result_path.read_text(encoding="utf-8"))
    verdict = result.get("verdict", "unknown")
    model = result.get("model") or {}
    usage = result.get("usage") or {}
    criteria = result.get("criteria") or []
    verified = sum(1 for c in criteria if c.get("status") == "verified")
    line = (
        f"verdict {verdict} (expected {expected}), "
        f"{verified} of {len(criteria)} criteria verified, "
        f"model {model.get('model', '?')}, {usage.get('model_calls', '?')} calls, "
        f"{usage.get('minutes', 0):.1f} min"
    )
    if result.get("reason"):
        line += f", reason {result['reason']}"
    print(command("notice" if verdict == expected else "warning", f"demo {name}", line))
    if verdict == "not_runnable":
        for log in ("fcx.stderr.log", "runner.log"):
            tail = log_tail(Path(out) / log)
            if tail:
                print(command("warning", f"demo {name} {log}", tail))
    # GitHub keeps 10 annotations of each level per step, so failures are
    # errors and the rest warnings, each listed before any verified notice.
    level = {"failed": "error", "verified": "notice"}
    for c in sorted(criteria, key=lambda c: c.get("status") == "verified"):
        kind = level.get(c.get("status", ""), "warning")
        crit = c.get("criterion") or {}
        title = f"demo {name} {crit.get('id', '?')} {c.get('status', '?')}"
        text = (
            f"Given {crit.get('given', '')} When {crit.get('when', '')} "
            f"Then {crit.get('then', '')}. "
            f"{c.get('reason_code', '')}: {c.get('reasoning', '')}"
        )
        print(command(kind, title, text[:2000]))

    summary = os.environ.get("GITHUB_STEP_SUMMARY")
    if summary:
        report = Path(out) / "report.md"
        body = (
            report.read_text(encoding="utf-8")
            if report.is_file()
            else "No report.md was written.\n"
        )
        with open(summary, "a", encoding="utf-8") as f:
            f.write(f"## Demo: {name}\n\n{line}.\n\n")
            f.write(
                "Evidence (videos, photos, traces) is in this run's artifact for the change.\n\n"
            )
            f.write(body + "\n")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
