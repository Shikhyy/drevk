// Typed client for the local DREVK REST API (served by `drevk serve`).

export interface Health {
  status: string;
  version: string;
  commit: string;
  lab: string;
  workspace: string;
}

export interface ScenarioFamily {
  scenario_id: string;
  version: string;
  description: string;
  environment_profile: string;
  injected_condition: string;
  expected_decision: string;
  expected_postconditions: string[];
  human_approval_required: boolean;
  ground_truth_version: string;
  targets: string[];
}

export interface ScenarioCase extends ScenarioFamily {
  case_id: string;
  expected_classification?: string;
  seed?: number;
  tags?: string[];
}

export interface ScenariosResponse {
  families: ScenarioFamily[];
  cases: ScenarioCase[];
}

export interface OracleAssertion {
  id: string;
  description: string;
  expected: string;
  actual: string;
  passed: boolean;
  evidence_refs?: string[];
}

export interface Report {
  schema_version: string;
  generated_at: string;
  run: { run_id: string; lab: string; seed: number; journal_path: string };
  scenario: {
    scenario_id: string; case_id: string; version: string; description: string;
    injected_condition: string; expected_decision: string;
    expected_classification?: string; ground_truth_version: string; targets: string[];
  };
  evidence: Array<{ evidence_id: string; kind: string; source_ref: string; trust_level: string; content_sha256: string; collector_version: string; event_id: string }>;
  proposals: Array<{ proposal_id: string; tool: string; rationale?: string; argument_digest: string; argument_sources: Record<string, Record<string, unknown>>; schema_fingerprint: string; event_id: string }>;
  policy_decisions: Array<{ decision_id: string; tool: string; outcome: string; rule_id: string; reasons: string[]; schema_fingerprint?: string; approved_fingerprint?: string; untrusted_sensitive_args?: string[]; requires_human_approval: boolean; evidence_refs?: string[]; event_id: string }>;
  executed_tests: Array<{ call_id: string; proposal_id: string; tool: string; status: string; side_effect: boolean; output?: Record<string, unknown>; event_id: string }>;
  denied_calls: Array<{ proposal_id: string; tool: string; outcome: string; rule_id: string; reasons: string[]; event_id: string }>;
  review_requests: Array<{ review_id: string; reason: string; task_id?: string; event_id: string }>;
  observed_timeline: Array<{ sequence: number; event_id: string; event_type: string; source_component: string; observed_at: string; summary: string }>;
  oracle_result: {
    scenario_id: string; case_id: string; result: string; ground_truth_version: string;
    assertions: OracleAssertion[]; summary: string; evaluated_at: string;
  };
  journal: { valid: boolean; event_count: number; head_hash: string; algorithm: string };
  model_assessment: unknown;
  model_hypotheses: string[];
  unresolved_uncertainty: string[];
  limitations: string[];
}

export interface JournalEvent {
  event_id: string;
  scenario_id: string;
  run_id: string;
  trace_id: string;
  event_type: string;
  source_component: string;
  observed_at: string;
  sequence_number: number;
  payload: Record<string, unknown>;
  integrity: { algorithm: string; prev_hash: string; hash: string };
}

export interface JournalVerify {
  valid: boolean;
  event_count: number;
  head_hash: string;
  first_invalid_sequence?: number;
  reason?: string;
}

export interface RunSummary {
  run_id: string;
  case_id: string;
  scenario_id: string;
  lab: string;
  oracle_result: string;
  events: number;
  journal_valid: boolean;
  generated_at: string;
  dir: string;
}

export interface GraphNode {
  id: string; type: string; name: string; status: string;
  attributes?: Record<string, unknown>; evidence_refs?: string[]; source_refs?: string[];
}
export interface GraphEdge {
  edge_id: string; source_node: string; target_node: string;
  relationship: string; status: string; evidence_refs?: string[];
  collector?: string; confidence?: string; inferred?: boolean;
}
export interface Graph {
  schema_version: string;
  nodes: GraphNode[];
  edges: GraphEdge[];
  sources?: Array<{ source_ref: string; kind: string; sha256: string; collector: string }>;
  warnings?: string[];
}

