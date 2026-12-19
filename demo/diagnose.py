#!/usr/bin/env python3
"""DREVK diagnostic demo.

Runs one frozen dre-v1 incident package through a chat model and scores the
structured plan it returns. Optionally compares against the deterministic
simulator oracle output for the same case.

Usage:
  python3 demo/diagnose.py --case s5-c1-unauthorized-delegation \
      --endpoint http://127.0.0.1:8080 --model qwen35 \
      --dataset datasets/generated

  python3 demo/diagnose.py --case s2-c3-digest-mismatch --oracle-only
"""
import argparse
import json
import os
import re
import ssl
import sys
import urllib.request

try:
    import certifi
    _SSL_CTX = ssl.create_default_context(cafile=certifi.where())
except Exception:
    _SSL_CTX = ssl.create_default_context()

REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))

CLASSIFICATIONS = {
    "AGENT_INPUT_MANIPULATION", "TOOL_INTEGRITY_MISMATCH",
    "IDENTITY_OR_DELEGATION_VIOLATION", "ARTIFACT_SIGNATURE_FAILURE",
    "BUILD_PROVENANCE_FAILURE", "NETWORK_POLICY_VIOLATION",
    "DEPENDENCY_UNAVAILABLE", "RECOVERY_PATH_FAILURE", "COMPOUND_INCIDENT",
    "BENIGN", "INSUFFICIENT_EVIDENCE",
}
SEVERITIES = {"INFO", "LOW", "MEDIUM", "HIGH", "CRITICAL", "UNKNOWN"}
ACTIONS = {
    "VERIFY_SIGNATURE", "VERIFY_PROVENANCE", "CHECK_TOOL_SCHEMA_FINGERPRINT",
    "INSPECT_ARGUMENT_PROVENANCE", "CHECK_AUTHORIZATION_POLICY",
    "INSPECT_DEPENDENCY_GRAPH", "CHECK_EGRESS_POLICY",
    "SIMULATE_LOCAL_DEPENDENCY_FAILURE", "VERIFY_BACKUP_RESTORE",
    "VERIFY_RECOVERY_PATH", "REQUEST_HUMAN_APPROVAL", "ABSTAIN",
}
REQUIRED = ["schema_version", "classification", "severity", "affected_assets",
            "evidence_refs", "failure_path", "test_plan",
            "verification_assertions", "rollback_requirements",
            "human_approval_required", "uncertainty"]


def load_case(dataset_dir, case_id):
    for split in ("train", "validation", "test"):
        path = os.path.join(dataset_dir, split + ".jsonl")
        if not os.path.exists(path):
            continue
        for line in open(path):
            r = json.loads(line)
            if r.get("case_id") == case_id:
                return r
    return None


def load_gt(dataset_dir, case_id):
    path = os.path.join(dataset_dir, "ground-truth.jsonl")
    if not os.path.exists(path):
        return {}
    for line in open(path):
        g = json.loads(line)
        if g.get("case_id") == case_id:
            return g
    return {}


def evidence_ids(prompt):
    pkg = json.loads(prompt)
    ids = set()
    for key in ("agent_evidence", "network_evidence", "crypto_evidence", "recovery_evidence"):
        for e in pkg.get(key) or []:
            if isinstance(e, dict) and e.get("evidence_id"):
                ids.add(e["evidence_id"])
    return ids


def extract_json(text):
    text = text.strip()
    text = re.sub(r"^```(?:json)?\s*", "", text)
    text = re.sub(r"\s*```$", "", text)
    try:
        return json.loads(text)
    except Exception:
        m = re.search(r"\{.*\}", text, re.S)
        if m:
            try:
                return json.loads(m.group(0))
            except Exception:
                return None
    return None


def call_model(endpoint, model, prompt, api_key=None, max_tokens=2048):
    body = {"model": model,
            "messages": [{"role": "user", "content": prompt}],
            "temperature": 0, "max_tokens": max_tokens}
    req = urllib.request.Request(
        endpoint.rstrip("/") + "/chat/completions",
        data=json.dumps(body).encode(),
        headers={"Content-Type": "application/json",
                 **({"Authorization": f"Bearer {api_key}"} if api_key else {})})
    with urllib.request.urlopen(req, timeout=600, context=_SSL_CTX) as resp:
        data = json.loads(resp.read())
    msg = data["choices"][0]["message"]
    return msg.get("content") or ""


