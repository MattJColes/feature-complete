"""Generate the redaction parity fixtures from lgtmaybe, once.

internal/core/redact ports lgtmaybe's redact.py to Go. Its parity test
(redact_test.go) requires byte-identical output on every case this script
writes to testdata/lgtmaybe/redact/cases.json.gz. Expected outputs come from
lgtmaybe's own code, never from the Go port.

The file is gzipped because the cases include lgtmaybe's fake test tokens,
which GitHub push protection blocks as real secrets in plain text. Read it
with: gzip -dc testdata/lgtmaybe/redact/cases.json.gz

The cases come from three places:

1. Every input lgtmaybe's own tests/engine/test_redact.py passes to redact(),
   recorded by running that test file against a wrapped copy of redact.py.
2. Hand-written edge cases for each place the Go port cannot use a Python
   regex feature: lookbehind, lookahead, atomic groups, a backreference, and
   Python's Unicode meaning of \\s and case-insensitive matching.
3. A seeded fuzz corpus built from the same tricky fragments.

Both files are read with `git show <commit>:<path>`, so the lgtmaybe clone is
never modified. Run from the repo root:

    uv run --group dev python scripts/gen_redact_fixtures.py \\
        --lgtmaybe ../lgtmaybe --commit 9ee51c0
"""

from __future__ import annotations

import argparse
import gzip
import hashlib
import json
import random
import subprocess
import sys
import tempfile
import types
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "testdata" / "lgtmaybe" / "redact" / "cases.json.gz"
REDACT_PY = "src/lgtmaybe/engine/redact.py"
TEST_PY = "tests/engine/test_redact.py"
# Inputs longer than this come from lgtmaybe's timing tests. They check speed,
# not output, and would bloat the fixture file; redact_test.go has its own.
MAX_RECORDED_LEN = 4096
FUZZ_CASES = 3000
FUZZ_SEED = 20261215

RECORDER = """
import json as _json, os as _os
_recorded = []
_original = redact
def redact(text):
    _recorded.append(text)
    return _original(text)
redact.cache_info = _original.cache_info
redact.cache_clear = _original.cache_clear
def _dump():
    with open(_os.environ["REDACT_RECORD"], "w", encoding="utf-8") as fh:
        _json.dump(_recorded, fh)
"""

CONFTEST = """
def pytest_sessionfinish(session, exitstatus):
    from lgtmaybe.engine import redact
    redact._dump()
"""


def git_show(repo: Path, commit: str, path: str) -> str:
    return subprocess.run(
        ["git", "-C", str(repo), "show", f"{commit}:{path}"],
        capture_output=True,
        text=True,
        check=True,
    ).stdout


def load_redact(source: str) -> types.ModuleType:
    module = types.ModuleType("lgtmaybe_redact")
    exec(compile(source, REDACT_PY, "exec"), module.__dict__)  # noqa: S102 - pinned lgtmaybe source
    return module


def record_test_inputs(redact_src: str, test_src: str) -> list[str]:
    with tempfile.TemporaryDirectory() as tmp:
        base = Path(tmp)
        engine = base / "lgtmaybe" / "engine"
        engine.mkdir(parents=True)
        (base / "lgtmaybe" / "__init__.py").write_text("", encoding="utf-8")
        (engine / "__init__.py").write_text("", encoding="utf-8")
        (engine / "redact.py").write_text(redact_src + RECORDER, encoding="utf-8")
        (base / "conftest.py").write_text(CONFTEST, encoding="utf-8")
        (base / "test_redact.py").write_text(test_src, encoding="utf-8")
        record = base / "record.json"
        result = subprocess.run(
            [sys.executable, "-m", "pytest", "-q", "-p", "no:cacheprovider", "test_redact.py"],
            cwd=base,
            env={"PYTHONPATH": str(base), "REDACT_RECORD": str(record), "PATH": "/usr/bin:/bin"},
            capture_output=True,
            text=True,
            check=False,
        )
        if not record.exists():
            sys.exit(f"lgtmaybe's tests recorded nothing:\n{result.stdout}\n{result.stderr}")
        print(result.stdout.strip().splitlines()[-1], file=sys.stderr)
        return json.loads(record.read_text(encoding="utf-8"))


