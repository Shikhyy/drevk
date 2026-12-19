import { useEffect, useMemo, useState } from 'react';
import { api, type JournalEvent, type JournalVerify, type RunSummary } from '../../lib/api';
import { Status } from '../../components/ui';

export function EvidenceLedger() {
  const [runs, setRuns] = useState<RunSummary[]>([]);
  const [runId, setRunId] = useState('');
  const [events, setEvents] = useState<JournalEvent[]>([]);
  const [verify, setVerify] = useState<JournalVerify | null>(null);
  const [q, setQ] = useState('');
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    api.rehearsals().then((r) => {
      setRuns(r.runs);
      if (r.runs.length && !runId) setRunId(r.runs[0].run_id);
    }).catch(() => {});
  }, []);

  useEffect(() => {
    if (!runId) return;
    setErr(null);
    api.rehearsalEvents(runId)
      .then((r) => { setEvents(r.events); setVerify(r.verify); })
      .catch((e) => { setErr(e.message); setEvents([]); setVerify(null); });
  }, [runId]);

  const filtered = useMemo(() => {
    if (!q) return events;
    const n = q.toLowerCase();
    return events.filter((e) =>
      e.event_id.toLowerCase().includes(n) ||
      e.event_type.toLowerCase().includes(n) ||
      e.source_component.toLowerCase().includes(n) ||
      JSON.stringify(e.payload).toLowerCase().includes(n));
  }, [events, q]);

  return (
    <div className="page">
      <header className="page__head">
        <p className="t-meta page__kicker">Hash-chained journal</p>
        <h1 className="t-h2 page__title">Evidence ledger</h1>
        <p className="page__sub">
          Every rehearsal event, sequenced and hash-chained. Verification detects
          tampering after the fact — it is not non-repudiation.
        </p>
      </header>

      <div className="graph-bar">
        <label className="setup__label" htmlFor="ledger-run">Run</label>
        <select id="ledger-run" className="setup__select" value={runId} onChange={(e) => setRunId(e.target.value)}>
          {runs.length === 0 && <option value="">No runs recorded</option>}
          {runs.map((r) => <option key={r.run_id} value={r.run_id}>{r.run_id} — {r.case_id}</option>)}
        </select>
        <input className="filters__q" type="search" placeholder="Filter events…" value={q} onChange={(e) => setQ(e.target.value)} aria-label="Filter events" />
        {verify && (
          <p className="t-mono graph-bar__stats">
            <Status kind={verify.valid ? 'pass' : 'fail'}>{verify.valid ? 'chain valid' : 'chain INVALID'}</Status>{' '}
            {verify.event_count} events · head {verify.head_hash.slice(0, 16)}…
            {verify.reason && ` · ${verify.reason}`}
          </p>
        )}
      </div>

      {err && <div className="notice notice--fail">{err}</div>}

      <div className="ledger">
        <table className="table">
          <thead>
            <tr><th>#</th><th>Event ID</th><th>Type</th><th>Component</th><th>Observed at</th><th>Payload</th><th>Integrity</th></tr>
          </thead>
          <tbody>
            {filtered.map((e) => (
              <tr key={e.event_id}>
                <td className="t-mono">{e.sequence_number}</td>
                <td className="t-mono">{e.event_id}</td>
                <td><span className="chip chip--static">{e.event_type}</span></td>
                <td className="t-mono">{e.source_component}</td>
                <td className="t-mono">{e.observed_at}</td>
                <td className="payload-cell">{JSON.stringify(e.payload).slice(0, 120)}</td>
                <td className="t-mono" title={`prev ${e.integrity.prev_hash}\nhash ${e.integrity.hash}`}>
                  {e.integrity.hash.slice(0, 10)}…
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {runId && filtered.length === 0 && <p className="ov__empty">No events match.</p>}
        {!runId && <p className="ov__empty">Select a run to inspect its evidence journal.</p>}
      </div>
    </div>
  );
}
