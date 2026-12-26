"""Validate every example in examples/ against the JSON schemas in schemas/.

Run from the repo root:

    uv run --group dev python scripts/validate_examples.py

It checks:

1. Every schema is valid JSON Schema 2020-12.
2. Every example manifest, run request, run event, run result and evidence
   index validates against its schema.
3. Every evidence file exists inside evidence/, with the SHA-256 and size the
   index records.
4. Cross-references hold: criterion and finding evidence IDs exist, and an
   item listed under a criterion belongs to it.
5. The example result's statuses and verdict are the ones verdict rules v3
   reach from its evidence (docs/decisions/0009-verdict-rules.md). This is a
   reference model for the Go implementation, not a replacement for it.
6. Example GitHub workflows pin every third-party action to a commit SHA.
7. Every contract example carries the contract version this build writes,
   from internal/contract/version.go.

Exit code 0 when everything passes, 1 otherwise, with one line per problem.
"""

from __future__ import annotations

import hashlib
import json
import re
import sys
from datetime import datetime
from pathlib import Path

import yaml
from jsonschema import Draft202012Validator, FormatChecker
from referencing import Registry, Resource

ROOT = Path(__file__).resolve().parent.parent
SCHEMAS = ROOT / "schemas"
EXAMPLES = ROOT / "examples"

SEVERITY_RANK = {"info": 0, "low": 1, "medium": 2, "high": 3, "critical": 4}
OWN_ACTION = "MattJColes/feature-complete@"
SHA_PIN = re.compile(r"^[^@\s]+@[0-9a-f]{40}$")
GO_VERSION = re.compile(r'^const Version = "(\d+\.\d+)"$', re.MULTILINE)


def contract_version() -> str:
    """The contract version this build writes, as internal/contract says."""
    source = (ROOT / "internal" / "contract" / "version.go").read_text(encoding="utf-8")
    match = GO_VERSION.search(source)
    if match is None:
        raise ValueError("no const Version in internal/contract/version.go")
    return match.group(1)


def load_registry() -> tuple[Registry, dict[str, dict]]:
    schemas: dict[str, dict] = {}
    resources = []
    for path in sorted(SCHEMAS.glob("*.schema.json")):
        schema = json.loads(path.read_text(encoding="utf-8"))
        schemas[path.name] = schema
        resources.append((schema["$id"], Resource.from_contents(schema)))
    return Registry().with_resources(resources), schemas


