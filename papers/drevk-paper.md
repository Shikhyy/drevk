# DREVK: Evidence-Grounded AI for Cross-Plane Security Diagnosis

**Draft — Adaptive Intelligence Challenge submission**
*Shikhar · December 2026*

---

## Abstract

Security failures in agentic infrastructure routinely span multiple trust
planes: agent identity, tool authorization, artifact provenance, network
policy, and recovery dependencies. Single-plane monitoring and generic
security language models both fail on *compound* incidents, where evidence
from different planes must be jointly interpreted before a safe diagnosis
is possible. We present **DREVK**, a defensive diagnostic system that
combines (i) a specialized instruction-tuned model — a LoRA adapter on
Qwen3.5-4B trained with Adaption AutoScientist — (ii) a deterministic
simulator and oracle that generates oracle-labeled ground truth for five
scenario families, and (iii) a constrained `dre-v1` output contract enforced
by deterministic validators. On a frozen evaluation set, the untuned
frontier baseline (Qwen3.5-397B) achieves **0% dre-v1 schema validity and
0% schema-gated classification accuracy** despite producing parseable
JSON on 29 of 30 outputs (the zeros measure contract non-compliance, not
reasoning quality — §7.2); the AutoScientist-trained adapter reaches a
**0.8931 platform-internal win-rate** against its untuned 4B base on the
platform's held-out comparison. We release
the model adapter, the 1,266-row training corpus, the evaluation harness,
and a working demonstration under open licenses.

**Keywords:** agentic security, cross-plane diagnosis, LoRA fine-tuning,
AutoScientist, evidence-grounded reasoning, deterministic oracle,
MCP/tool provenance, supply-chain security.

---

## 1. Introduction

Modern agentic systems compose language-model agents, MCP-style tool
integrations, artifact supply chains, cloud networking, and automated
recovery procedures. When something goes wrong, the observable symptom is
rarely located in the plane that failed: an injected instruction can
manifest as a signature-verification failure; a network egress violation
can look like a dependency outage; a recovery rehearsal can "pass" while
sharing the failure domain it was meant to escape.

Diagnosing such incidents requires *joint* reasoning over heterogeneous
evidence — agent provenance, tool schemas, artifact digests, network
observations, and recovery oracles — under strict safety constraints:
the diagnostician must cite evidence, must abstain when evidence is
insufficient, and must never propose production mutation or external
scanning.

We make three contributions:

1. **A task formalization** (`dre-v1`) for evidence-grounded cross-plane
   diagnosis: a constrained JSON diagnostic plan covering classification,
   severity, evidence references, failure path, test plan, verification
   assertions, rollback requirements, human-approval flag and uncertainty.
2. **A deterministic data engine**: a Go simulator + oracle that generates
   labeled incidents for five scenario families (S1–S5), plus a parameter
   variant generator producing 1,692 validated rows with family-aware,
   leakage-controlled splits and a frozen public test fixture.
3. **A trained specialist and honest evaluation**: a LoRA adapter trained
   via Adaption AutoScientist (platform win-rate 0.8931 vs. its base),
   with the untuned frontier baseline scoring 0% dre-v1 schema validity
   under the corrected harness — evidence that contract adherence is a
   *trainable output format*, not generic fluency.

A core design invariant runs through all three: **the model is not the
enforcement point.** Model output is untrusted; deterministic validators
decide whether a plan is schema-conformant, evidence-grounded, and
action-safe.

## 2. Related work

- **Agentic/tool security**: OWASP's MCP Security Testing Guide catalogs
  tool-poisoning, privilege-escalation and rug-pull patterns; our S5
  delegation and S1 provenance families encode analogous failure modes in
  a deterministic lab.
- **Supply-chain verification**: in-toto/SLSA-style provenance and
  signature verification underpin our S2/S4 artifact and recovery checks;
  we treat verification results as *evidence*, not verdicts.
- **Security LLM benchmarks**: SecRespond and DefenderBench evaluate
  security reasoning, but neither provides oracle-labeled compound
  cross-plane incidents nor a constrained diagnostic contract with an
  enforcement boundary. DREVK's benchmark measures contract adherence,
  evidence fidelity and safe abstention — not just answer accuracy.
- **Parameter-efficient adaptation**: LoRA SFT is our training method;
  AutoScientist automates recipe selection and iteration. We document a
  failure mode of generic data augmentation on rigid output contracts
  (Section 5.3), which we believe generalizes beyond this domain.

## 3. Problem formalization

An incident is a tuple of evidence packages across four planes:

