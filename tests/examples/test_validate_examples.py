"""The example validator passes on the committed examples and catches drift."""

import copy
import importlib.util
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location(
    "validate_examples", ROOT / "scripts" / "validate_examples.py"
)
ve = importlib.util.module_from_spec(spec)
spec.loader.exec_module(ve)

REPORT = json.loads((ROOT / "examples/report/report.json").read_text(encoding="utf-8"))
INDEX = json.loads((ROOT / "examples/report/evidence/evidence.json").read_text(encoding="utf-8"))
ITEMS = {i["id"]: i for i in INDEX["items"]}


def test_committed_examples_pass():
    assert ve.main() == 0


def test_manifest_without_app_is_rejected():
    checker = ve.Checker()
    checker.validate("manifest.schema.json", {"version": 1}, "m")
    assert any("'app' is a required property" in p for p in checker.problems)


def test_unknown_manifest_key_is_rejected():
    checker = ve.Checker()
    manifest = {
        "version": 1,
        "app": {"start": "x", "health": "http://app/h", "base_url": "http://app"},
        "secrets": {},
    }
    checker.validate("manifest.schema.json", manifest, "m")
    assert checker.problems


def test_evidence_path_cannot_escape():
    checker = ve.Checker()
    index = copy.deepcopy(INDEX)
    index["items"][0]["path"] = "../report.json"
    checker.validate("evidence.schema.json", index, "e")
    assert checker.problems


def test_ui_photo_alone_is_not_enough():
    cr = next(c for c in REPORT["criteria"] if c["criterion"]["id"] == "ac-1")
    photo = {k: v for k, v in ITEMS.items() if v["path"] == "ac-1/a1/final-photo.png"}
    assert ve.criterion_rule(cr, photo) == ("unverified", "C5")


def test_only_a_matching_outcome_check_verifies_the_empty_state():
    cr = copy.deepcopy(next(c for c in REPORT["criteria"] if c["criterion"]["id"] == "ac-5"))
    items = ve.Checker().check_files(ROOT / "examples/report/evidence", INDEX["items"])
    assert ve.criterion_rule(cr, items) == ("verified", "C7")
    cr["criterion"]["expected"]["contains"] = "Invoices"
    assert ve.criterion_rule(cr, items) == ("unverified", "C5")


def test_check_from_another_attempt_cannot_verify_the_sample():
    cr = next(c for c in REPORT["criteria"] if c["criterion"]["id"] == "ac-5")
    items = ve.Checker().check_files(ROOT / "examples/report/evidence", INDEX["items"])
    items["ev-0025"] = dict(items["ev-0025"], attempt=2)
    assert ve.criterion_rule(cr, items) == ("unverified", "C5")


def test_failed_check_disputes_a_verified_claim():
    cr = copy.deepcopy(next(c for c in REPORT["criteria"] if c["criterion"]["id"] == "ac-2"))
    cr["proposed_status"] = "verified"
    assert ve.criterion_rule(cr, ITEMS) == ("unverified", "C2")


def test_failed_check_fails_any_other_claim():
    cr = copy.deepcopy(next(c for c in REPORT["criteria"] if c["criterion"]["id"] == "ac-2"))
    for proposed in ("failed", "unverified", None):
        cr["proposed_status"] = proposed
        assert ve.criterion_rule(cr, ITEMS) == ("failed", "C2")


def test_model_evidence_does_not_count():
    items = ve.Checker().check_files(ROOT / "examples/report/evidence", INDEX["items"])
    cr = next(c for c in REPORT["criteria"] if c["criterion"]["id"] == "ac-5")
    assert ve.criterion_rule(cr, items) == ("verified", "C7")
    items["ev-0025"]["source"] = "model"
    assert ve.criterion_rule(cr, items) == ("unverified", "C5")


def test_confirmed_high_finding_fails_the_run():
    result = copy.deepcopy(REPORT)
    statuses = ["verified"] * len(result["criteria"])
    assert ve.run_rule(result, statuses, "high") == ("verified", "V5")
    sweep = next(f for f in result["findings"] if f["source"] == "sweep")
    sweep["severity"] = "high"
    assert ve.run_rule(result, statuses, "high") == ("failed", "V4")
    sweep["confirmed"] = False
    assert ve.run_rule(result, statuses, "high") == ("verified", "V5")


def test_tampered_file_is_caught(tmp_path):
    (tmp_path / "a.png").write_bytes(b"not the original")
    item = dict(ITEMS["ev-0003"], path="a.png")
    checker = ve.Checker()
    checker.check_files(tmp_path, [item])
    assert any("sha256" in p for p in checker.problems)


def test_contract_examples_carry_the_current_version():
    checker = ve.Checker()
    checker.check_versions()
    assert checker.problems == []


def test_a_stale_contract_version_is_caught():
    checker = ve.Checker()
    checker.check_version({"contract_version": "4.0"}, "x.json")
    want = ve.contract_version()
    assert checker.problems == [
        f"x.json: contract_version is 4.0, but internal/contract/version.go says {want}"
    ]