class Checker:
    def __init__(self) -> None:
        self.registry, self.schemas = load_registry()
        self.problems: list[str] = []

    def fail(self, where: str, message: str) -> None:
        self.problems.append(f"{where}: {message}")

    def validator(self, name: str) -> Draft202012Validator:
        return Draft202012Validator(
            self.schemas[name], registry=self.registry, format_checker=FormatChecker()
        )

    def validate(self, name: str, instance: object, where: str) -> None:
        for error in sorted(self.validator(name).iter_errors(instance), key=str):
            path = "/".join(str(p) for p in error.absolute_path) or "(root)"
            self.fail(where, f"{path}: {error.message}")

    def check_schemas(self) -> None:
        for name, schema in self.schemas.items():
            try:
                Draft202012Validator.check_schema(schema)
            except Exception as exc:  # noqa: BLE001 - report any schema error
                self.fail(f"schemas/{name}", str(exc))

    def check_manifests(self) -> None:
        paths = sorted((EXAMPLES / "manifests").glob("*.yml"))
        if not paths:
            self.fail("examples/manifests", "no example manifests found")
        for path in paths:
            data = yaml.safe_load(path.read_text(encoding="utf-8"))
            self.validate("manifest.schema.json", data, str(path.relative_to(ROOT)))

    def check_contract(self) -> None:
        req = EXAMPLES / "contract" / "run-request.json"
        self.validate(
            "run-request.schema.json",
            json.loads(req.read_text(encoding="utf-8")),
            str(req.relative_to(ROOT)),
        )
        events = EXAMPLES / "contract" / "run-events.ndjson"
        for n, line in enumerate(events.read_text(encoding="utf-8").splitlines(), 1):
            if line.strip():
                self.validate(
                    "run-event.schema.json",
                    json.loads(line),
                    f"{events.relative_to(ROOT)}:{n}",
                )

    def check_version(self, doc: dict, where: str) -> None:
        got, want = doc.get("contract_version"), contract_version()
        if got != want:
            self.fail(
                where,
                f"contract_version is {got}, but internal/contract/version.go says {want}",
            )

    def check_versions(self) -> None:
        for rel in ("contract/run-request.json", "report/report.json"):
            path = EXAMPLES / rel
            self.check_version(json.loads(path.read_text(encoding="utf-8")), f"examples/{rel}")
        events = EXAMPLES / "contract" / "run-events.ndjson"
        for n, line in enumerate(events.read_text(encoding="utf-8").splitlines(), 1):
            if line.strip():
                self.check_version(json.loads(line), f"examples/contract/run-events.ndjson:{n}")

    def check_report(self) -> None:
        report_dir = EXAMPLES / "report"
        result = json.loads((report_dir / "report.json").read_text(encoding="utf-8"))
        index_path = report_dir / "evidence" / "evidence.json"
        index = json.loads(index_path.read_text(encoding="utf-8"))
        self.validate("run-result.schema.json", result, "examples/report/report.json")
        self.validate("evidence.schema.json", index, "examples/report/evidence/evidence.json")
        if result["run_key"] != index["run_key"]:
            self.fail("examples/report", "run_key differs between result and evidence index")
        items = self.check_files(report_dir / "evidence", index["items"])
        self.check_refs(result, items)
        self.check_rules(result, items)

    def check_files(self, evidence_dir: Path, items: list[dict]) -> dict[str, dict]:
        by_id: dict[str, dict] = {}
        root = evidence_dir.resolve()
        for item in items:
            where = f"evidence {item['id']}"
            if item["id"] in by_id:
                self.fail(where, "duplicate ID")
            by_id[item["id"]] = item.copy()
            path = (evidence_dir / item["path"]).resolve()
            if root not in path.parents:
                self.fail(where, f"path escapes evidence/: {item['path']}")
                continue
            if not path.is_file():
                self.fail(where, f"missing file {item['path']}")
                continue
            data = path.read_bytes()
            if len(data) != item["size"]:
                self.fail(where, f"size {len(data)} != index {item['size']}")
            if hashlib.sha256(data).hexdigest() != item["sha256"]:
                self.fail(where, "sha256 does not match the file")
            elif len(data) == item["size"] and (
                item["kind"] == "check" or item.get("subkind") == "aria_snapshot"
            ):
                by_id[item["id"]]["_data"] = data
        return by_id

    def check_refs(self, result: dict, items: dict[str, dict]) -> None:
        for cr in result["criteria"]:
            cid = cr["criterion"]["id"]
            for eid in cr["evidence_ids"]:
                if eid not in items:
                    self.fail(f"criterion {cid}", f"unknown evidence {eid}")
                elif items[eid].get("criterion_id") != cid:
                    self.fail(f"criterion {cid}", f"evidence {eid} belongs to another criterion")
        for finding in result["findings"]:
            for eid in finding.get("evidence_ids", []):
                if eid not in items:
                    self.fail(f"finding {finding['id']}", f"unknown evidence {eid}")

    def check_rules(self, result: dict, items: dict[str, dict]) -> None:
        statuses = []
        for cr in result["criteria"]:
            status, rule = criterion_rule(cr, items)
            cid = cr["criterion"]["id"]
            if (status, rule) != (cr["status"], cr["rule"]):
                self.fail(
                    f"criterion {cid}",
                    f"rules v3 give {status} by {rule}, result says {cr['status']} by {cr['rule']}",
                )
            statuses.append(status)
        verdict, rule = run_rule(result, statuses, fail_on="high")
        if (verdict, rule) != (result["verdict"], result["verdict_rule"]):
            self.fail(
                "run",
                f"rules v3 give {verdict} by {rule}, "
                f"result says {result['verdict']} by {result['verdict_rule']}",
            )
        expected_gate = GATE[verdict]
        if result["gate"] != expected_gate:
            self.fail("run", f"gate {result['gate']} != {expected_gate} for {verdict}")

    def check_workflows(self) -> None:
        for path in sorted((EXAMPLES / "github").glob("*.yml")):
            data = yaml.safe_load(path.read_text(encoding="utf-8"))
            for job_name, job in data.get("jobs", {}).items():
                for step in job.get("steps", []):
                    uses = step.get("uses")
                    if not uses or uses.startswith(OWN_ACTION):
                        continue
                    if not SHA_PIN.match(uses):
                        self.fail(
                            f"{path.relative_to(ROOT)} {job_name}", f"not pinned by SHA: {uses}"
                        )
        gitlab = EXAMPLES / "gitlab" / ".gitlab-ci.yml"
        yaml.safe_load(gitlab.read_text(encoding="utf-8"))


GATE = {
    "verified": {"exit_code": 0, "check_conclusion": "success", "commit_status": "success"},
    "not_applicable": {"exit_code": 0, "check_conclusion": "neutral", "commit_status": "success"},
    "partially_verified": {
        "exit_code": 1,
        "check_conclusion": "failure",
        "commit_status": "failure",
    },
    "failed": {"exit_code": 1, "check_conclusion": "failure", "commit_status": "failure"},
    "not_runnable": {
        "exit_code": 2,
        "check_conclusion": "action_required",
        "commit_status": "error",
    },
}


