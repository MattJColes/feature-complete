"""Runs mutmut for feature-complete's mutation check, in the mutation tree.

    python fc_mutmut.py list        generate the mutants and print them
    python fc_mutmut.py run NAME    run one mutant and print its exit code

FC_MUTMUT_LIB is where the tools image's wheels were unpacked. It goes at
the end of sys.path, so the app's own pytest and plugins win. FC_MUTMUT_PLAN
is a JSON file naming the changed source files and the selected tests by
repository path. mutmut's configuration is built from it here; the app's
own mutmut settings are never read.

The report follows a line holding only @@fc-report, as one JSON value.
"""

import ast
import json
import os
import sys

sys.path.append(os.environ["FC_MUTMUT_LIB"])

import mutmut.configuration as configuration  # noqa: E402

MARKER = "# type: ignore # mutmut generated"


def resolve(path):
    """The path as it is under the working folder: the repository path, or
    the shortest suffix of it that exists here. None when nothing does."""
    file, sep, rest = path.partition("::")
    parts = file.split("/")
    for i in range(len(parts)):
        candidate = "/".join(parts[i:])
        if candidate and os.path.isfile(candidate):
            return candidate + sep + rest
    return None


def build_config(plan):
    files = sorted({p for p in map(resolve, plan["files"]) if p})
    tests = sorted({t for t in map(resolve, plan["tests"]) if t})
    sources = sorted({f.split("/")[0] + ("/" if "/" in f else "") for f in files})
    copy = [p for p in ("pytest.ini", "tox.ini", "conftest.py", "setup.py") if os.path.isfile(p)]
    for t in tests:
        top = t.partition("::")[0].split("/")[0]
        entry = top + "/" if "/" in t.partition("::")[0] else top
        if entry not in sources and entry not in copy:
            copy.append(entry)
    return {
        "source_paths": sources,
        "only_mutate": files,
        "also_copy": copy,
        "pytest_add_cli_args_test_selection": tests,
        "pytest_add_cli_args": ["-p", "no:cacheprovider"],
    }


with open(os.environ["FC_MUTMUT_PLAN"], encoding="utf-8") as f:
    CONFIG = build_config(json.load(f))

configuration._config_reader = lambda: lambda key, default: CONFIG.get(key, default)

import mutmut.__main__ as cli  # noqa: E402
from mutmut.mutation.data import SourceFileMutationData  # noqa: E402


def functions(path):
    """Each function in a mutated file, by name, as its lines."""
    with open(path, encoding="utf-8") as f:
        source = f.read()
    lines = source.splitlines()
    out = {}
    for node in ast.walk(ast.parse(source)):
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
            body = lines[node.lineno - 1 : node.end_lineno]
            out[node.name] = [line.replace(MARKER, "").rstrip() for line in body]
    return out


def mutated_line(funcs, key):
    """The first line of the mutant's function that differs from the original."""
    name = key.rpartition(".")[2]
    orig = funcs.get(name.partition("__mutmut_")[0] + "__mutmut_orig")
    mutant = funcs.get(name)
    if not orig or not mutant:
        return ""
    for a, b in zip(orig[1:], mutant[1:], strict=False):
        if a != b:
            return b.strip()
    return ""


def metas():
    root = str(cli.get_mutants_dir())
    for dirpath, _, names in os.walk(root):
        for n in sorted(names):
            if n.endswith(".py.meta"):
                yield os.path.relpath(os.path.join(dirpath, n), root)[: -len(".meta")]


def listing():
    if not CONFIG["only_mutate"]:
        return {"skip": "none of the changed Python files is in the test image's working folder"}
    if not CONFIG["pytest_add_cli_args_test_selection"]:
        return {"skip": "none of the selected Python tests is in the test image's working folder"}
    cli.config()
    os.makedirs(cli.get_mutants_dir(), exist_ok=True)
    cli.copy_src_dir()
    cli.copy_also_copy_files()
    cli.setup_source_paths()
    cli.create_mutants(1)
    mutants = []
    for path in metas():
        data = SourceFileMutationData(path=path)
        data.load()
        with open(path, encoding="utf-8") as f:
            src = f.read().splitlines()
        funcs = functions(os.path.join(str(cli.get_mutants_dir()), path))
        for key in sorted(data.exit_code_by_key):
            span = data.source_span_by_key.get(key)
            if span is None:
                continue
            line = span.start_line
            mutants.append(
                {
                    "id": key,
                    "path": path,
                    "line": line,
                    "column": span.start_column + 1,
                    "original": src[line - 1].strip() if 0 < line <= len(src) else "",
                    "mutated": mutated_line(funcs, key),
                }
            )
    return {"mutants": mutants}


def run(name):
    cli.config()
    try:
        cli._run([name], 1)
    except SystemExit as e:
        if e.code:
            error = f"mutmut stopped with exit code {e.code}"
            return {"id": name, "exit_code": None, "error": error}
    for path in metas():
        data = SourceFileMutationData(path=path)
        data.load()
        if name in data.exit_code_by_key:
            return {"id": name, "exit_code": data.exit_code_by_key[name]}
    return {"id": name, "exit_code": None, "error": "mutmut has no mutant of that name"}


if __name__ == "__main__":
    report = listing() if sys.argv[1] == "list" else run(sys.argv[2])
    sys.stdout.flush()
    print("\n@@fc-report")
    print(json.dumps(report))
