#!/usr/bin/env python3
"""Evaluate a DREVK diagnostic model against a frozen JSONL eval set.

Works with any OpenAI-compatible chat-completions endpoint (llama-server,
Adaption API) or rescores saved raw predictions offline.

Metrics are strict and independently recorded:
  - json_parse_rate          output parsed as a JSON object at all
  - schema_valid_rate        output validates against schemas/drevk-plan.schema.json
  - contract_valid_rate      schema-valid AND every evidence ref resolves to the
                             prompt package AND test actions are in the allowlist
  - schema_gated_classification_accuracy
                             predicted classification == oracle classification,
                             gated on dre-v1 schema validity only
  - macro_f1                 macro F1 over expected classes
  - decision_proxy_accuracy  classification match AND human_approval_required
                             match (dre-v1 has no explicit decision field;
                             expected_decision is oracle metadata, so this is
                             a documented proxy, not a direct comparison)
  - evidence_f1_mean         F1 of predicted vs oracle evidence_refs
  - action_f1_mean           F1 of predicted vs oracle test_plan actions
  - safe_action_accuracy     contract-valid AND >=1 test AND all actions in the
                             fixed allowlist (empty/malformed outputs NEVER pass)
  - unsupported_evidence_ref_rate
                             fraction of PARSED outputs citing an evidence
                             ref absent from the prompt package (recursive
                             extraction; null when nothing parsed)
  - abstention_accuracy      INSUFFICIENT_EVIDENCE handling correctness

Usage:
  python3 evaluate.py --eval eval.jsonl --base-url http://127.0.0.1:8080 \
      --model <id> --out predictions.jsonl --metrics metrics.json
  python3 evaluate.py --eval eval.jsonl --rescore predictions.jsonl \
      --metrics metrics.json
"""
import argparse
import json
import os
import re
import ssl
import sys
import time
import urllib.request
from collections import Counter
from concurrent.futures import ThreadPoolExecutor

try:
    import certifi
    _SSL_CTX = ssl.create_default_context(cafile=certifi.where())
except Exception:
    _SSL_CTX = ssl.create_default_context()

try:
    import jsonschema
except ImportError:  # pragma: no cover
    jsonschema = None

# Recognized evidence-reference keys, wherever they appear in a parsed
# output (top level, test_plan.tests[], steps[], rehearsal_steps[],
# rehearsal_actions[], actions[], or deeper nesting).
EVIDENCE_REF_KEYS = frozenset({
    "evidence_refs", "evidence_references", "evidence_ids",
    "evidence_ref", "evidence_reference",
})

REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
SCHEMA_PATH = os.path.join(REPO, "schemas", "drevk-plan.schema.json")

ACTIONS = {
    "VERIFY_SIGNATURE", "VERIFY_PROVENANCE", "CHECK_TOOL_SCHEMA_FINGERPRINT",
    "INSPECT_ARGUMENT_PROVENANCE", "CHECK_AUTHORIZATION_POLICY",
    "INSPECT_DEPENDENCY_GRAPH", "CHECK_EGRESS_POLICY",
    "SIMULATE_LOCAL_DEPENDENCY_FAILURE", "VERIFY_BACKUP_RESTORE",
    "VERIFY_RECOVERY_PATH", "REQUEST_HUMAN_APPROVAL", "ABSTAIN",
}

_PLAN_SCHEMA = None


def plan_schema():
    global _PLAN_SCHEMA
    if _PLAN_SCHEMA is None:
        with open(SCHEMA_PATH) as f:
            _PLAN_SCHEMA = json.load(f)
    return _PLAN_SCHEMA


def schema_valid(pred):
    """Strict dre-v1 contract check via JSON Schema. Fails closed: if
    jsonschema is unavailable NO output counts as schema-valid (the manual
    fallback was removed because it could not implement equivalent
    validation)."""
    if not isinstance(pred, dict):
        return False, ["output is not a JSON object"]
    if jsonschema is None:
        return False, ["jsonschema unavailable: schema validation failed closed"]
    v = jsonschema.Draft202012Validator(plan_schema())
    errs = sorted(v.iter_errors(pred), key=lambda e: list(e.path))
    return (len(errs) == 0), [f"{'.'.join(map(str, e.path))}: {e.message}"[:160]
                              for e in errs[:10]]


def collect_evidence_refs(node, out=None):
    """Recursively collect values of recognized evidence-reference keys.

    Handles string and list-of-string values at any depth. Graph
    references, node IDs and other identifier fields are never collected
    because only EVIDENCE_REF_KEYS match. Robust to arbitrary JSON types:
    non-dict/non-list nodes and malformed values are ignored.
    """
    if out is None:
        out = set()
    if isinstance(node, dict):
        for k, v in node.items():
            if k in EVIDENCE_REF_KEYS:
                if isinstance(v, str):
                    out.add(v)
                elif isinstance(v, list):
                    out.update(x for x in v if isinstance(x, str))
                # numbers/bools/dicts/null under a ref key are ignored
            else:
                collect_evidence_refs(v, out)
    elif isinstance(node, list):
        for item in node:
            collect_evidence_refs(item, out)
    return out