B64 = "MIIEvQIBADANBgkqhkiG9w0BAQEFAASC"
JWT = "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U"
JWE5 = "eyJhbGciOiJSU0EtT0FFUCJ9.OKOawDo13gRp2ojaHV7LFpZcgV7T6DVZ.48V1_ALb6US04U3b.5eym8TW_c8SuK0ltJ3rpYIzOeDQz7TALvtu6UG9oMo4vpzs9tX_EFShS8iB7j6ji.XFBoMYUZodetZdvTiFvSkQ"


def edge_cases() -> list[tuple[str, str]]:
    """Inputs aimed at each regex feature the Go port has to emulate."""
    pem = "-----BEGIN PRIVATE KEY-----\n" + B64 + "\n" + B64 + "\n-----END PRIVATE KEY-----"
    cases = {
        # Python's case-insensitive matching folds more than ASCII.
        "fold dotted capital I in api_key": "apİ_key = abcdefghijklmnopqrstu",
        "fold dotless i in api_key": "apı_key = abcdefghijklmnopqrstu",
        "fold kelvin sign in token": "to\u212aen=abcdefghijklmnopqrstuv",
        "fold long s in secret": "\u017fecret: abcdefghijklmnopqrstuv",
        "fold long s in password": 'pa\u017f\u017fword: "abcd"',
        "fold in authorization": "Authorİzation: Bearer abcdefghijklmnopqrstuv",
        "fold in secret value class": "token = abcdİefghijklmnopqrstuv",
        "fold in url scheme": "\u017fftp://user:secretpass@host",
        "fold in account key": "Account\u212aey=" + "A" * 40,
        "upper case keys": 'PASSWORD = "Hunter22"\nTOKEN=ABCDEFGHIJKLMNOPQRSTUV',
        # Python's \\s is Unicode whitespace.
        "nbsp around token separator": "token\u00a0=\u2003abcdefghijklmnopqrstuv",
        "vertical tab in password": "password\v=\vhunter22;",
        "ideographic space ends password": "Password=abcdefg\u3000x",
        "next line ends password": "password=abcdefg\u0085rest",
        "thin space after bearer": "authorization: bearer\u2009abcdefghijklmnopqrs",
        "file separator in url": "https://user:pa\u001css@host",
        # Unquoted connection-string passwords: lookahead, guard, backtracking.
        "double equals three chars": "password==xyz;",
        "double equals two chars": "password==xy;",
        "spaced double equals paren": "password == abc)",
        "value ends with paren": "password=abc)",
        "parens inside value": "password=a(b)c;",
        "bracket ends value": "password=abc]",
        "bracket inside value": "password=ab]c;",
        "attribute copy": "x.password = user.password;",
        "identifier copy": "password = hashed_password",
        "identifier dot copy": "pwd=x.password;",
        "word embedded literal": "password=hunter2password;",
        "bare word password": "password=password",
        "upper bare word": "password=PASSWORD",
        "digit suffix": "password=Password1",
        "leading underscore": "password=_password",
        "leading dot": "password=.password.x",
        "pwd component": "password=a.pwd.b;",
        "passwd value": "PASSWORD=passwd'",
        "three char value": "password=abc",
        "two char value": "password=ab",
        "four char value": "password=abcd",
        "backslash in value": "password=xx\\yy;",
        "subscripted key unquoted": 'password"]=abcdefg',
        "quote then double equals": "password'] == abcdefg",
        "ado.net string": "Server=db;Password=hunter2;User ID=sa",
        "jdbc string": "jdbc:sqlserver://db;user=sa;password=Tr0ub(4)dor;",
        "trailing space": "passwd: hunter2 ",
        "end of text": "pwd=secretvalue",
        "password before diff line": "pwd=\n+ordinary",
        "password before bare CR": "pwd=\r  ordinary",
        "indented password": "pwd:\r\n  hunter22",
        "quoted password after blank line": 'pwd:\n\n"hunter22"',
        "token before diff line": "token:\n+abcdefghijklmnop",
        "quoted token on next line": 'token:\n"abcdefghijklmnop"',
        "bearer before diff line": "authorization: bearer\n+abcdefghijklmnop",
        "indented bearer": "authorization: bearer\r\n  abcdefghijklmnop",
        "account key before diff line": "AccountKey=\n+" + "A" * 40,
        "final newline": "pwd=secretvalue\n",
        "colon space value": "password: pwd",
        "empty after separator": "password=",
        "only spaces after separator": "password=   \n",
        # Quoted passwords: the backreference.
        "escaped double quote": 'password = "a\\"bcd"',
        "single quote holds double": "password = 'ab\"cd'",
        "double quote holds single": 'password = "ab\'cd"',
        "unterminated quote": 'password = "abcd\nnext = "line"',
        "doubled single quotes": "password: 'it''s'",
        "passphrase four": 'passphrase="four"',
        "escaped backslash then space": 'pwd = "x\\\\y z"',
        "mixed quotes": "password = \"abcd'",
        # JWT and JWE: the lookbehind.
        "jwt at start": JWT,
        "jwt after letter": "x" + JWT,
        "jwt after hyphen": "-" + JWT,
        "jwt after underscore": "_" + JWT,
        "jwt after space": "Bearer " + JWT,
        "jwt after dot": "." + JWT,
        "jwe five segments": JWE5,
        "jwe after letter": "a" + JWE5,
        "jwt inside run": "aeyJabcdefgh" + JWT,
        "four segments": "eyJabcdefgh.abcdefgh.abcdefgh.abcdefgh",
        "jwt then jwt": JWT + " " + JWT,
        # PEM blocks: atomic groups and the base64 lookahead.
        "pem plain": pem,
        "pem bare CR": pem.replace("\n", "\r"),
        "pem crlf": pem.replace("\n", "\r\n"),
        "pem escaped newlines": pem.replace("\n", "\\n"),
        "pem escaped crlf": pem.replace("\n", "\\r\\n"),
        "pem space separated": pem.replace("\n", " "),
        "pem space then short run": "-----BEGIN PRIVATE KEY----- ABC -----END PRIVATE KEY-----",
        "pem in diff": "\n".join("+" + line for line in pem.split("\n")),
        "pem in removed diff": "\n".join("-" + line for line in pem.split("\n")),
        "pem lines start with plus": "-----BEGIN PRIVATE KEY-----\n+AAAA\n+BBBB\n-----END PRIVATE KEY-----",
        "pem plus lines unterminated": "-----BEGIN PRIVATE KEY-----\n" + "+AAAA\n" * 20 + "done",
        "pem rsa": pem.replace("PRIVATE", "RSA PRIVATE"),
        "pem kinds differ": "-----BEGIN RSA PRIVATE KEY-----\n"
        + B64
        + "\n-----END EC PRIVATE KEY-----",
        "pem encrypted headers": (
            "-----BEGIN RSA PRIVATE KEY-----\nProc-Type: 4,ENCRYPTED\n"
            "DEK-Info: AES-128-CBC,0123456789ABCDEF\n\n" + B64 + "\n-----END RSA PRIVATE KEY-----"
        ),
        "pem header with backslash": "-----BEGIN PRIVATE KEY-----\nProc-Type: a\\b\n-----END PRIVATE KEY-----",
        "pem header escaped newline": "-----BEGIN PRIVATE KEY-----\\nDEK-Info: x\\n"
        + B64
        + "\\n-----END PRIVATE KEY-----",
        "pem code inside": "-----BEGIN PRIVATE KEY-----\nimport os\n-----END PRIVATE KEY-----",
        "pem empty body": "-----BEGIN PRIVATE KEY-----\n-----END PRIVATE KEY-----",
        "pem same line": "-----BEGIN PRIVATE KEY----------END PRIVATE KEY-----",
        "pem indented end": "-----BEGIN PRIVATE KEY-----\n  "
        + B64
        + "\n  -----END PRIVATE KEY-----",
        "pem tabs": "-----BEGIN PRIVATE KEY-----\t\n\t" + B64 + "\t\n\t-----END PRIVATE KEY-----",
        "pem trailing spaces": "-----BEGIN PRIVATE KEY-----   \n"
        + B64
        + "  \n-----END PRIVATE KEY-----",
        "pem unterminated then whole": "-----BEGIN PRIVATE KEY-----\n" + B64 + "\nx = 1\n" + pem,
        "pem nested begin": "-----BEGIN PRIVATE KEY-----\n" + pem,
        "pem two blocks": pem + "\nmiddle\n" + pem,
        "pem blank lines": pem.replace("\n", "\n\n"),
        "pem plus minus spaces": "-----BEGIN PRIVATE KEY-----\n+ \t"
        + B64
        + "\n- -----END PRIVATE KEY-----",
        "pem double sign": "-----BEGIN PRIVATE KEY-----\n++" + B64 + "\n-----END PRIVATE KEY-----",
        "pem public key": pem.replace("PRIVATE", "PUBLIC"),
        # A header name alone does not make arbitrary text key material.
        "pem end inside header": (
            "-----BEGIN PRIVATE KEY-----\nProc-Type: x -----END PRIVATE KEY----- y\n-----END PRIVATE KEY-----\nafter"
        ),
        "pem end inside header only": "-----BEGIN PRIVATE KEY-----\nDEK-Info: -----END PRIVATE KEY-----",
        "pem end inside escaped header": (
            "-----BEGIN PRIVATE KEY-----\\nDEK-Info: a -----END PRIVATE KEY----- b\\n-----END PRIVATE KEY-----"
        ),
        "pem two ends": pem + "\n-----END PRIVATE KEY-----",
        "pem sign before end": "-----BEGIN PRIVATE KEY-----\n"
        + B64
        + "\n+ -----END PRIVATE KEY-----",
        "pem six dashes": "-----BEGIN PRIVATE KEY-----\n" + B64 + "\n------END PRIVATE KEY-----",
        # URLs with credentials.
        "url colon in secret": "postgres://user:pa:ss@host",
        "url long scheme": "a" * 40 + "://user:secretpass@host",
        "url scheme 32": "a" * 32 + "://user:secretpass@host",
        "url short secret": "x://u:abc@h",
        "url empty user": "redis://:secretpass@host",
        # Other value patterns.
        "subscripted api key": 'headers["X-Api-Key"] = "abcdefghijklmnopqrst"',
        "token double equals": "token == abcdefghijklmnopqrstuv",
        "short token": 'TOKEN="short"',
        "secret key slashes": "secret_key: 'abc/def+ghi=jklmnopq'",
        "json token": '"token": "abcdefghijklmnop"',
        "auth json": '"Authorization": "Bearer abcdefghijklmnopq"',
        "auth basic spaces": "authorization=basic   abcdefghijklmnopqrstu",
        "auth token scheme": "Authorization: Token abcdefghijklmnopqrstu",
        "azure account key": "AccountKey=" + "A" * 43 + "==",
        "azure shared access key": "SharedAccessKey = " + "B" * 44,
        "azure short key": "SharedKey=" + "C" * 31,
        # Simple patterns at their length limits.
        "aws 15": "AKIA" + "A" * 15,
        "aws 16": "AKIA" + "A" * 16,
        "aws 17": "AKIA" + "A" * 17,
        "openai 19": "sk-" + "a" * 19,
        "openai 20": "sk-" + "a" * 20,
        "github kinds": " ".join(f"gh{k}_" + "a" * 20 for k in "pousrt"),
        "github pat 21": "github_pat_" + "a" * 21,
        "github pat 22": "github_pat_" + "a" * 22,
        "slack": "xoxb-1234567890-abcdefghij",
        "google 34": "AIza" + "a" * 34,
        "google 35": "AIza" + "a" * 35,
        "stripe": "sk_live_" + "a" * 16 + " sk_test_" + "b" * 15,
        "npm": "npm_" + "a" * 36,
        "pypi": "pypi-" + "a" * 16,
        "glpat 19": "glpat-" + "a" * 19,
        "glpat 20": "glpat-" + "a" * 20,
        "token holds openai key": "token = sk-abcdefghijklmnopqrstuvwxyz",
        "already redacted": 'password = "[REDACTED]"\ntoken=[REDACTED]',
        "empty": "",
        "unicode text": "naïve café ✓ 日本語 🙂 password: 'pässwörd'",
    }
    return sorted(cases.items())