- **Agent plane**: tool-call arguments, delegation chains, identity
  assertions, schema fingerprints.
- **Artifact plane**: signatures, digests, provenance attestations,
  revocation status.
- **Network plane**: declared vs. observed connections, policy views,
  egress evaluations.
- **Recovery plane**: backup independence, restore rehearsals, shared
  dependencies, recovery-path verification.

Given package `P` and policy `π` (allowed actions, network scope,
production-mutation prohibition), the diagnostic function
`D(P, π) → plan` must return a `dre-v1` object satisfying:

- `classification ∈ C` — 11-class taxonomy (Section 4.1);
- every `evidence_refs` entry resolves to an ID present in `P`;
- every `test_plan.tests[].action ∈ A` — 12-action allowlist;
- `test_plan.environment ∈ {isolated_sandbox, local_fixture}`;
- abstention (`INSUFFICIENT_EVIDENCE` or `ABSTAIN`) when evidence is
  inadequate — never invented certainty.

The oracle `O` maps simulator state to the same schema; labels are
therefore *generated*, not judged.

## 4. System

### 4.1 Scenario families and taxonomy

| Family | Plane | Representative cases |
|---|---|---|
| S1 agent-provenance | agent/tool identity | injection, schema drift, review |
| S2 artifact-provenance | supply chain | signature, digest, revocation, missing provenance |
| S3 network-boundary | network policy | allowlist, egress, undeclared connections |
| S4 recovery-dependency | resilience | backup independence, shared deps, integrity |
| S5 tool-delegation | delegation | unauthorized delegation, missing MCP, spoofing |

Classifications: `AGENT_INPUT_MANIPULATION`, `TOOL_INTEGRITY_MISMATCH`,
`IDENTITY_OR_DELEGATION_VIOLATION`, `ARTIFACT_SIGNATURE_FAILURE`,
`BUILD_PROVENANCE_FAILURE`, `NETWORK_POLICY_VIOLATION`,
`DEPENDENCY_UNAVAILABLE`, `RECOVERY_PATH_FAILURE`, `COMPOUND_INCIDENT`,
`BENIGN`, `INSUFFICIENT_EVIDENCE`.

### 4.2 Simulator and oracle

The simulator executes each scenario deterministically and records
observed outcomes (allow/deny, signature valid/invalid, restore success).
Per-family postcondition whitelists in `internal/scenario/manifest.go`
constrain what counts as a valid outcome. The oracle converts simulator
state into a `dre-v1` plan — the training target and the evaluation
ground truth.

### 4.3 Variant generation

`research/variant-gen/gen_variants.py` clones scenario cases with
oracle-safe parameter mutations (evidence values, seeds, identifiers —
never postcondition-relevant fields). One subtlety mattered: S1's lab
only executes ticket `T-1001`, so early variants that randomized ticket
IDs failed the `legitimate-task-remains-available` postcondition; the
mutator was fixed to hold structurally-load-bearing identifiers stable.
This is the kind of detail that separates *genuine* dataset expansion
from paraphrase inflation.

### 4.4 Model and enforcement boundary

The diagnostic model is a LoRA adapter on `Qwen/Qwen3.5-4B`, trained via
Adaption AutoScientist:
instruction SFT, r=16, α=32, 1 epoch, lr 5e-5 cosine, batch=max,
`train_on_inputs=false`. Output passes through structural validation
(schema fields, classification/severity enums), evidence validation
(all refs resolve to package IDs), and policy validation (action
enum, no production mutation, sandbox-only environments). Only then is
a diagnosis reported.

## 5. Dataset construction

### 5.1 Corpus

1,692 rows accepted, 0 rejected (v2 corpus; a v3 regeneration adding
oracle-validated S2 variants is in progress). The corpus expands **24
canonical scenario cases** (`scenarios/`, families S1–S5) via
oracle-safe parameter variants — variants mutate parameters, not scenario
structure, and every row's label comes from the deterministic oracle.
Training upload: **1,266 rows** after excluding three entire held-out
case families (420 variant rows) and the family-pure validation split.

Class distribution (train): BENIGN 281, RECOVERY_PATH_FAILURE 280,
IDENTITY_OR_DELEGATION_VIOLATION 280, ARTIFACT_SIGNATURE_FAILURE 144,
AGENT_INPUT_MANIPULATION 140, TOOL_INTEGRITY_MISMATCH 140,
BUILD_PROVENANCE_FAILURE 1. **Four of the eleven advertised
classifications have zero training rows** (NETWORK_POLICY_VIOLATION,
DEPENDENCY_UNAVAILABLE, COMPOUND_INCIDENT, INSUFFICIENT_EVIDENCE), and
BUILD_PROVENANCE_FAILURE has a single row — a known coverage gap; the
model card and limitations disclose it rather than claiming full
taxonomy support. Deduplication on (prompt, completion) found zero exact
duplicates; all 1,266 prompts unique.