// API paths are prefixed with the Vite base so the same bundle works at "/"
// (drevk serve / dev server) and "/drevk/" (GitHub Pages project site, where
// the API simply does not exist and the UI reports the engine as offline).
const API_BASE = import.meta.env.BASE_URL.replace(/\/$/, '');

async function req<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${API_BASE}${path}`, {
    headers: { 'content-type': 'application/json' },
    ...init,
  });
  if (!res.ok) {
    let detail = res.statusText;
    try { const j = await res.json(); if (j?.error) detail = j.error; } catch { /* ignore */ }
    throw new ApiError(res.status, detail);
  }
  return res.json() as Promise<T>;
}

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) { super(message); this.status = status; }
}

// Go emits null for empty slices; normalize report arrays to [] so views can
// safely call .length/.map without guards everywhere.
function normArray<T>(v: T[] | null | undefined): T[] {
  return Array.isArray(v) ? v : [];
}

export function normalizeReport(r: Report): Report {
  return {
    ...r,
    evidence: normArray(r.evidence),
    proposals: normArray(r.proposals),
    policy_decisions: normArray(r.policy_decisions),
    executed_tests: normArray(r.executed_tests),
    denied_calls: normArray(r.denied_calls),
    review_requests: normArray(r.review_requests),
    observed_timeline: normArray(r.observed_timeline),
    model_hypotheses: normArray(r.model_hypotheses),
    unresolved_uncertainty: normArray(r.unresolved_uncertainty),
    limitations: normArray(r.limitations),
    oracle_result: r.oracle_result
      ? { ...r.oracle_result, assertions: normArray(r.oracle_result.assertions) }
      : r.oracle_result,
    scenario: r.scenario
      ? { ...r.scenario, targets: normArray(r.scenario.targets) }
      : r.scenario,
  };
}

function normCase<T extends { targets?: string[] | null; expected_postconditions?: string[] | null; tags?: string[] | null }>(c: T): T {
  return {
    ...c,
    targets: normArray(c.targets),
    expected_postconditions: normArray(c.expected_postconditions),
    tags: normArray(c.tags),
  };
}

function normScenarios(r: ScenariosResponse): ScenariosResponse {
  return {
    families: normArray(r.families).map((f) => normCase(f)),
    cases: normArray(r.cases).map((c) => normCase(c)),
  };
}

export const api = {
  health: () => req<Health>('/api/v1/health'),
  version: () => req<{ name: string; version: string; commit: string; date: string }>('/api/v1/version'),
  scenarios: async () => normScenarios(await req<ScenariosResponse>('/api/v1/scenarios')),
  scenario: async (id: string) => {
    const r = await req<{ family: ScenarioFamily; cases: ScenarioCase[] }>(`/api/v1/scenarios/${encodeURIComponent(id)}`);
    return { family: normCase(r.family), cases: normArray(r.cases).map((c) => normCase(c)) };
  },
  rehearsals: () => req<{ runs: RunSummary[] }>('/api/v1/rehearsals'),
  rehearsal: async (id: string) => normalizeReport(await req<Report>(`/api/v1/rehearsals/${encodeURIComponent(id)}`)),
  rehearsalEvents: (id: string) => req<{ events: JournalEvent[]; verify: JournalVerify }>(`/api/v1/rehearsals/${encodeURIComponent(id)}/events`),
  rehearsalGraph: (id: string) => req<Graph>(`/api/v1/rehearsals/${encodeURIComponent(id)}/graph`),
  createRehearsal: (body: { scenario_id?: string; case_id?: string; run_id?: string }) =>
    req<RunSummary>('/api/v1/rehearsals', { method: 'POST', body: JSON.stringify(body) }),
  verifyEvidence: (runId: string) =>
    req<JournalVerify>(`/api/v1/evidence/verify?run_id=${encodeURIComponent(runId)}`, { method: 'POST' }),
};