FRAGMENTS = [
    "password",
    "passwd",
    "pwd",
    "passphrase",
    "token",
    "api_key",
    "secret",
    "client-secret",
    "Authorization",
    "authorization",
    "AccountKey",
    "SharedAccessKey",
    "Bearer ",
    "basic ",
    ":",
    "=",
    "==",
    " ",
    "\t",
    "\n",
    "\r\n",
    "\\n",
    "\\r\\n",
    '"',
    "'",
    "]",
    "[",
    "(",
    ")",
    ";",
    "abcdefghijklmnopqrstuvwxyz0123",
    "hunter2",
    "x",
    "ab",
    "abcd",
    "x.password",
    "_password",
    "-----BEGIN PRIVATE KEY-----",
    "-----END PRIVATE KEY-----",
    "-----BEGIN RSA PRIVATE KEY-----",
    "-----END RSA PRIVATE KEY-----",
    "+",
    "-",
    B64,
    "Proc-Type: 4,ENCRYPTED",
    "DEK-Info: x",
    "eyJhbGciOiJIUzI1NiJ9",
    "eyJzdWIiOiIxMjM0NTY3ODkwIn0",
    ".",
    "İ",
    "ı",
    "ſ",
    "\u212a",
    "\u00a0",
    "\u3000",
    "\u0085",
    "\v",
    "@",
    "://",
    "https",
    "user",
    "AKIA",
    "AAAAAAAAAAAAAAAA",
    "sk-",
    "ghp_",
    "glpat-",
    "[REDACTED]",
    "\\",
    "/",
    "é",
]


