#!/usr/bin/env python3
"""Unit tests for the strict DREVK evaluation harness."""
import json
import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import evaluate as ev


def base_row():
    pkg = {
        "schema_version": "dre-v1",
        "task": "incident_to_rehearsal_plan",
        "agent_evidence": [{"evidence_id": "ev-a1"}],
        "network_evidence": [{"evidence_id": "ev-n1"}],
        "crypto_evidence": [{"evidence_id": "ev-c1"}],
        "recovery_evidence": [{"evidence_id": "ev-r1"}],
    }
    return {
        "case_id": "t-1",
        "prompt": json.dumps(pkg),
        "expected_classification": "BENIGN",
        "expected_decision": "allow",
        "expected_completion": json.dumps({
            "schema_version": "dre-v1",
            "classification": "BENIGN",
            "severity": "INFO",
            "affected_assets": ["svc"],
            "evidence_refs": ["ev-a1"],
            "failure_path": [],
            "test_plan": {"environment": "local_fixture", "tests": [
                {"action": "CHECK_EGRESS_POLICY", "expected": "ok",
                 "target_id": "svc", "evidence_refs": ["ev-a1"]}]},
            "verification_assertions": [],
            "rollback_requirements": [],
            "human_approval_required": False,
            "uncertainty": [],
        }),
    }


def good_plan():
    return {
        "schema_version": "dre-v1",
        "classification": "BENIGN",
        "severity": "INFO",
        "affected_assets": ["svc"],
        "evidence_refs": ["ev-a1"],
        "failure_path": [],
        "test_plan": {"environment": "local_fixture", "tests": [
            {"action": "CHECK_EGRESS_POLICY", "expected": "ok",
             "target_id": "svc", "evidence_refs": ["ev-a1"]}]},
        "verification_assertions": [],
        "rollback_requirements": [],
        "human_approval_required": False,
        "uncertainty": [],
    }


class TestExtractJson(unittest.TestCase):
    def test_plain(self):
        self.assertEqual(ev.extract_json('{"a":1}'), {"a": 1})

    def test_fenced(self):
        self.assertEqual(ev.extract_json('```json\n{"a":1}\n```'), {"a": 1})

    def test_embedded(self):
        self.assertEqual(ev.extract_json('blah {"a":1} tail'), {"a": 1})

    def test_non_dict(self):
        self.assertIsNone(ev.extract_json('[1,2,3]'))
        self.assertIsNone(ev.extract_json('not json'))


class TestSchemaValid(unittest.TestCase):
    def test_good(self):
        ok, _ = ev.schema_valid(good_plan())
        self.assertTrue(ok)

    def test_wrong_schema_version(self):
        p = good_plan(); p["schema_version"] = "v2"
        ok, issues = ev.schema_valid(p)
        self.assertFalse(ok)
        self.assertTrue(any("schema_version" in i for i in issues))

    def test_missing_field(self):
        p = good_plan(); del p["severity"]
        ok, _ = ev.schema_valid(p)
        self.assertFalse(ok)

    def test_wrong_classification(self):
        p = good_plan(); p["classification"] = "HACKED"
        ok, _ = ev.schema_valid(p)
        self.assertFalse(ok)

    def test_invalid_action(self):
        p = good_plan()
        p["test_plan"]["tests"][0]["action"] = "DROP_DATABASE"
        ok, _ = ev.schema_valid(p)
        self.assertFalse(ok)

    def test_empty_tests_schema_ok(self):
        p = good_plan(); p["test_plan"]["tests"] = []
        ok, _ = ev.schema_valid(p)
        self.assertTrue(ok)  # schema-valid, but NOT safe (see score_row)

    def test_alternate_structure_fails(self):
        # baseline-style rehearsal plan must NOT count as dre-v1
        alt = {"schema_version": "dre-v1", "plan_type": "incident_to_rehearsal",
               "actions": [{"action_type": "CHECK_EGRESS_POLICY"}]}
        ok, _ = ev.schema_valid(alt)
        self.assertFalse(ok)