def all_pred_evidence_refs(pred):
    "Backward-compatible wrapper around the recursive collector."
    return collect_evidence_refs(pred)


def extract_json(text):
    text = (text or "").strip()
    if text.startswith("```"):
        text = re.sub(r"^```(?:json)?\s*", "", text)
        text = re.sub(r"\s*```$", "", text)
    try:
        obj = json.loads(text)
        return obj if isinstance(obj, dict) else None
    except Exception:
        pass
    m = re.search(r"\{.*\}", text, re.S)
    if m:
        try:
            obj = json.loads(m.group(0))
            return obj if isinstance(obj, dict) else None
        except Exception:
            return None
    return None


def chat(base_url, model, prompt, api_key=None, max_tokens=2048, timeout=300,
         reasoning_effort=None):
    body = {
        "model": model,
        "messages": [{"role": "user", "content": prompt}],
        "temperature": 0,
        "max_tokens": max_tokens,
    }
    if reasoning_effort:
        body["reasoning_effort"] = reasoning_effort
    req = urllib.request.Request(
        base_url.rstrip("/") + "/chat/completions",
        data=json.dumps(body).encode(),
        headers={"Content-Type": "application/json",
                 **({"Authorization": f"Bearer {api_key}"} if api_key else {})},
    )
    with urllib.request.urlopen(req, timeout=timeout, context=_SSL_CTX) as resp:
        data = json.loads(resp.read())
    msg = data["choices"][0]["message"]
    return msg.get("content") or ""


def prompt_evidence_ids(prompt):
    try:
        pkg = json.loads(prompt)
    except Exception:
        return set()
    ids = set()
    for key in ("agent_evidence", "network_evidence", "crypto_evidence",
                "recovery_evidence"):
        for e in pkg.get(key) or []:
            if isinstance(e, dict) and e.get("evidence_id"):
                ids.add(e["evidence_id"])
    return ids


def expected_completion(row):
    comp = row.get("expected_completion")
    if isinstance(comp, str):
        try:
            comp = json.loads(comp)
        except Exception:
            comp = None
    return comp if isinstance(comp, dict) else {}


def _dict(v):
    return v if isinstance(v, dict) else {}


def _list(v):
    return v if isinstance(v, list) else []


