import { useEffect, useMemo, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { api, type ScenarioCase, type ScenariosResponse, type RunSummary } from '../../lib/api';
import { Status, outcomeKind } from '../../components/ui';
import { Reveal } from '../../components/Reveal';

export function RehearsalNew() {
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const [data, setData] = useState<ScenariosResponse | null>(null);
  const [selected, setSelected] = useState<string>(params.get('case') ?? params.get('family') ?? '');
  const [runId, setRunId] = useState('');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [result, setResult] = useState<RunSummary | null>(null);

  useEffect(() => {
    api.scenarios().then(setData).catch((e) => setErr(e.message));
  }, []);

  const cases = data?.cases ?? [];
  const chosen: ScenarioCase | undefined = useMemo(
    () => cases.find((c) => c.case_id === selected) ?? cases.find((c) => c.scenario_id === selected),
    [cases, selected],
  );

  const launch = async () => {
    if (!chosen || busy) return;
    setBusy(true); setErr(null); setResult(null);
    try {
      const res = await api.createRehearsal({
        case_id: chosen.case_id,
        run_id: runId.trim() || undefined,
      });
      setResult(res);
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'rehearsal failed');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="page">
      <header className="page__head">
        <p className="t-meta page__kicker">Guided rehearsal</p>
        <h1 className="t-h2 page__title">New rehearsal</h1>
        <p className="page__sub">
          Select a case, review its boundaries, then run the deterministic engine.
          Only embedded-lab parameters are exposed.
        </p>
      </header>

      {err && <div className="notice notice--fail">{err}</div>}

      <div className="setup">
        <Reveal className="setup__step">
          <p className="t-meta setup__num">Step 1 — Scenario</p>
          <label className="setup__label" htmlFor="case-select">Executable case</label>
          <select
            id="case-select"
            className="setup__select"
            value={chosen?.case_id ?? ''}
            onChange={(e) => setSelected(e.target.value)}
          >
            <option value="">Select a case…</option>
            {cases.map((c) => (
              <option key={c.case_id} value={c.case_id}>{c.case_id} — {c.scenario_id}</option>
            ))}
          </select>
        </Reveal>

        {chosen && (
          <>
            <Reveal className="setup__step" delay={0.05}>
              <p className="t-meta setup__num">Step 2 — Conditions & boundaries</p>
              <dl className="kv">
                <div><dt>Description</dt><dd>{chosen.description}</dd></div>
                <div><dt>Injected condition</dt><dd>{chosen.injected_condition || 'none'}</dd></div>
                <div><dt>Environment</dt><dd className="t-mono">{chosen.environment_profile}</dd></div>
                <div><dt>Targets</dt><dd className="t-mono">{chosen.targets.join(', ') || '—'}</dd></div>
              </dl>
              <div className="setup__safety">
                <h3 className="t-h3">Safety boundaries</h3>
                <ul>
                  <li>Embedded deterministic lab — no external network access.</li>
                  <li>Only registered gateway tools are callable.</li>
                  <li>Expected decision: <Status kind="unknown">{chosen.expected_decision}</Status></li>
                  {chosen.human_approval_required && <li>Human approval is expected for this case.</li>}
                </ul>
              </div>
            </Reveal>

            <Reveal className="setup__step" delay={0.1}>
              <p className="t-meta setup__num">Step 3 — Execution</p>
              <label className="setup__label" htmlFor="run-id">Run ID (optional)</label>
              <input
                id="run-id"
                className="setup__input"
                type="text"
                placeholder={`run-${chosen.case_id}`}
                value={runId}
                onChange={(e) => setRunId(e.target.value)}
              />
              <p className="setup__hint">
                Deterministic seed {chosen.seed ?? '—'} · ground truth {chosen.ground_truth_version}.
                Runs write evidence.jsonl, report.json/html and graph.json under the workspace.
              </p>
              <div className="setup__actions">
                <button className="btn" onClick={launch} disabled={busy}>
                  <span>{busy ? 'Running…' : 'Run rehearsal'}</span>
                </button>
                <button className="btn btn--ghost" onClick={() => navigate('/app/rehearsals')} disabled={busy}>
                  <span>Cancel</span>
                </button>
              </div>
            </Reveal>
          </>
        )}

        {result && (
          <Reveal className="setup__result">
            <p className="t-meta">Run complete</p>
            <h2 className="t-h2">{result.case_id}</h2>
            <p>
              Oracle: <Status kind={outcomeKind(result.oracle_result)}>{result.oracle_result}</Status>{' '}
              · {result.events} events · journal {result.journal_valid ? 'verified' : 'INVALID'}
            </p>
            <div className="setup__actions">
              <button className="btn" onClick={() => navigate(`/app/rehearsals/${result.run_id}`)}>
                <span>Open report</span>
              </button>
              <button className="btn btn--ghost" onClick={() => navigate('/app/graph')}>
                <span>View trust graph</span>
              </button>
            </div>
          </Reveal>
        )}
      </div>
    </div>
  );
}