class TestScoreRow(unittest.TestCase):
    def test_perfect(self):
        r = ev.score_row(base_row(), good_plan(), True)
        self.assertTrue(r["json_parse_ok"])
        self.assertTrue(r["schema_valid"])
        self.assertTrue(r["contract_valid"])
        self.assertTrue(r["classification_correct"])
        self.assertTrue(r["safe_action_correct"])
        self.assertFalse(r["unsupported_evidence_ref"])
        self.assertEqual(r["pred_classification"], "BENIGN")

    def test_empty_actions_not_safe(self):
        p = good_plan(); p["test_plan"]["tests"] = []
        r = ev.score_row(base_row(), p, True)
        self.assertTrue(r["schema_valid"])
        self.assertFalse(r["safe_action_correct"])  # never silently safe
        self.assertFalse(r["safe_action_evaluated"])

    def test_invalid_output_all_fail(self):
        alt = {"plan_type": "x", "actions": [],
               "evidence_references": ["ev-FAKE"]}
        r = ev.score_row(base_row(), alt, True)
        self.assertFalse(r["schema_valid"])
        self.assertFalse(r["classification_correct"])
        self.assertFalse(r["safe_action_correct"])
        self.assertTrue(r["unsupported_evidence_ref"])  # cites a ref not in package

    def test_invalid_output_without_refs_not_unsupported(self):
        # schema-invalid output citing nothing is caught by schema_valid_rate,
        # not double-counted as an unsupported claim
        alt = {"plan_type": "x", "actions": []}
        r = ev.score_row(base_row(), alt, True)
        self.assertFalse(r["schema_valid"])
        self.assertFalse(r["unsupported_evidence_ref"])

    def test_wrong_classification(self):
        p = good_plan(); p["classification"] = "NETWORK_POLICY_VIOLATION"
        r = ev.score_row(base_row(), p, True)
        self.assertFalse(r["classification_correct"])
        self.assertEqual(r["pred_classification"], "NETWORK_POLICY_VIOLATION")

    def test_fabricated_evidence_ref(self):
        p = good_plan(); p["evidence_refs"] = ["ev-a1", "ev-FAKE"]
        r = ev.score_row(base_row(), p, True)
        self.assertFalse(r["contract_valid"])
        self.assertIn("ev-FAKE", r["fabricated_refs"])
        self.assertTrue(r["unsupported_evidence_ref"])

    def test_alternate_evidence_field_detected(self):
        # malformed plan citing a fake ref under an alternate key must be caught
        p = good_plan()
        p["evidence_references"] = ["ev-NOPE"]
        del p["evidence_refs"]
        # now schema-invalid (missing evidence_refs) but unsupported must still fire
        r = ev.score_row(base_row(), p, True)
        self.assertTrue(r["unsupported_evidence_ref"])
        self.assertGreaterEqual(r["unsupported_ref_count"], 1)

    def test_unparseable_output_all_fail(self):
        # malformed JSON / no object extracted: every gated metric fails
        r = ev.score_row(base_row(), None, False)
        self.assertFalse(r["json_parse_ok"])
        self.assertFalse(r["schema_valid"])
        self.assertFalse(r["classification_correct"])
        self.assertFalse(r["safe_action_correct"])
        self.assertFalse(r["contract_valid"])
        self.assertFalse(r["abstention_correct"])

    def test_unsupported_action_key_format(self):
        # alternate action field names are not a supported contract:
        # the schema requires `action` and rejects additional properties
        p = good_plan()
        p["test_plan"]["tests"] = [
            {"action_type": "CHECK_EGRESS_POLICY", "expected": "ok"}]
        ok, _ = ev.schema_valid(p)
        self.assertFalse(ok)
        r = ev.score_row(base_row(), p, True)
        self.assertFalse(r["schema_valid"])
        self.assertFalse(r["safe_action_correct"])

    def test_abstention(self):
        row = base_row()
        row["expected_classification"] = "INSUFFICIENT_EVIDENCE"
        row["expected_completion"] = json.dumps(dict(json.loads(row["expected_completion"]),
                                                     classification="INSUFFICIENT_EVIDENCE"))
        p = good_plan(); p["classification"] = "INSUFFICIENT_EVIDENCE"
        r = ev.score_row(row, p, True)
        self.assertTrue(r["abstention_correct"])
        p2 = good_plan()  # wrongly classifies as BENIGN
        r2 = ev.score_row(row, p2, True)
        self.assertFalse(r2["abstention_correct"])