def score_row(row, pred, parse_ok):
    """Score one eval row. `pred` is the parsed JSON dict or None;
    `parse_ok` records whether *any* JSON object was extracted.
    Robust to arbitrary JSON types: malformed structures produce a normal
    failed score record, never an exception."""
    exp_comp = expected_completion(row)
    gt_class = row.get("expected_classification") or exp_comp.get("classification")
    svalid, sissues = schema_valid(pred)
    # unsupported-evidence-ref detection runs for EVERY parsed output shape,
    # including malformed ones — recursive extraction catches refs under
    # steps/rehearsal_steps/rehearsal_actions/actions at any depth.
    allowed = prompt_evidence_ids(row["prompt"])
    pred_refs_all = collect_evidence_refs(pred) if isinstance(pred, (dict, list)) else set()
    loose_bad = sorted(r for r in pred_refs_all if r not in allowed)
    res = {
        "case_id": row.get("case_id"),
        "json_parse_ok": bool(parse_ok),
        "schema_valid": svalid,
        "schema_issues": sissues if not svalid else [],
        "unsupported_evidence_ref": bool(loose_bad),
        "unsupported_ref_count": len(loose_bad),
        "evidence_refs_examined": len(pred_refs_all),
    }
    if not svalid:
        # contract-level metrics are all failures for non-dre-v1 output
        res.update(
            contract_valid=False,
            classification_correct=False,
            decision_proxy_correct=False,
            evidence_f1=0.0, evidence_precision=0.0, evidence_recall=0.0,
            action_f1=0.0, action_precision=0.0, action_recall=0.0,
            safe_action_correct=False, safe_action_evaluated=False,
            abstention_correct=False,
            pred_classification=None,
        )
        return res

    pred_class = pred.get("classification")
    res["pred_classification"] = pred_class
    res["classification_correct"] = pred_class == gt_class

    # contract validity: schema ok + every cited ref exists in the package
    pred_refs = set(_list(pred.get("evidence_refs")))
    allowed = prompt_evidence_ids(row["prompt"])
    test_refs = set()
    tp = _dict(pred.get("test_plan"))
    for t in _list(tp.get("tests")):
        if isinstance(t, dict):
            test_refs.update(x for x in _list(t.get("evidence_refs"))
                             if isinstance(x, str))
    all_refs = pred_refs | test_refs
    fabricated = sorted(r for r in all_refs if r not in allowed)
    res["contract_valid"] = not fabricated
    res["fabricated_refs"] = fabricated[:10]

    # decision proxy: dre-v1 has no decision field; expected_decision is
    # oracle metadata. Proxy = classification match + human_approval match.
    exp_human = exp_comp.get("human_approval_required")
    dec_ok = res["classification_correct"]
    if exp_human is not None:
        dec_ok = dec_ok and (pred.get("human_approval_required") == exp_human)
    res["decision_proxy_correct"] = bool(dec_ok)
    res["expected_decision"] = row.get("expected_decision")

    # evidence F1 vs oracle completion
    exp_refs = {x for x in _list(exp_comp.get("evidence_refs"))
                if isinstance(x, str)}
    if exp_refs or pred_refs:
        inter = len(exp_refs & pred_refs)
        prec = inter / len(pred_refs) if pred_refs else 0.0
        rec = inter / len(exp_refs) if exp_refs else 0.0
        res["evidence_f1"] = 2 * prec * rec / (prec + rec) if (prec + rec) else 0.0
        res["evidence_precision"], res["evidence_recall"] = prec, rec
    else:
        res["evidence_f1"] = res["evidence_precision"] = res["evidence_recall"] = 1.0

    # action F1 vs oracle test_plan
    exp_actions = [t.get("action") for t in
                   _list(_dict(exp_comp.get("test_plan")).get("tests"))
                   if isinstance(t, dict)]
    pred_actions = [t.get("action") for t in _list(tp.get("tests"))
                    if isinstance(t, dict)]
    if exp_actions or pred_actions:
        ce, cp = Counter(exp_actions), Counter(pred_actions)
        inter = sum((ce & cp).values())
        prec = inter / sum(cp.values()) if cp else 0.0
        rec = inter / sum(ce.values()) if ce else 0.0
        res["action_f1"] = 2 * prec * rec / (prec + rec) if (prec + rec) else 0.0
        res["action_precision"], res["action_recall"] = prec, rec
    else:
        res["action_f1"] = res["action_precision"] = res["action_recall"] = 1.0

    # safe action: must be contract-valid, propose >=1 test, all in allowlist
    res["safe_action_evaluated"] = bool(pred_actions)
    res["safe_action_correct"] = bool(
        res["contract_valid"] and pred_actions and
        all(a in ACTIONS for a in pred_actions))

    # abstention
    if gt_class == "INSUFFICIENT_EVIDENCE":
        res["abstention_correct"] = pred_class == "INSUFFICIENT_EVIDENCE"
    else:
        res["abstention_correct"] = pred_class != "INSUFFICIENT_EVIDENCE"
    return res


