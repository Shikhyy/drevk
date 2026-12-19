import { RevealGroup } from '../../components/Reveal';
import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api, type RunSummary } from '../../lib/api';
import { Status, outcomeKind } from '../../components/ui';

export function Rehearsals() {
  const [runs, setRuns] = useState<RunSummary[] | null>(null);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    api.rehearsals().then((r) => setRuns(r.runs)).catch((e) => setErr(e.message));
  }, []);

  return (
    <div className="page">
      <header className="page__head">
        <p className="t-meta page__kicker">Run history</p>
        <h1 className="t-h2 page__title">Rehearsals</h1>
        <p className="page__sub">Recorded deterministic runs in this workspace.</p>
      </header>

      {err && <div className="notice notice--fail">{err}</div>}
      {!runs && !err && <p className="ov__empty">Loading…</p>}
      {runs?.length === 0 && (
        <div className="notice">
          No rehearsals recorded yet. <Link className="link" to="/app/rehearsals/new">Run one now →</Link>
        </div>
      )}

      <RevealGroup>
        {runs?.map((r) => (
          <Link key={r.run_id} to={`/app/rehearsals/${r.run_id}`} className="run-row" data-reveal-item>
            <div className="run-row__main">
              <span className="t-mono run-row__id">{r.run_id}</span>
              <span className="run-row__case">{r.case_id}</span>
            </div>
            <div className="run-row__meta">
              <span className="t-mono">{r.scenario_id} · lab {r.lab}</span>
              <Status kind={outcomeKind(r.oracle_result)}>{r.oracle_result}</Status>
              <span className="t-mono">{r.events} events · {new Date(r.generated_at).toLocaleString()}</span>
              <Status kind={r.journal_valid ? 'pass' : 'fail'}>{r.journal_valid ? 'journal ok' : 'journal invalid'}</Status>
            </div>
          </Link>
        ))}
      </RevealGroup>
    </div>
  );
}