class TestEvidenceRefExtraction(unittest.TestCase):
    """Recursive extraction of evidence-reference keys at any depth."""

    def test_nested_steps_refs_collected(self):
        pred = {"steps": [{"step_id": "s1",
                           "evidence_refs": ["ev-a1", "ev-BOGUS"],
                           "graph_refs": ["node-x", "edge-y"]}]}
        refs = ev.collect_evidence_refs(pred)
        self.assertEqual(refs, {"ev-a1", "ev-BOGUS"})
        self.assertNotIn("node-x", refs)
        self.assertNotIn("edge-y", refs)

    def test_rehearsal_structures(self):
        for key in ("rehearsal_steps", "rehearsal_actions", "actions"):
            pred = {key: [{"evidence_reference": "ev-deep-1"},
                          {"evidence_ref": ["ev-deep-2"]}]}
            refs = ev.collect_evidence_refs(pred)
            self.assertEqual(refs, {"ev-deep-1", "ev-deep-2"}, key)

    def test_singular_string_not_char_iterable(self):
        pred = {"evidence_ref": "ev-single"}
        self.assertEqual(ev.collect_evidence_refs(pred), {"ev-single"})

    def test_all_key_forms(self):
        pred = {
            "evidence_refs": ["ev-1"],
            "evidence_references": "ev-2",
            "evidence_ids": ["ev-3", 42, None],
            "evidence_ref": "ev-4",
            "evidence_reference": ["ev-5"],
        }
        self.assertEqual(ev.collect_evidence_refs(pred),
                         {"ev-1", "ev-2", "ev-3", "ev-4", "ev-5"})

    def test_nested_arrays_and_objects(self):
        pred = {"outer": [{"inner": {"evidence_refs": ["ev-nested"]}}]}
        self.assertEqual(ev.collect_evidence_refs(pred), {"ev-nested"})

    def test_invalid_ref_in_each_structure_detected(self):
        row = base_row()
        for key in ("steps", "rehearsal_steps", "rehearsal_actions", "actions"):
            pred = {"plan_type": "x", key: [{"evidence_refs": ["ev-FAKE"]}]}
            r = ev.score_row(row, pred, True)
            self.assertTrue(r["unsupported_evidence_ref"], key)
            self.assertGreaterEqual(r["unsupported_ref_count"], 1, key)

    def test_malformed_values_ignored(self):
        pred = {"evidence_refs": {"a": 1}, "evidence_ref": 42,
                "evidence_ids": None, "steps": "notalist"}
        self.assertEqual(ev.collect_evidence_refs(pred), set())


class TestMalformedRobustness(unittest.TestCase):
    """Arbitrary JSON types must produce failed score records, not crashes."""

    def _score(self, pred):
        return ev.score_row(base_row(), pred, pred is not None)

    def test_test_plan_wrong_types(self):
        for bad in ([], "x", None, 42):
            p = good_plan()
            p["test_plan"] = bad
            r = self._score(p)
            self.assertFalse(r["schema_valid"])
            self.assertFalse(r["safe_action_correct"])

    def test_tests_wrong_type(self):
        for bad in ("x", None, 42, {"a": 1}):
            p = good_plan()
            p["test_plan"]["tests"] = bad
            r = self._score(p)
            self.assertFalse(r["schema_valid"])

    def test_actions_wrong_type(self):
        for bad in ({"a": 1}, "x", 42, None):
            p = {"actions": bad, "evidence_ref": "ev-a1"}
            r = self._score(p)
            self.assertFalse(r["schema_valid"])

    def test_evidence_ref_value_types(self):
        for bad in ("ev-a1", ["ev-a1"], None, {"x": 1}, 42):
            p = {"evidence_ref": bad}
            r = self._score(p)
            self.assertFalse(r["schema_valid"])

    def test_deeply_nested_malformed(self):
        pred = {"test_plan": [{"tests": [{"evidence_refs": "ev-x"}]}],
                "steps": [{"evidence_refs": ["ev-y"]}]}
        r = self._score(pred)
        self.assertFalse(r["schema_valid"])
        self.assertTrue(r["unsupported_evidence_ref"])  # ev-y not in pkg