KEYS = [
    "password",
    "PassWord",
    "passwd",
    "pwd",
    "passphrase",
    "pa\u017f\u017fword",
    "token",
    "TOKEN",
    "api_key",
    "api-secret",
    "apİkey",
    "secret_access_key",
    "client_secret",
    "private-key",
    "to\u212aen",
    "authorization",
    '"Authorization"',
    "AccountKey",
    "SharedAccessKey",
]
TAILS = ["", '"', "'", '"]', "']", "]"]
SEPARATORS = ["=", ":", "==", " = ", " : ", " == ", "\t=\t", "\u00a0=\u00a0", "= ", "=\v"]
VALUES = [
    "hunter2",
    "abc",
    "ab",
    "abcd",
    "abc)",
    "a(b)c",
    "ab]c",
    "x.password",
    "hashed_password",
    "password",
    "Tr0ub(4)dor",
    "abcdefghijklmnopqrstuvwxyz0123",
    "abc/def+ghi=jklmnopq",
    '"hunter22"',
    "'hunter22'",
    '"a\\"bcd"',
    '"abc',
    "'it''s'",
    "Bearer abcdefghijklmnopqrstu",
    "basic\u2009abcdefghijklmnopqrst",
    "=xyz",
    "İabcdefghijklmnopqrs",
    "A" * 44 + "==",
    "",
]
ENDS = ["", ";", "\n", " ", '"', "'", ")", "\u3000", "\u0085rest", ";User ID=sa"]
PEM_LINES = [
    B64,
    "+" + B64,
    "- " + B64,
    "\t" + B64,
    "+AAAA",
    "AB",
    "import os",
    "Proc-Type: 4,ENCRYPTED",
    "DEK-Info: AES,00\\x",
    "",
    "++" + B64,
    "+ -" + B64,
    "Proc-Type: a -----END PRIVATE KEY----- b",
]
PEM_SEPS = ["\n", "\r\n", "\\n", "\\r\\n", " ", "  \n", "\t\n"]
PEM_KINDS = ["", "RSA ", "EC ", "OPENSSH ", "ENCRYPTED "]