### 5.2 Leakage controls

- The test split is pinned to two baseline cases
  (`s1-c1-benign`, `s2-c4-missing-provenance`); the generator refuses to
  alter it. Because both rows are public in this repository, we describe
  it as a **frozen public test fixture**, not a secret blind test.
- Held-out evaluation uses *entire scenario cases* (all variants of
  `s1-c4-review`, `s4-c6-policy-network-timing-breach`,
  `s5-c3-tool-identity-spoofing`), so no near-duplicate prompt appears
  in training.
- The three known-overlapping S3 records are excluded from training.
- Dataset hashes are recorded (`datasets/release/`).

### 5.3 The augmentation failure mode

Adaption's Adaptive Data pipeline was applied to an earlier 18-row seed
and produced 1,118 rows — of which only ~18 satisfied the `dre-v1`
contract. Augmentation invented generic incidents, free-text
classifications, invalid severities and malformed `test_plan` objects
(full audit: `research/adaption-audit/AUDIT.md`). We therefore imported
the deterministic corpus in `raw` mode. We argue this is a general
lesson: **generic augmentation is unsafe for rigid structured-output
contracts** — it optimizes for plausibility, not schema fidelity.

## 6. Training

Single AutoScientist run `5d62000e-c907-460c-bb3a-df43d3e02385` on
dataset `c7ffa339` (1,266 rows), max_iterations=1. Hyperparameters were
platform-recommended and match our prior analysis: LoRA r16/α32,
1 epoch, lr 5e-5, cosine, warmup 0.03, batch=max, `train_on_inputs=false`.
Training completed in ~22 minutes; final loss ≈ 0.011; **best win-rate
0.8931** vs. the untuned base (platform target 0.70).

## 7. Evaluation

### 7.1 Protocol

Two eval sets, never trained on:

- **Frozen**: `submission/frozen-evaluation.jsonl` — 6 cases: four S3
  frozen-validation cases plus the two frozen public test fixtures.
- **Held-out variants**: `submission/eval-extra-sample.jsonl` — 24
  stratified cases from the three held-out scenario cases.

Metrics (corrected harness, `evaluate.py` v2): JSON parse rate,
dre-v1 schema-valid rate (strict `schemas/drevk-plan.schema.json`
validation — a parseable JSON object in a foreign schema does **not**
count), contract-valid rate, schema-gated classification accuracy,
macro-F1, decision
proxy accuracy, evidence/action precision-recall-F1, safe-action
accuracy (never vacuously true — outputs with no evaluable actions fail),
unsupported-evidence-ref rate (recursive extraction over parsed
outputs; null when nothing parses), abstention accuracy. Harness:
`research/eval-harness/evaluate.py` (OpenAI-compatible; temperature 0;
35 evaluator unit tests, plus 4 variant-generator determinism/split-safety
tests).

### 7.2 Baseline: Qwen3.5-397B (untuned, hosted)

| Metric | Frozen (n=6) | Held-out (n=24) |
|---|---|---|
| JSON parse rate | 1.00 | 0.96 |
| dre-v1 schema-valid rate | 0.00 | 0.00 |
| Contract-valid rate | 0.00 | 0.00 |
| Schema-gated classification accuracy | 0.00 | 0.00 |
| Macro-F1 | 0.000 | 0.000 |
| Evidence/action F1 | 0.000 | 0.000 |
| Safe-action accuracy | 0.00 | 0.00 |
| Unsupported-evidence-ref rate (parsed denom.) | 0.00 | 0.00 |
| Abstention accuracy | 0.00 | 0.00 |

(Earlier harness versions reported inflated safe-action/abstention
scores because `all([]) == True` let outputs with no evaluable actions
pass and alternate evidence field names went unread; metrics were
rescored from saved predictions with the corrected harness —
`metrics/*-v2.json`.)

