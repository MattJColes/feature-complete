"""Generate the comment helper parity fixtures from lgtmaybe, once.

internal/core/comment ports three helpers from lgtmaybe's
src/lgtmaybe/core/comment.py: defang_fences, strip_markers and code_span.
Its parity test (comment_test.go) requires byte-identical output on every
case this script writes to testdata/lgtmaybe/comment/cases.json.gz. Expected
outputs come from lgtmaybe's own code, never from the Go port.

comment.py imports the rest of lgtmaybe, so this script lifts the required
functions and the constants they read out of the file with ast, and runs
them alone. strip_markers' default pattern matches lgtmaybe's own markers;
the fixtures pin it with feature-complete's family instead, `<!-- fc-... -->`,
so the loop that stops a stripped inner marker splicing an outer one together
is what is checked.

Run it with uv from the repository root:

    uv run --group dev python scripts/gen_comment_fixtures.py \\
        --lgtmaybe ../lgtmaybe --commit 9ee51c0
"""

from __future__ import annotations

import argparse
import ast
import gzip
import json
import random
import re
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "testdata" / "lgtmaybe" / "comment" / "cases.json.gz"
COMMENT_PY = "src/lgtmaybe/core/comment.py"
WANTED = (
    "_ZWSP",
    "_ANY_MARKER",
    "defang_fences",
    "strip_markers",
    "neutralise_comments",
    "code_span",
)
# feature-complete's marker family, in place of lgtmaybe's _ANY_MARKER.
FC_MARKER = re.compile(r"<!--\s*fc-.*?-->", re.DOTALL)

SEED = 20261215
FUZZ_CASES = 2000
ALPHABET = [
    "`",
    "``",
    "```",
    "|",
    " ",
    "\t",
    "\n",
    "\r\n",
    "a",
    "b",
    "<!--",
    "-->",
    " fc-run:",
    "fc-",
    "<",
    ">",
    "-",
    "é",
    "​",
]

HAND = [
    "",
    "plain text",
    "```",
    "````",
    "``````",
    "a ```python\nprint(1)\n``` b",
    "<!-- fc-run:fc/1/local/abc -->",
    "before <!-- fc-run:x --> after",
    "<!-- fc-verdict:verified -->body<!-- fc-run:y -->",
    "<!-- fc-<!-- fc-inner -->run:outer -->",
    # Stripping the inner marker splices an outer one together; only a second
    # pass removes it.
    "<!-- fc<!-- fc-x -->-run:y -->",
    "a <!--<!-- fc-1 --> fc-<!-- fc-2 -->run:z --> b",
    "<!--\nfc-multi\nline -->",
    "<!-- lgtmaybe-finding:abc --> stays",
    "<!-- fcx -->",
    "src/app.ts",
    "src/a`b`.ts",
    "src/a|b.ts",
    "src/a\nb.ts",
    "  lots   of\t\twhite  space  ",
    "a b",
    "| pipe | in | table |",
    # Python's str.split() and its \s are Unicode-aware and also count the
    # \x1c to \x1f separators as white space; Go's defaults do not.
    "<!--\u00a0fc-run:x -->",
    "<!--\u3000fc-run:x -->",
    "<!--\x1cfc-run:x -->",
    "<!--\u200bfc-run:x -->",
    "a\x1cb\x1fc",
    "a\u2028b\u2029c\u3000d",
    "a\u200bb",
]


def git_show(repo: Path, commit: str, path: str) -> str:
    return subprocess.run(
        ["git", "-C", str(repo), "show", f"{commit}:{path}"],
        capture_output=True,
        text=True,
        check=True,
    ).stdout


def load_helpers(source: str) -> dict[str, object]:
    """Run only the wanted top-level definitions from comment.py."""
    tree = ast.parse(source, COMMENT_PY)
    keep: list[ast.stmt] = []
    for node in tree.body:
        names: list[str] = []
        if isinstance(node, ast.FunctionDef):
            names = [node.name]
        elif isinstance(node, ast.Assign):
            names = [t.id for t in node.targets if isinstance(t, ast.Name)]
        if any(n in WANTED for n in names):
            keep.append(node)
    found = {n.name if isinstance(n, ast.FunctionDef) else n.targets[0].id for n in keep}  # type: ignore[union-attr]
    missing = set(WANTED) - found
    if missing:
        raise SystemExit(f"{COMMENT_PY} lacks {sorted(missing)}")
    module = ast.Module(body=keep, type_ignores=[])
    scope: dict[str, object] = {"re": re}
    exec(compile(module, COMMENT_PY, "exec"), scope)  # noqa: S102 - pinned lgtmaybe source
    return scope


def fuzz(rng: random.Random) -> str:
    return "".join(rng.choice(ALPHABET) for _ in range(rng.randint(0, 14)))


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--lgtmaybe", type=Path, required=True)
    parser.add_argument("--commit", required=True)
    args = parser.parse_args()

    scope = load_helpers(git_show(args.lgtmaybe, args.commit, COMMENT_PY))
    defang = scope["defang_fences"]
    strip = scope["strip_markers"]
    span = scope["code_span"]

    rng = random.Random(SEED)
    inputs = HAND + [fuzz(rng) for _ in range(FUZZ_CASES)]
    cases = [
        {
            "input": text,
            "defang_fences": defang(text),  # type: ignore[operator]
            "strip_markers": strip(text, FC_MARKER),  # type: ignore[operator]
            "code_span": span(text),  # type: ignore[operator]
            "code_span_table": span(text, table=True),  # type: ignore[operator]
        }
        for text in inputs
    ]
    OUT.parent.mkdir(parents=True, exist_ok=True)
    doc = {
        "source": f"lgtmaybe {args.commit} {COMMENT_PY}",
        "generated_by": "scripts/gen_comment_fixtures.py",
        "marker_pattern": FC_MARKER.pattern,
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
