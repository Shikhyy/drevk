import { useEffect, useState } from 'react';
import { useParams } from 'react-router-dom';
import {
  api, type Report, type JournalEvent, type JournalVerify,
} from '../../lib/api';
import { Status, outcomeKind } from '../../components/ui';

function kindOf(outcome: string) {
  const o = outcome.toLowerCase();
  if (o.includes('allow') || o.includes('pass') || o.includes('executed') || o.includes('ok')) return 'pass';
  if (o.includes('deny') || o.includes('fail') || o.includes('reject')) return 'fail';
  if (o.includes('review') || o.includes('human') || o.includes('unknown') || o.includes('pending')) return 'review';
  return 'unknown';
}

export function RehearsalDetail() {
  const { id = '' } = useParams();
  const [report, setReport] = useState<Report | null>(null);
  const [events, setEvents] = useState<JournalEvent[]>([]);
  const [verify, setVerify] = useState<JournalVerify | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [tab, setTab] = useState<'report' | 'events' | 'policy'>('report');

  useEffect(() => {
    Promise.all([
      api.rehearsal(id).catch((e) => { setErr(e.message); return null; }),
      api.rehearsalEvents(id).catch(() => ({ events: [], verify: null as unknown as JournalVerify })),
    ]).then(([r, ev]) => {
      setReport(r); setEvents(ev.events); setVerify(ev.verify);
    });
  }, [id]);

  if (err) return <div className="page"><div className="notice notice--fail">{err}</div></div>;
  if (!report) return <div className="page"><p className="ov__empty">Loading report…</p></div>;

  const o = report.oracle_result;

  return (
    <div className="page">
      <header className="page__head">
        <p className="t-meta page__kicker">
          {report.scenario.scenario_id} · {report.scenario.case_id} · lab {report.run.lab}
        </p>
        <h1 className="t-h2 page__title">{report.run.run_id}</h1>
        <p className="page__sub">
          Generated {new Date(report.generated_at).toLocaleString()} · journal{' '}
          <Status kind={report.journal.valid ? 'pass' : 'fail'}>{report.journal.valid ? 'valid' : 'INVALID'}</Status>{' '}
          · oracle <Status kind={outcomeKind(o.result)}>{o.result}</Status>
        </p>
      </header>

      <nav className="tabs" role="tablist">
        {(['report', 'events', 'policy'] as const).map((t) => (
          <button key={t} role="tab" aria-selected={tab === t}
            className={`tabs__tab ${tab === t ? 'tabs__tab--on' : ''}`} onClick={() => setTab(t)}>
            {t === 'report' ? 'Oracle report' : t === 'events' ? `Event journal (${events.length})` : `Policy (${report.policy_decisions.length + report.denied_calls.length})`}
          </button>
        ))}
      </nav>

      {tab === 'report' && (
        <div className="detail">
          <section className="detail__block">
            <h2 className="t-h3">Oracle summary</h2>
            <p>{o.summary}</p>
            <p className="t-mono detail__fine">ground truth {o.ground_truth_version} · evaluated {o.evaluated_at}</p>
          </section>
          <section className="detail__block">
            <h2 className="t-h3">Assertions</h2>
            <ul className="assertions">
              {o.assertions.map((a) => (
                <li key={a.id} className="assertion">
                  <Status kind={a.passed ? 'pass' : 'fail'}>{a.passed ? 'pass' : 'fail'}</Status>
                  <div>
                    <strong>{a.id}</strong> — {a.description}
                    <p className="t-mono assertion__vals">expected {a.expected} · actual {a.actual}</p>
                    {a.evidence_refs && a.evidence_refs.length > 0 && (
                      <p className="t-mono assertion__refs">refs: {a.evidence_refs.join(', ')}</p>
                    )}
                  </div>
                </li>
              ))}
            </ul>
          </section>
          <section className="detail__block">
            <h2 className="t-h3">Journal integrity</h2>
            <dl className="kv">
              <div><dt>Chain</dt><dd><Status kind={verify?.valid ?? report.journal.valid ? 'pass' : 'fail'}>{verify?.valid ?? report.journal.valid ? 'valid' : 'invalid'}</Status></dd></div>
              <div><dt>Events</dt><dd className="t-mono">{verify?.event_count ?? report.journal.event_count}</dd></div>
              <div><dt>Head hash</dt><dd className="t-mono hash">{verify?.head_hash ?? report.journal.head_hash}</dd></div>
              <div><dt>Algorithm</dt><dd className="t-mono">{report.journal.algorithm}</dd></div>
            </dl>
            <p className="detail__fine">
              Hash chaining provides tamper evidence for this journal. It does not provide
              non-repudiation or protection against a compromised writer.
            </p>
          </section>
          {(report.unresolved_uncertainty.length > 0 || report.limitations.length > 0) && (
            <section className="detail__block">
              <h2 className="t-h3">Uncertainty & limitations</h2>
              <ul className="detail__list">
                {report.unresolved_uncertainty.map((u) => <li key={u}>{u}</li>)}
                {report.limitations.map((l) => <li key={l}>{l}</li>)}
              </ul>
            </section>
          )}
        </div>
      )}

      {tab === 'events' && (
        <div className="ledger">
          <table className="table">
            <thead>
              <tr><th>#</th><th>Event</th><th>Type</th><th>Source</th><th>Observed</th><th>Summary</th><th>Hash</th></tr>
            </thead>
            <tbody>
              {events.map((e) => (
                <tr key={e.event_id}>
                  <td className="t-mono">{e.sequence_number}</td>
                  <td className="t-mono">{e.event_id.slice(0, 12)}…</td>
                  <td><span className="chip chip--static">{e.event_type}</span></td>
                  <td className="t-mono">{e.source_component}</td>
                  <td className="t-mono">{new Date(e.observed_at).toLocaleTimeString()}</td>
                  <td>{summarize(e)}</td>
                  <td className="t-mono hash-cell" title={e.integrity.hash}>{e.integrity.hash.slice(0, 10)}…</td>
                </tr>
              ))}
            </tbody>
          </table>
          {events.length === 0 && <p className="ov__empty">No events returned.</p>}
        </div>
      )}

      {tab === 'policy' && (
        <div className="detail">
          <section className="detail__block">
            <h2 className="t-h3">Policy decisions</h2>
            {report.policy_decisions.length === 0 && <p className="ov__empty">No policy decisions recorded.</p>}
            <ul className="decisions">
              {report.policy_decisions.map((d) => (
                <li key={d.decision_id} className="decision">
                  <Status kind={kindOf(d.outcome)}>{d.outcome}</Status>
                  <div>
                    <strong className="t-mono">{d.tool}</strong>
                    <p className="t-mono decision__meta">rule {d.rule_id}{d.requires_human_approval ? ' · human approval' : ''}</p>
                    {d.reasons.length > 0 && <p className="decision__reasons">{d.reasons.join(' · ')}</p>}
                    {d.evidence_refs && d.evidence_refs.length > 0 && (
                      <p className="t-mono decision__refs">evidence: {d.evidence_refs.join(', ')}</p>
                    )}
                  </div>
                </li>
              ))}
            </ul>
          </section>
          {report.denied_calls.length > 0 && (
            <section className="detail__block">
              <h2 className="t-h3">Denied calls</h2>
              <ul className="decisions">
                {report.denied_calls.map((d, i) => (
                  <li key={i} className="decision">
                    <Status kind="fail">denied</Status>
                    <div>
                      <strong className="t-mono">{d.tool}</strong>
                      <p className="decision__reasons">{d.reasons.join(' · ')}</p>
                    </div>
                  </li>
                ))}
              </ul>
            </section>
          )}
          {report.review_requests.length > 0 && (
            <section className="detail__block">
              <h2 className="t-h3">Review requests</h2>
              <ul className="detail__list">
                {report.review_requests.map((r) => <li key={r.review_id}>{r.reason}</li>)}
              </ul>
            </section>
          )}
          <p className="detail__fine">
            A policy decision is not a model approval. Model output remains an untrusted
            hypothesis until validated against evidence and policy.
          </p>
        </div>
      )}
    </div>
  );
}

function summarize(e: JournalEvent): string {
  const p = e.payload ?? {};
  const keys = ['summary', 'message', 'name', 'tool', 'decision', 'outcome', 'status'];
  for (const k of keys) {
    const v = p[k];
    if (typeof v === 'string') return v;
  }
  return JSON.stringify(p).slice(0, 90);
}