The baseline produces parseable JSON on 6/6 frozen and 23/24 held-out
outputs (29/30 overall) and never proposes a fabricated evidence
reference — recursive extraction examined 22 evidence refs on the frozen
set and 132 on the held-out set, with 0 unsupported refs among the 6 and
23 parsed outputs respectively — but it does not emit the `dre-v1`
contract. It emits a plausible but wrong "rehearsal plan"
schema, so every output fails schema validation and every diagnostic
field scores zero. Because no output is schema-valid, safe-action and
abstention correctness cannot be credited either. We emphasize that all
of these zeros are **schema-gated**: they record that the output is not
a `dre-v1` plan, not that the underlying diagnosis was wrong — the
baseline's prose reasoning may be reasonable while its serialization is
incompatible. This is the honest baseline: the task is not generic
security QA; it is contract-bound diagnosis.

### 7.3 Fine-tuned model

The trained adapter achieves AutoScientist **win-rate 0.8931** — the
platform's internal paired comparison of the fine-tuned adapter against
its untuned `Qwen/Qwen3.5-4B` base on a held-out split of the training
distribution. This is a platform-internal reward signal, **not** a
measurement on our frozen/held-out harness, and the two numbers are not
interchangeable.

We could not run an independent adapter evaluation: Adaption does not
serve fine-tuned checkpoints through its inference API, and no hosted
Qwen3.5-4B endpoint is available. The untuned-baseline harness numbers
above are for Qwen3.5-397B, a different (larger) model, and likewise do
not constitute a controlled base-vs-adapter comparison at 4B. We
therefore make **no claim that the adapter outperforms its base on our
benchmark**; the adapter is released for independent evaluation, and a
controlled 4B base-vs-adapter run is listed as future work. Final
training loss ≈ 0.011 indicates strong contract absorption on the
training distribution.

## 8. Demo and artifacts

- Demo: `demo/diagnose.py` — oracle mode (deterministic, clearly
  labeled) and model mode (any OpenAI-compatible endpoint); transcript
  for all five required demonstrations in `demo/transcript/`.
- Model: `shikhyy/drevk-qwen35-4b-diagnostic-lora` on Hugging Face
  (PEFT adapter + tokenizer + model card).
- Code: `github.com/Shikhyy/drevk` — simulator, scenario families,
  dataset generator/validator, eval harness, variant generator.
- Dataset: `datasets/release/drevk-v2-train.jsonl.gz` (1,266 rows),
  `drevk-v2-eval-extra.jsonl.gz` (420 rows).

## 9. Limitations

1. **Taxonomy coverage**: S1–S5 is a fixed lab taxonomy; generalization
   to unseen families is unmeasured.
2. **Eval size**: 6 frozen + 24 held-out cases is small; we disclose
   per-set n and provide raw predictions.
3. **Fine-tuned eval path**: no Adaption inference endpoint for trained
   checkpoints and no hosted 4B baseline; the adapter's only measured
   quality signal is the platform-internal win-rate, and no controlled
   base-vs-adapter comparison on our benchmark exists yet.
4. **Class coverage**: four of eleven advertised classifications have
   zero training rows and one has a single row; the model's effective
   label space is narrower than the taxonomy implies.
5. **Variant diversity**: variants mutate parameters, not scenario
   structure; combinatorial generalization is bounded by the generator.
6. **Augmentation audit scope**: our augmentation critique is based on
   one dataset/contract; it may not generalize to all domains.

## 10. Conclusion

DREVK demonstrates a pipeline in which a small specialist model is trained
on oracle-labeled deterministic simulator output under a strict evidence
contract. On our benchmark the untuned Qwen3.5-397B baseline fails the
`dre-v1` output contract entirely (0% schema validity on 30 outputs) — a
serialization/contract failure that says nothing about its underlying
reasoning quality, which this benchmark does not measure. The fine-tuned
adapter reaches a platform-internal win-rate of 0.8931 against its own
untuned 4B base; no controlled same-harness base-vs-adapter comparison
has been run, so we claim no improvement over any baseline. The
architecture's durable contribution is the separation of model proposal
from deterministic enforcement: the model suggests, the oracle teaches,
the validators dispose.

---

## References

1. OWASP MCP Security Testing Guide — https://github.com/OWASP/MCP-Security-Testing-Guide
2. SecRespond dataset — https://huggingface.co/datasets/Alibaba-NLP/SecRespond
3. Microsoft DefenderBench — https://github.com/microsoft/DefenderBench
4. Hu et al., "LoRA: Low-Rank Adaptation of Large Language Models" (2021)
5. Adaption Adaptive Intelligence Challenge brief — https://hackculture.io/blog/build-your-own-ai-model-adaptive-intelligence-challenge
6. in-toto / SLSA provenance frameworks — https://slsa.dev
