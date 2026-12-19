#!/usr/bin/env python3
"""Build the Adaption training file and the held-out eval set from a generated
dataset directory.

- train-upload.jsonl: rows whose case_id is NOT in the held-out eval cases.
- eval-extra.jsonl: held-out variant cases joined with ground-truth labels.
- eval-frozen.jsonl: copy of submission/frozen-evaluation.jsonl normalized to
  the same record shape (prompt + expected_* fields).

Held-out cases are entire scenario CASES (all their variants), so no near-
duplicate of an eval prompt appears in training.
"""
import json
import os
import sys

HELD_OUT_CASE_PREFIXES = ("s5-c3-", "s4-c6-", "s1-c4-")


def base_case(case_id):
    # strip -vN variant suffix
    if "-v" in case_id:
        return case_id.rsplit("-v", 1)[0]
    return case_id


def main(gen_dir, out_dir):
    os.makedirs(out_dir, exist_ok=True)
    gt = {}
    for line in open(os.path.join(gen_dir, "ground-truth.jsonl")):
        g = json.loads(line)
        gt[g["case_id"]] = g

    held_bases = {"s5-c3-tool-identity-spoofing", "s4-c6-policy-network-timing-breach",
                  "s1-c4-review"}
    train_rows, eval_rows = [], []
    for split in ("train", "validation", "test"):
        path = os.path.join(gen_dir, split + ".jsonl")
        if not os.path.exists(path):
            continue
        for line in open(path):
            r = json.loads(line)
            cid = r["case_id"]
            # never train on sealed test or validation-family rows
            if split != "train":
                continue
            b = base_case(cid)
            g = gt.get(cid) or gt.get(b) or {}
            rec = {
                "prompt": r["prompt"],
                "completion": r["completion"],
                "case_id": cid,
                "expected_classification": g.get("classification"),
                "expected_decision": g.get("expected_decision"),
            }
            # also attach expected completion for evidence/action scoring
            try:
                rec["expected_completion"] = json.loads(r["completion"])
            except Exception:
                pass
            if b in held_bases:
                eval_rows.append(rec)
            else:
                train_rows.append(rec)

    with open(os.path.join(out_dir, "train-upload.jsonl"), "w") as f:
        for r in train_rows:
            f.write(json.dumps(r) + "\n")
    with open(os.path.join(out_dir, "eval-extra.jsonl"), "w") as f:
        for r in eval_rows:
            f.write(json.dumps(r) + "\n")
    print("train", len(train_rows), "eval-extra", len(eval_rows))


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