def valid_items(cr: dict, items: dict[str, dict]) -> list[dict]:
    """Check all recorded attempts, including evidence the model did not cite."""
    windows = {w["number"]: w for w in cr.get("attempt_windows", [])}
    out = []
    for item in items.values():
        if item.get("criterion_id") != cr["criterion"]["id"]:
            continue
        if item["redaction"] == "failed" or item["source"] != "tool":
            continue
        window = windows.get(item.get("attempt"))
        if window:
            captured = datetime.fromisoformat(item["captured_at"])
            start = datetime.fromisoformat(window["started_at"])
            end = datetime.fromisoformat(window["finished_at"])
            if start <= captured <= end:
                out.append(item)
    return out


def proves_outcome(cr: dict, valid: list[dict]) -> bool:
    """Replay the sample's exact snapshot check. Go covers the other observation kinds."""
    expected = cr["criterion"].get("expected") or {}
    text = expected.get("contains")
    if expected.get("kind") != "aria_snapshot" or not text or cr["criterion"]["surface"] != "ui":
        return False
    current = {
        i["id"]: i
        for i in valid
        if i.get("attempt") == cr["attempts"] and i.get("stage") == "exercise"
    }
    for item in current.values():
        if item["kind"] != "check" or item.get("outcome") != "pass" or "_data" not in item:
            continue
        check = json.loads(item["_data"])
        target = current.get(check.get("of"))
        if not target:
            continue
        observed = datetime.fromisoformat(target["captured_at"])
        if (
            observed <= datetime.fromisoformat(item["captured_at"])
            and target["kind"] == "log"
            and target.get("subkind") == "aria_snapshot"
            and target.get("tool") == "browser"
            and item.get("tool") == "check"
            and check.get("outcome") == "pass"
            and check.get("asserted") == {"evidence_id": target["id"], "contains": text}
            and text.encode() in target.get("_data", b"")
        ):
            return True
    return False


def sufficient(surface: str, valid: list[dict]) -> bool:
    """Step 2 of rules v3: required kinds per surface."""
    if surface == "ui":
        photo = any(i["kind"] == "photo" and i.get("after_last_action") for i in valid)
        motion = any(i["kind"] in ("video", "trace") and i.get("actions", 0) >= 1 for i in valid)
        return photo and motion
    if surface == "api":
        return any(i["kind"] == "network" and i.get("requests_completed", 0) >= 1 for i in valid)
    if surface == "cli":
        return any(i["kind"] == "log" and i.get("subkind") == "transcript" for i in valid)
    return False


def criterion_rule(cr: dict, items: dict[str, dict]) -> tuple[str, str]:
    """Step 3 of rules v3. Runtime errors (C6) come from the attempt's
    sweep data, which the example does not split per attempt."""
    crit = cr["criterion"]
    proposed = cr.get("proposed_status")
    if cr["attempts"] == 0:
        return "unverified", "C1"
    valid = valid_items(cr, items)
    if any(i["kind"] == "check" and i.get("outcome") == "fail" for i in valid):
        # A verified proposal over a failed check is disputed, not failed.
        return ("unverified", "C2") if proposed == "verified" else ("failed", "C2")
    if proposed == "failed":
        return ("failed", "C3") if valid else ("unverified", "C4")
    if proposed == "verified":
        if not sufficient(crit["surface"], valid) or not proves_outcome(cr, valid):
            return "unverified", "C5"
        return "verified", "C7"
    return "unverified", "C8"


def run_rule(result: dict, statuses: list[str], fail_on: str) -> tuple[str, str]:
    """Step 4 of rules v3."""
    reason = result.get("reason")
    if reason in {
        "no_manifest",
        "manifest_invalid",
        "boot_failed",
        "no_model_credentials",
        "sandbox_unavailable",
    }:
        return "not_runnable", "V1"
    if reason in {"docs_only", "config_only", "infra_only", "library_internal"}:
        return "not_applicable", "V2"
    if not any(cr["attempts"] > 0 for cr in result["criteria"]):
        return "not_runnable", "V3"
    floor = SEVERITY_RANK[fail_on]
    bad_finding = any(
        f["confirmed"] and SEVERITY_RANK[f["severity"]] >= floor for f in result["findings"]
    )
    if "failed" in statuses or bad_finding:
        return "failed", "V4"
    if all(s == "verified" for s in statuses):
        return "verified", "V5"
    return "partially_verified", "V6"


def main() -> int:
    checker = Checker()
    checker.check_schemas()
    checker.check_manifests()
    checker.check_contract()
    checker.check_report()
    checker.check_versions()
    checker.check_workflows()
    for problem in checker.problems:
        print(problem)
    if checker.problems:
        print(f"{len(checker.problems)} problem(s)")
        return 1
    print("examples valid")
    return 0


if __name__ == "__main__":
    sys.exit(main())
