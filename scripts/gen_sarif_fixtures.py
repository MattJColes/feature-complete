"""Generate the SARIF parity fixtures from lgtmaybe, once.

internal/core/render ports three pieces of lgtmaybe's SARIF output:
finding_fingerprint and finding_identity from src/lgtmaybe/core/findings.py,
which feed each result's partialFingerprints, and _sarif_uri from
src/lgtmaybe/cli/render.py, which writes a path as a relative URI. Its parity
test (sarif_test.go) requires identical output on every case this script
writes to testdata/lgtmaybe/sarif/cases.json.gz. Expected outputs come from
lgtmaybe's own code, never from the Go port.

Both files import the rest of lgtmaybe, so this script lifts just those
functions out of the files with ast and runs them alone. finding_identity
reads attributes of a finding, so each case is passed as a SimpleNamespace.

Run it with uv from the repository root:

    uv run --group dev python scripts/gen_sarif_fixtures.py \\
        --lgtmaybe ../lgtmaybe --commit 700e63c
"""

from __future__ import annotations

import argparse
import ast
import gzip
import hashlib
import json
import random
import subprocess
from pathlib import Path
from types import SimpleNamespace
from urllib.parse import quote

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "testdata" / "lgtmaybe" / "sarif" / "cases.json.gz"
FINDINGS_PY = "src/lgtmaybe/core/findings.py"
RENDER_PY = "src/lgtmaybe/cli/render.py"

SEED = 20261216
FUZZ_CASES = 1500
PIECES = [
    "src/",
    "app.ts",
    "a b",
    "#",
    "?",
    "%",
    "~",
    "-_.",
    "/",
    "\\",
    "é",
    "İ",
    "Σ",
    "ΑΣ ",
    "ß",
    "ﬁ",
    "K",
    " ",
    "\t",
    "\n",
    " ",
    "　",
    "\x1c",
    "​",
    "X",
    "y",
    "1",
    "'",
]
HAND = [
    {
        "path": "src/app.py",
        "title": "possible NPE",
        "category": "correctness",
        "side": "RIGHT",
        "anchor": "return user.name",
        "line": 42,
    },
    {
        "path": "src/app.py",
        "title": "  Possible NPE  ",
        "category": "correctness",
        "side": "RIGHT",
        "anchor": "  return   user.name ",
        "line": 43,
    },
    {"path": "src/app.py", "title": "x", "category": "", "side": "LEFT", "anchor": None, "line": 7},
    {
        "path": "src/app.py",
        "title": "x",
        "category": "security",
        "side": "RIGHT",
        "anchor": "",
        "line": 0,
    },
    {
        "path": "GET /api/invoices/export",
        "title": "Export returns another account's invoices",
        "category": "security",
        "side": "RIGHT",
        "anchor": None,
        "line": 0,
    },
    {
        "path": "/leading/slash.ts",
        "title": "T",
        "category": "runtime",
        "side": "RIGHT",
        "anchor": None,
        "line": 1,
    },
    {
        "path": "win\\style\\path.ts",
        "title": "T",
        "category": "runtime",
        "side": "RIGHT",
        "anchor": None,
        "line": 1,
    },
    {
        "path": "spaces and #hash?.ts",
        "title": "T",
        "category": "runtime",
        "side": "RIGHT",
        "anchor": None,
        "line": 1,
    },
    {
        "path": "100%/naïve.ts",
        "title": "İSTANBUL ΟΔΟΣ",
        "category": "runtime",
        "side": "RIGHT",
        "anchor": "a　b\x1cc",
        "line": 1,
    },
    {"path": "", "title": "", "category": "", "side": "RIGHT", "anchor": None, "line": 0},
]


def git_show(repo: Path, commit: str, path: str) -> str:
    return subprocess.run(
        ["git", "-C", str(repo), "show", f"{commit}:{path}"],
        capture_output=True,
        text=True,
        check=True,
    ).stdout


def lift(
    source: str, filename: str, wanted: tuple[str, ...], scope: dict[str, object]
) -> dict[str, object]:
    """Run only the wanted top-level functions from a lgtmaybe file."""
    tree = ast.parse(source, filename)
    keep = [n for n in tree.body if isinstance(n, ast.FunctionDef) and n.name in wanted]
    missing = set(wanted) - {n.name for n in keep}
    if missing:
        raise SystemExit(f"{filename} lacks {sorted(missing)}")
    exec(compile(ast.Module(body=keep, type_ignores=[]), filename, "exec"), scope)  # noqa: S102 - pinned lgtmaybe source
    return scope


def fuzz(rng: random.Random, n: int) -> str:
    return "".join(rng.choice(PIECES) for _ in range(rng.randint(0, n)))


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--lgtmaybe", type=Path, required=True)
    parser.add_argument("--commit", required=True)
    args = parser.parse_args()

    found = lift(
        git_show(args.lgtmaybe, args.commit, FINDINGS_PY),
        FINDINGS_PY,
        ("finding_fingerprint", "finding_identity"),
        {"hashlib": hashlib},
    )
    rendered = lift(
        git_show(args.lgtmaybe, args.commit, RENDER_PY),
        RENDER_PY,
        ("_sarif_uri",),
        {"quote": quote},
    )
    fingerprint = found["finding_fingerprint"]
    identity = found["finding_identity"]
    uri = rendered["_sarif_uri"]

    rng = random.Random(SEED)
    inputs = list(HAND)
    for _ in range(FUZZ_CASES):
        inputs.append(
            {
                "path": fuzz(rng, 6),
                "title": fuzz(rng, 8),
                "category": rng.choice(["", "security", "runtime", "tests"]),
                "side": rng.choice(["RIGHT", "LEFT"]),
                "anchor": rng.choice([None, "", fuzz(rng, 8)]),
                "line": rng.randint(0, 500),
            }
        )
    cases = []
    for c in inputs:
        cases.append(
            {
                **c,
                "fingerprint": fingerprint(c["path"], c["title"]),  # type: ignore[operator]
                "identity": identity(SimpleNamespace(**c)),  # type: ignore[operator]
                "uri": uri(c["path"]),  # type: ignore[operator]
            }
        )
    OUT.parent.mkdir(parents=True, exist_ok=True)
    doc = {
        "source": f"lgtmaybe {args.commit} {FINDINGS_PY} {RENDER_PY}",
        "generated_by": "scripts/gen_sarif_fixtures.py",
        "cases": cases,
    }
    raw = (json.dumps(doc, ensure_ascii=False, indent=1) + "\n").encode("utf-8")
    # Gzipped to keep the repository small. mtime=0 and no file name keep
    # the output identical from run to run.
    with OUT.open("wb") as out, gzip.GzipFile(fileobj=out, mode="wb", filename="", mtime=0) as gz:
        gz.write(raw)
    print(f"wrote {len(cases)} cases to {OUT.relative_to(ROOT)}")


if __name__ == "__main__":
    main()