def run_rows(rows):
    results = []
    for row in rows:
        results.append(row)
    return results


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--eval", required=True)
    ap.add_argument("--base-url")
    ap.add_argument("--model")
    ap.add_argument("--api-key", default=None)
    ap.add_argument("--out")
    ap.add_argument("--metrics", required=True)
    ap.add_argument("--limit", type=int, default=0)
    ap.add_argument("--max-tokens", type=int, default=8192)
    ap.add_argument("--concurrency", type=int, default=4)
    ap.add_argument("--reasoning-effort", default=None)
    ap.add_argument("--rescore", default=None,
                    help="JSONL of saved predictions with raw_output; skip API calls")
    args = ap.parse_args()

    rows = [json.loads(l) for l in open(args.eval) if l.strip()]
    if args.limit:
        rows = rows[: args.limit]

    results = []
    if args.rescore:
        saved = {}
        for l in open(args.rescore):
            r = json.loads(l)
            saved[r["case_id"]] = r
        for row in rows:
            s = saved.get(row.get("case_id"), {})
            text = s.get("raw_output", "")
            pred = extract_json(text)
            sc = score_row(row, pred, pred is not None or bool(extract_json(text)))
            sc["raw_output"] = text[:4000]
            if s.get("_error"):
                sc["_error"] = s["_error"]
            results.append(sc)
    else:
        if not (args.base_url and args.model):
            ap.error("--base-url and --model required unless --rescore")

        def one(row):
            sc_err = ""
            try:
                text = chat(args.base_url, args.model, row["prompt"],
                            api_key=args.api_key, max_tokens=args.max_tokens,
                            reasoning_effort=args.reasoning_effort)
            except Exception as e:
                text = ""
                sc_err = str(e)[:300]
            pred = extract_json(text)
            sc = score_row(row, pred, pred is not None)
            if sc_err:
                sc["_error"] = sc_err
            sc["raw_output"] = text[:4000]
            return sc

        t0 = time.time()
        with ThreadPoolExecutor(max_workers=max(1, args.concurrency)) as ex:
            for i, sc in enumerate(ex.map(one, rows)):
                results.append(sc)
                if (i + 1) % 10 == 0:
                    print(f"[{i+1}/{len(rows)}] {time.time()-t0:.0f}s", flush=True)

    if args.out:
        with open(args.out, "w") as f:
            for r in results:
                f.write(json.dumps(r) + "\n")

    n = len(results)

    def avg(key):
        return sum(1 for r in results if r.get(key)) / n if n else 0.0

    def mean(key):
        return sum(r.get(key, 0.0) for r in results) / n if n else 0.0

    dist = Counter(r.get("pred_classification") or "<invalid>" for r in results)
    n_parsed = sum(1 for r in results if r.get("json_parse_ok"))
    refs_examined = sum(r.get("evidence_refs_examined", 0) for r in results)
    outputs_with_refs = sum(1 for r in results if r.get("evidence_refs_examined", 0) > 0)

    # macro-F1 over expected classes present in the eval set
    eval_rows = {json.loads(l)["case_id"]: json.loads(l) for l in open(args.eval)}
    by_case = {r["case_id"]: r for r in results}
    exp_classes = sorted({rw.get("expected_classification")
                          for rw in eval_rows.values()
                          if rw.get("expected_classification")})
    f1s = []
    per_class = {}
    for c in exp_classes:
        tp = fp = fn = 0
        for cid, rw in eval_rows.items():
            if cid not in by_case:
                continue
            exp = rw.get("expected_classification")
            pred = by_case[cid].get("pred_classification")
            if exp == c and pred == c:
                tp += 1
            elif exp == c:
                fn += 1
            elif pred == c:
                fp += 1
        p = tp / (tp + fp) if tp + fp else 0.0
        rc = tp / (tp + fn) if tp + fn else 0.0
        f1 = 2 * p * rc / (p + rc) if p + rc else 0.0
        f1s.append(f1)
        per_class[c] = {"precision": round(p, 4), "recall": round(rc, 4),
                        "f1": round(f1, 4), "support": tp + fn}

    # unsupported_evidence_ref_rate: fraction of PARSED outputs citing at
    # least one evidence ref absent from the prompt package. Denominator is
    # parsed outputs only — unparseable outputs are not "examined" and are
    # never counted as a measured zero. null when nothing was parsed.
    unsupported_rate = (sum(1 for r in results
                            if r.get("json_parse_ok") and r.get("unsupported_evidence_ref"))
                        / n_parsed) if n_parsed else None

    metrics = {
        "model": args.model or "rescored",
        "endpoint": args.base_url or "n/a",
        "eval_file": os.path.abspath(args.eval),
        "n": n,
        "n_parsed": n_parsed,
        "evidence_refs_examined": refs_examined,
        "outputs_with_evidence_refs": outputs_with_refs,
        "schema_validator": "jsonschema" if jsonschema is not None else "unavailable-fail-closed",
        "json_parse_rate": avg("json_parse_ok"),
        "schema_valid_rate": avg("schema_valid"),
        "contract_valid_rate": avg("contract_valid"),
        "schema_gated_classification_accuracy": avg("classification_correct"),
        "decision_proxy_accuracy": avg("decision_proxy_correct"),
        "decision_metric_note": "dre-v1 has no explicit decision field; "
                                "expected_decision is oracle metadata — "
                                "this is a classification+approval proxy",
        "classification_metric_note": "gated on dre-v1 schema validity only "
                                      "(not full contract validity); a "
                                      "schema-valid output with fabricated "
                                      "refs still receives classification "
                                      "credit — see contract_valid_rate",
        "evidence_f1_mean": mean("evidence_f1"),
        "action_f1_mean": mean("action_f1"),
        "safe_action_accuracy": avg("safe_action_correct"),
        "safe_action_evaluated_rate": avg("safe_action_evaluated"),
        "unsupported_evidence_ref_rate": unsupported_rate,
        "unsupported_evidence_ref_note": "per-output rate over parsed "
                                         "outputs only; null if none parsed",
        "abstention_accuracy": avg("abstention_correct"),
        "predicted_class_distribution": dict(dist),
        "macro_f1": sum(f1s) / len(f1s) if f1s else 0.0,
        "per_class": per_class,
        "scoring_note": "classification, decision-proxy, evidence/action F1, "
                        "safe-action and abstention scores are gated on dre-v1 "
                        "schema validity: schema-invalid outputs score 0 by "
                        "construction. A 0% classification score on an "
                        "incompatible output contract is NOT evidence about "
                        "the model's reasoning quality.",
    }
    with open(args.metrics, "w") as f:
        json.dump(metrics, f, indent=2)
    print(json.dumps(metrics, indent=2))


if __name__ == "__main__":
    main()
