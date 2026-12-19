#!/usr/bin/env python3
"""Determinism and split-safety checks for the variant generator.

Run from the repo root AFTER `python3 research/variant-gen/gen_variants.py 140`
has produced scenarios-v2 (the test regenerates it and requires byte-identical
output). The Go dataset validator separately enforces exact/near-duplicate
prompt rejection, family split isolation and leakage audits.
"""
import hashlib
import os
import subprocess
import sys
import unittest

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
GEN = os.path.join(ROOT, "research", "variant-gen", "gen_variants.py")
V2 = os.path.join(ROOT, "scenarios-v2")
PINNED = {"s1-c1-benign", "s2-c4-missing-provenance"}


def tree_hashes():
    out = {}
    for dirpath, _dirs, files in os.walk(V2):
        for fn in sorted(files):
            p = os.path.join(dirpath, fn)
            rel = os.path.relpath(p, V2)
            with open(p, "rb") as f:
                out[rel] = hashlib.sha256(f.read()).hexdigest()
    return out


class TestVariantGenerator(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        if not os.path.isdir(V2):
            raise unittest.SkipTest("scenarios-v2 not generated")
        cls.before = tree_hashes()
        subprocess.run([sys.executable, GEN, "140"], cwd=ROOT,
                       check=True, capture_output=True)
        cls.after = tree_hashes()

    def test_byte_identical_regeneration(self):
        self.assertEqual(self.before, self.after,
                         "gen_variants.py 140 must reproduce scenarios-v2 "
                         "byte-for-byte")

    def test_pinned_cases_have_no_variants(self):
        for base in PINNED:
            for rel in self.after:
                stem = os.path.splitext(os.path.basename(rel))[0]
                self.assertFalse(
                    stem.startswith(base + "-v"),
                    f"variant generated from pinned case {base}: {rel}")

    def test_s3_has_no_variants(self):
        # s3 overlaps the frozen evaluation fixture; it must stay canonical
        for rel in self.after:
            if rel.startswith("s3"):
                stem = os.path.splitext(os.path.basename(rel))[0]
                self.assertNotIn("-v", stem, f"s3 variant found: {rel}")

    def test_held_out_bases_only_eval_eligible(self):
        # variants of held-out cases may exist for the eval-extra split, but
        # build_splits.py must route every variant of a held-out base to
        # eval-extra and never to train-upload. Verify with a fixture dir.
        import json
        import tempfile
        sys.path.insert(0, os.path.join(ROOT, "research", "eval-harness"))
        import build_splits  # noqa: E402

        # held-out variants live in the dataset's train split; build_splits
        # diverts them to eval-extra. The sealed test row stays in test.
        cases = [
            ("s1-c2-injection-v1", "train"),
            ("s5-c3-tool-identity-spoofing-v7", "train"),
            ("s4-c6-policy-network-timing-breach-v3", "train"),
            ("s1-c4-review-v9", "train"),
            ("s2-c4-missing-provenance", "test"),  # sealed: never uploaded
        ]
        with tempfile.TemporaryDirectory() as gen, \
                tempfile.TemporaryDirectory() as out:
            gt = [{"case_id": c, "classification": "BENIGN",
                   "expected_decision": "allow"} for c, _ in cases]
            with open(os.path.join(gen, "ground-truth.jsonl"), "w") as f:
                for g in gt:
                    f.write(json.dumps(g) + "\n")
            splits = {}
            for cid, split in cases:
                splits.setdefault(split, []).append(
                    {"case_id": cid, "prompt": "{}", "completion": "{}"})
            for split, rows in splits.items():
                with open(os.path.join(gen, split + ".jsonl"), "w") as f:
                    for r in rows:
                        f.write(json.dumps(r) + "\n")
            build_splits.main(gen, out)
            train_ids = {json.loads(l)["case_id"]
                         for l in open(os.path.join(out, "train-upload.jsonl"))}
            eval_ids = {json.loads(l)["case_id"]
                        for l in open(os.path.join(out, "eval-extra.jsonl"))}
        self.assertEqual(train_ids, {"s1-c2-injection-v1"})
        self.assertEqual(eval_ids, {"s5-c3-tool-identity-spoofing-v7",
                                    "s4-c6-policy-network-timing-breach-v3",
                                    "s1-c4-review-v9"})
        self.assertNotIn("s2-c4-missing-provenance", train_ids | eval_ids)


if __name__ == "__main__":
    unittest.main()