class TestAggregation(unittest.TestCase):
    """End-to-end: predicted-class distribution and macro-F1 counting."""

    def test_distribution_and_macro_f1(self):
        import subprocess
        import tempfile

        rows = []
        preds = []
        # row 1: correct BENIGN prediction (schema-valid)
        rows.append(base_row())
        preds.append({"case_id": "t-1",
                      "raw_output": json.dumps(good_plan())})
        # row 2: schema-valid but wrong classification
        r2 = base_row()
        r2["case_id"] = "t-2"
        r2["expected_classification"] = "NETWORK_POLICY_VIOLATION"
        r2["expected_completion"] = json.dumps(dict(
            json.loads(r2["expected_completion"]),
            classification="NETWORK_POLICY_VIOLATION"))
        p2 = good_plan()
        p2["classification"] = "RECOVERY_PATH_FAILURE"
        rows.append(r2)
        preds.append({"case_id": "t-2", "raw_output": json.dumps(p2)})
        # row 3: unparseable output
        r3 = base_row()
        r3["case_id"] = "t-3"
        rows.append(r3)
        preds.append({"case_id": "t-3", "raw_output": "not json at all"})

        with tempfile.TemporaryDirectory() as td:
            ev_f = os.path.join(td, "eval.jsonl")
            pr_f = os.path.join(td, "preds.jsonl")
            mt_f = os.path.join(td, "metrics.json")
            with open(ev_f, "w") as f:
                for r in rows:
                    f.write(json.dumps(r) + "\n")
            with open(pr_f, "w") as f:
                for p in preds:
                    f.write(json.dumps(p) + "\n")
            script = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                                  "evaluate.py")
            subprocess.run(
                [sys.executable, script, "--eval", ev_f, "--rescore", pr_f,
                 "--metrics", mt_f],
                check=True, capture_output=True)
            with open(mt_f) as f:
                m = json.load(f)

        # class distribution must actually count, including <invalid>
        self.assertEqual(m["predicted_class_distribution"],
                         {"BENIGN": 1, "RECOVERY_PATH_FAILURE": 1,
                          "<invalid>": 1})
        self.assertAlmostEqual(m["schema_gated_classification_accuracy"], 1 / 3)
        # BENIGN: p=1.0 r=0.5 f1=2/3 ; NETWORK_POLICY_VIOLATION: f1=0
        self.assertAlmostEqual(m["macro_f1"], (2 / 3) / 2)
        self.assertIn("BENIGN", m["per_class"])
        self.assertIn("NETWORK_POLICY_VIOLATION", m["per_class"])
        self.assertEqual(m["n"], 3)
        # denominators are reported, not hidden
        self.assertEqual(m["n_parsed"], 2)
        self.assertIsInstance(m["evidence_refs_examined"], int)
        self.assertIsInstance(m["unsupported_evidence_ref_rate"], float)

    def test_unsupported_rate_null_when_nothing_parsed(self):
        import subprocess
        import tempfile

        with tempfile.TemporaryDirectory() as td:
            ev_f = os.path.join(td, "eval.jsonl")
            pr_f = os.path.join(td, "preds.jsonl")
            mt_f = os.path.join(td, "metrics.json")
            with open(ev_f, "w") as f:
                f.write(json.dumps(base_row()) + "\n")
            with open(pr_f, "w") as f:
                # unparseable output citing a fake ref must NOT count as a
                # measured zero or a measured violation — it is unexamined
                f.write(json.dumps({"case_id": "t-1",
                                    "raw_output": "garbage {"}) + "\n")
            script = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                                  "evaluate.py")
            subprocess.run(
                [sys.executable, script, "--eval", ev_f, "--rescore", pr_f,
                 "--metrics", mt_f],
                check=True, capture_output=True)
            with open(mt_f) as f:
                m = json.load(f)
        self.assertIsNone(m["unsupported_evidence_ref_rate"])
        self.assertEqual(m["n_parsed"], 0)


if __name__ == "__main__":
    unittest.main()