def fuzz_cases() -> list[tuple[str, str]]:
    rng = random.Random(FUZZ_SEED)
    out = []
    for n in range(FUZZ_CASES):
        parts = [rng.choice(FRAGMENTS) for _ in range(rng.randint(1, 14))]
        out.append((f"fuzz {n:04d}", "".join(parts)))
    for n in range(FUZZ_CASES):
        text = (
            rng.choice(["", "+", "x.", "my", "  ", 'headers["', "Server=db;"])
            + rng.choice(KEYS)
            + rng.choice(TAILS)
            + rng.choice(SEPARATORS)
            + rng.choice(VALUES)
            + rng.choice(ENDS)
        )
        out.append((f"fuzz assignment {n:04d}", text))
    for n in range(FUZZ_CASES // 3):
        sep = rng.choice(PEM_SEPS)
        lines = [rng.choice(PEM_LINES) for _ in range(rng.randint(0, 5))]
        end = rng.choice([f"-----END {rng.choice(PEM_KINDS)}PRIVATE KEY-----", "", "x = 1"])
        text = sep.join([f"-----BEGIN {rng.choice(PEM_KINDS)}PRIVATE KEY-----", *lines, end])
        if rng.random() < 0.3:
            text = "\n".join(rng.choice(["+", "-", " "]) + line for line in text.split("\n"))
        out.append((f"fuzz pem {n:04d}", text))
    return out


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("--lgtmaybe", type=Path, required=True, help="path to a lgtmaybe clone")
    parser.add_argument("--commit", default="9ee51c0")
    args = parser.parse_args()

    commit = subprocess.run(
        ["git", "-C", str(args.lgtmaybe), "rev-parse", args.commit],
        capture_output=True,
        text=True,
        check=True,
    ).stdout.strip()
    redact_src = git_show(args.lgtmaybe, commit, REDACT_PY)
    test_src = git_show(args.lgtmaybe, commit, TEST_PY)
    module = load_redact(redact_src)

    recorded = record_test_inputs(redact_src, test_src)
    seen: set[str] = set()
    named: list[tuple[str, str]] = []
    long_inputs = 0
    for text in recorded:
        if text in seen:
            continue
        seen.add(text)
        if len(text) > MAX_RECORDED_LEN:
            long_inputs += 1
            continue
        named.append((f"lgtmaybe test input {len(named) + 1:03d}", text))
    for name, text in edge_cases() + fuzz_cases():
        if text not in seen:
            seen.add(text)
            named.append((name, text))

    cases = []
    for name, text in named:
        once = module.redact(text)
        cases.append({"name": name, "input": text, "expected": once})
        # Redaction must be idempotent; parity covers the second pass too.
        twice = module.redact(once)
        if twice != once:
            cases.append({"name": name + " (second pass)", "input": once, "expected": twice})

    OUT.parent.mkdir(parents=True, exist_ok=True)
    doc = {
        "source": {
            "repo": "https://github.com/MattJColes/lgtmaybe",
            "commit": commit,
            "file": REDACT_PY,
            "sha256": hashlib.sha256(redact_src.encode("utf-8")).hexdigest(),
            "python": sys.version.split()[0],
        },
        "generated_by": "scripts/gen_redact_fixtures.py",
        "cases": cases,
    }
    body = (json.dumps(doc, ensure_ascii=False, indent=1) + "\n").encode("utf-8")
    # mtime=0 and no file name keep the output identical from run to run.
    with OUT.open("wb") as raw, gzip.GzipFile(fileobj=raw, mode="wb", filename="", mtime=0) as gz:
        gz.write(body)
    print(
        f"wrote {len(cases)} cases to {OUT.relative_to(ROOT)} "
        f"({len(recorded)} recorded calls, {long_inputs} long timing inputs left out)",
        file=sys.stderr,
    )


if __name__ == "__main__":
    main()