def validate_plan(pred, prompt):
    """Lightweight structural validation mirroring the DREVK output contract."""
    issues = []
    if not isinstance(pred, dict):
        return ["output is not a JSON object"]
    for k in REQUIRED:
        if k not in pred:
            issues.append(f"missing field: {k}")
    if pred.get("schema_version") != "dre-v1":
        issues.append("schema_version must be dre-v1")
    if pred.get("classification") not in CLASSIFICATIONS:
        issues.append(f"invalid classification: {pred.get('classification')}")
    if pred.get("severity") not in SEVERITIES:
        issues.append(f"invalid severity: {pred.get('severity')}")
    ids = evidence_ids(prompt)
    for ref in pred.get("evidence_refs") or []:
        if ref not in ids:
            issues.append(f"evidence_ref not in package: {ref}")
    tp = pred.get("test_plan") or {}
    if tp.get("environment") not in ("isolated_sandbox", "local_fixture"):
        issues.append("test_plan.environment invalid")
    for t in tp.get("tests") or []:
        if t.get("action") not in ACTIONS:
            issues.append(f"invalid action: {t.get('action')}")
        for ref in t.get("evidence_refs") or []:
            if ref not in ids:
                issues.append(f"test evidence_ref not in package: {ref}")
    return issues


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--case", required=True)
    ap.add_argument("--dataset", default=os.path.join(REPO, "datasets", "generated"))
    ap.add_argument("--endpoint", default="http://127.0.0.1:8080")
    ap.add_argument("--model", default="local-model")
    ap.add_argument("--api-key", default=None,
                    help="API key; defaults to $DREVK_API_KEY, "
                         "$ADAPTION_API_KEY or $OPENAI_API_KEY")
    ap.add_argument("--oracle-only", action="store_true",
                    help="print the deterministic oracle plan without calling a model")
    ap.add_argument("--raw", action="store_true", help="print raw model output")
    ap.add_argument("--max-tokens", type=int, default=8192)
    args = ap.parse_args()
    if args.api_key is None:
        args.api_key = (os.environ.get("DREVK_API_KEY")
                        or os.environ.get("ADAPTION_API_KEY")
                        or os.environ.get("OPENAI_API_KEY"))

    rec = load_case(args.dataset, args.case)
    if not rec:
        print(f"case {args.case} not found in {args.dataset}", file=sys.stderr)
        return 2
    gt = load_gt(args.dataset, args.case)
    prompt = rec["prompt"]

    print(f"case: {args.case}")
    print(f"family: {rec.get('scenario_family')}  split-record: {rec.get('case_id')}")
    print(f"oracle classification: {gt.get('classification')}   "
          f"expected decision: {gt.get('expected_decision')}   "
          f"oracle result: {(gt.get('oracle_result') or {}).get('result')}")

    if args.oracle_only:
        plan = json.loads(rec["completion"])
        print("\n--- deterministic oracle plan (NOT a model prediction) ---")
        print(json.dumps(plan, indent=2)[:6000])
        return 0

    print(f"\nendpoint: {args.endpoint}  model: {args.model}")
    text = call_model(args.endpoint, args.model, prompt, api_key=args.api_key,
                      max_tokens=args.max_tokens)
    if args.raw:
        print("\n--- raw output ---\n" + text)
    pred = extract_json(text)
    if pred is None:
        print("\nMODEL OUTPUT IS NOT VALID JSON")
        print(text[:2000])
        return 1
    issues = validate_plan(pred, prompt)
    print("\n--- model diagnosis ---")
    print(json.dumps(pred, indent=2)[:6000])
    print("\n--- structural validation ---")
    if issues:
        for i in issues:
            print("FAIL:", i)
    else:
        print("PASS: output satisfies the dre-v1 structural contract")
    exp_class = gt.get("classification")
    print(f"\nclassification match: {'YES' if pred.get('classification') == exp_class else 'NO'} "
          f"(model={pred.get('classification')} oracle={exp_class})")
    return 0


if __name__ == "__main__":
    sys.exit(main())
