import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api, type Health, type RunSummary, type ScenariosResponse } from '../../lib/api';
import { outcomeKind, Status } from '../../components/ui';
import { Reveal } from '../../components/Reveal';

export function Overview() {
  const [health, setHealth] = useState<Health | null>(null);
  const [scen, setScen] = useState<ScenariosResponse | null>(null);
  const [runs, setRuns] = useState<RunSummary[]>([]);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    Promise.all([
      api.health().catch((e) => { setErr(e.message); return null; }),
      api.scenarios().catch(() => null),
      api.rehearsals().catch(() => ({ runs: [] })),
    ]).then(([h, s, r]) => { setHealth(h); setScen(s); setRuns(r.runs.slice(0, 6)); });
  }, []);

  const offline = !health;
  const families = scen?.families ?? [];
  const cases = scen?.cases ?? [];

  return (
    <div className="page">
      <header className="page__head">
        <p className="t-meta page__kicker">Workspace</p>
        <h1 className="t-h2 page__title">Overview</h1>
        <p className="page__sub">
          Local runtime status, scenario inventory and recent rehearsal history —
          every value read from the DREVK engine.
        </p>
      </header>

      {offline && (
        <div className="notice notice--fail">
          <strong>Engine unreachable.</strong> {err ?? 'The local API did not respond.'}{' '}
          Run <code>drevk serve</code> (binds 127.0.0.1 only) or use the Vite dev proxy.
        </div>
      )}

      <section className="ov__grid">
        <Reveal className="ov__card ov__card--wide">
          <p className="t-meta ov__label">Runtime</p>
          {health ? (
            <dl className="kv">
              <div><dt>Status</dt><dd><Status kind="pass">{health.status}</Status></dd></div>
              <div><dt>Version</dt><dd className="t-mono">{health.version}</dd></div>
              <div><dt>Commit</dt><dd className="t-mono">{health.commit}</dd></div>
              <div><dt>Lab</dt><dd className="t-mono">{health.lab}</dd></div>
              <div><dt>Workspace</dt><dd className="t-mono">{health.workspace}</dd></div>
            </dl>
          ) : <p className="ov__empty">No response from /api/v1/health.</p>}
        </Reveal>

        <Reveal className="ov__card" delay={0.06}>
          <p className="t-meta ov__label">Scenario families</p>
          <p className="ov__big">{families.length || '—'}</p>
          <p className="ov__small">{cases.length} executable cases across S1–S5 planes</p>
          <Link className="link" to="/app/scenarios">Browse scenarios →</Link>
        </Reveal>

        <Reveal className="ov__card" delay={0.12}>
          <p className="t-meta ov__label">Rehearsals</p>
          <p className="ov__big">{runs.length ? runs.length : '0'}</p>
          <p className="ov__small">recorded in this workspace</p>
          <Link className="link" to="/app/rehearsals">History →</Link>
        </Reveal>

        <Reveal className="ov__card ov__card--wide" delay={0.18}>
          <p className="t-meta ov__label">Latest oracle outcomes</p>
          {runs.length === 0 ? (
            <p className="ov__empty">No rehearsals yet. <Link className="link" to="/app/rehearsals/new">Run your first case →</Link></p>
          ) : (
            <ul className="ov__runs">
              {runs.map((r) => (
                <li key={r.run_id}>
                  <Link to={`/app/rehearsals/${r.run_id}`} className="ov__run">
                    <span className="t-mono">{r.case_id}</span>
                    <Status kind={outcomeKind(r.oracle_result)}>{r.oracle_result}</Status>
                    <span className="ov__run-meta t-mono">{r.events} events · journal {r.journal_valid ? 'valid' : 'INVALID'}</span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </Reveal>

        <Reveal className="ov__card" delay={0.24}>
          <p className="t-meta ov__label">Quick actions</p>
          <div className="ov__actions">
            <Link className="btn" to="/app/rehearsals/new"><span>New rehearsal</span></Link>
            <Link className="btn btn--ghost" to="/app/graph"><span>Trust graph</span></Link>
            <Link className="btn btn--ghost" to="/app/evidence"><span>Evidence ledger</span></Link>
          </div>
        </Reveal>

        <Reveal className="ov__card ov__card--limits" delay={0.3}>
          <p className="t-meta ov__label">Scope & limitations</p>
          <ul className="ov__limits">
            <li>Embedded lab only — no Docker or external targets.</li>
            <li>Model diagnostics are experimental; policy and oracle are authoritative.</li>
            <li>Journal gives tamper evidence, not non-repudiation.</li>
            <li>All fixtures are synthetic.</li>
          </ul>
        </Reveal>
      </section>
    </div>
  );
}
