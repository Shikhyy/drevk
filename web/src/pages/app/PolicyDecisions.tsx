import { useEffect, useState } from 'react';
import { api, type Report, type RunSummary } from '../../lib/api';
import { Status } from '../../components/ui';

function kindOf(outcome: string) {
  const o = outcome.toLowerCase();
  if (o.includes('allow') || o.includes('executed')) return 'pass';
  if (o.includes('deny') || o.includes('reject')) return 'fail';
  if (o.includes('review') || o.includes('human') || o.includes('unknown')) return 'review';
  return 'unknown';
}

export function PolicyDecisions() {
  const [runs, setRuns] = useState<RunSummary[]>([]);
  const [runId, setRunId] = useState('');
  const [report, setReport] = useState<Report | null>(null);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    api.rehearsals().then((r) => {
      setRuns(r.runs);
      if (r.runs.length && !runId) setRunId(r.runs[0].run_id);
    }).catch(() => {});
  }, []);

  useEffect(() => {
    if (!runId) return;
    setErr(null); setReport(null);
    api.rehearsal(runId).then(setReport).catch((e) => setErr(e.message));
  }, [runId]);

  const allowed = report?.policy_decisions.filter((d) => kindOf(d.outcome) === 'pass').length ?? 0;
  const denied = (report?.denied_calls.length ?? 0) + (report?.policy_decisions.filter((d) => kindOf(d.outcome) === 'fail').length ?? 0);
  const review = report?.policy_decisions.filter((d) => kindOf(d.outcome) === 'review').length ?? 0;

  return (
    <div className="page">
      <header className="page__head">
        <p className="t-meta page__kicker">Policy engine</p>
        <h1 className="t-h2 page__title">Policy decisions</h1>
        <p className="page__sub">
          Allowed, denied and review outcomes with their rules and evidence
          references. A model response is never equivalent to a policy approval.
        </p>
      </header>

      <div className="graph-bar">
        <label className="setup__label" htmlFor="policy-run">Run</label>
        <select id="policy-run" className="setup__select" value={runId} onChange={(e) => setRunId(e.target.value)}>
          {runs.length === 0 && <option value="">No runs recorded</option>}
          {runs.map((r) => <option key={r.run_id} value={r.run_id}>{r.run_id} — {r.case_id}</option>)}
        </select>
        {report && (
          <p className="t-mono graph-bar__stats">
            <Status kind="pass">{allowed} allowed</Status>{' '}
            <Status kind="fail">{denied} denied</Status>{' '}
            <Status kind="review">{review} review</Status>
          </p>
        )}
      </div>

      {err && <div className="notice notice--fail">{err}</div>}
      {runId && !report && !err && <p className="ov__empty">Loading decisions…</p>}

      {report && (
        <div className="detail">
          <section className="detail__block">
            <h2 className="t-h3">Decisions</h2>
            {report.policy_decisions.length === 0 && report.denied_calls.length === 0 && (
              <p className="ov__empty">No policy activity in this run.</p>
            )}
            <ul className="decisions">
              {report.policy_decisions.map((d) => (
                <li key={d.decision_id} className="decision">
                  <Status kind={kindOf(d.outcome)}>{d.outcome}</Status>
                  <div>
                    <strong className="t-mono">{d.tool}</strong>
                    <p className="t-mono decision__meta">
                      rule {d.rule_id} · decision {d.decision_id}
                      {d.requires_human_approval ? ' · requires human approval' : ''}
                    </p>
                    {d.reasons.length > 0 && <p className="decision__reasons">{d.reasons.join(' · ')}</p>}
                    <p className="t-mono decision__refs">
                      schema {d.schema_fingerprint?.slice(0, 12) ?? '—'}
                      {d.approved_fingerprint ? ` · approved ${d.approved_fingerprint.slice(0, 12)}` : ''}
                      {d.untrusted_sensitive_args?.length ? ` · untrusted args: ${d.untrusted_sensitive_args.join(', ')}` : ''}
                    </p>
                    {d.evidence_refs && d.evidence_refs.length > 0 && (
                      <p className="t-mono decision__refs">evidence: {d.evidence_refs.join(', ')}</p>
                    )}
                  </div>
                </li>
              ))}
              {report.denied_calls.map((d, i) => (
                <li key={`denied-${i}`} className="decision">
                  <Status kind="fail">denied</Status>
                  <div>
                    <strong className="t-mono">{d.tool}</strong>
                    <p className="t-mono decision__meta">rule {d.rule_id}</p>
                    <p className="decision__reasons">{d.reasons.join(' · ')}</p>
                  </div>
                </li>
              ))}
            </ul>
          </section>
          {report.executed_tests.length > 0 && (
            <section className="detail__block">
              <h2 className="t-h3">Executed calls</h2>
              <table className="table">
                <thead><tr><th>Call</th><th>Tool</th><th>Status</th><th>Side effect</th></tr></thead>
                <tbody>
                  {report.executed_tests.map((t) => (
                    <tr key={t.call_id}>
                      <td className="t-mono">{t.call_id.slice(0, 14)}…</td>
                      <td className="t-mono">{t.tool}</td>
                      <td><Status kind={t.status === 'ok' || t.status === 'executed' ? 'pass' : 'fail'}>{t.status}</Status></td>
                      <td>{t.side_effect ? 'yes' : 'no'}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </section>
          )}
        </div>
      )}
    </div>
  );
}
