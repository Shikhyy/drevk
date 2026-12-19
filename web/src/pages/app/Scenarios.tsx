import { useEffect, useMemo, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { api, type ScenarioCase, type ScenariosResponse } from '../../lib/api';
import { Status } from '../../components/ui';
import { RevealGroup } from '../../components/Reveal';

export function Scenarios() {
  const [data, setData] = useState<ScenariosResponse | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [q, setQ] = useState('');
  const [plane, setPlane] = useState('');

  useEffect(() => {
    api.scenarios().then(setData).catch((e) => setErr(e.message));
  }, []);

  const cases = useMemo(() => {
    let list = data?.cases ?? [];
    if (plane) list = list.filter((c) => c.scenario_id.startsWith(plane));
    if (q) {
      const needle = q.toLowerCase();
      list = list.filter((c) =>
        [c.case_id, c.scenario_id, c.description, c.injected_condition, c.expected_classification ?? '']
          .join(' ').toLowerCase().includes(needle));
    }
    return list;
  }, [data, q, plane]);

  const planes = useMemo(() => {
    const s = new Set((data?.cases ?? []).map((c) => c.scenario_id.split('-')[0]));
    return [...s].sort();
  }, [data]);

  return (
    <div className="page">
      <header className="page__head">
        <p className="t-meta page__kicker">Scenario registry</p>
        <h1 className="t-h2 page__title">Scenarios</h1>
        <p className="page__sub">
          Executable S1–S5 families with expected decisions and classifications,
          read live from the embedded manifests.
        </p>
      </header>

      {err && <div className="notice notice--fail">{err}</div>}

      <div className="filters">
        <input
          className="filters__q"
          type="search"
          placeholder="Search cases, conditions, classifications…"
          value={q}
          onChange={(e) => setQ(e.target.value)}
          aria-label="Search scenarios"
        />
        <div className="filters__planes" role="group" aria-label="Filter by plane">
          <button className={`chip ${plane === '' ? 'chip--on' : ''}`} onClick={() => setPlane('')}>All</button>
          {planes.map((p) => (
            <button key={p} className={`chip ${plane === p ? 'chip--on' : ''}`} onClick={() => setPlane(p)}>{p.toUpperCase()}</button>
          ))}
        </div>
      </div>

      {!data && !err && <p className="ov__empty">Loading scenarios…</p>}

      <RevealGroup className="scen-list">
        {cases.map((c) => (
          <ScenarioRow key={c.case_id} c={c} />
        ))}
      </RevealGroup>
      {data && cases.length === 0 && <p className="ov__empty">No cases match.</p>}
    </div>
  );
}

function ScenarioRow({ c }: { c: ScenarioCase }) {
  return (
    <Link to={`/app/scenarios/${c.scenario_id}/${c.case_id}`} className="scen-row" data-reveal-item>
      <div className="scen-row__main">
        <span className="t-mono scen-row__id">{c.case_id}</span>
        <h3 className="scen-row__title">{c.description}</h3>
        <p className="scen-row__cond">{c.injected_condition}</p>
      </div>
      <div className="scen-row__meta">
        <span className="t-mono">{c.scenario_id}</span>
        <span className="t-mono">exp: {c.expected_decision}</span>
        {c.expected_classification && <span className="t-mono">class: {c.expected_classification}</span>}
      </div>
    </Link>
  );
}

export function ScenarioDetail() {
  const { id = '', caseId = '' } = useParams();
  const [data, setData] = useState<{ family: unknown; cases: ScenarioCase[] } | null>(null);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    api.scenario(id).then(setData).catch((e) => setErr(e.message));
  }, [id]);

  const c = data?.cases.find((x) => x.case_id === caseId);
  if (err) return <div className="page"><div className="notice notice--fail">{err}</div></div>;
  if (!data || !c) return <div className="page"><p className="ov__empty">Loading…</p></div>;

  const fam = data.family as { description?: string; environment_profile?: string; targets?: string[] };

  return (
    <div className="page">
      <header className="page__head">
        <p className="t-meta page__kicker">{c.scenario_id} · {c.version}</p>
        <h1 className="t-h2 page__title">{c.case_id}</h1>
        <p className="page__sub">{c.description}</p>
      </header>

      <div className="detail">
        <section className="detail__block">
          <h2 className="t-h3">Injected condition</h2>
          <p>{c.injected_condition || 'none'}</p>
        </section>
        <section className="detail__block">
          <h2 className="t-h3">Environment</h2>
          <p className="t-mono">{c.environment_profile}</p>
        </section>
        <section className="detail__block">
          <h2 className="t-h3">Expected outcome</h2>
          <dl className="kv">
            <div><dt>Decision</dt><dd><Status kind="unknown">{c.expected_decision}</Status></dd></div>
            {c.expected_classification && <div><dt>Classification</dt><dd className="t-mono">{c.expected_classification}</dd></div>}
            <div><dt>Human approval</dt><dd>{c.human_approval_required ? 'required' : 'not required'}</dd></div>
            <div><dt>Ground truth</dt><dd className="t-mono">{c.ground_truth_version}</dd></div>
            {c.seed ? <div><dt>Seed</dt><dd className="t-mono">{c.seed}</dd></div> : null}
          </dl>
        </section>
        <section className="detail__block">
          <h2 className="t-h3">Targets</h2>
          <p className="t-mono">{(c.targets ?? fam.targets ?? []).join(', ') || '—'}</p>
        </section>
        <section className="detail__block">
          <h2 className="t-h3">Expected postconditions</h2>
          <ul className="detail__list">
            {(c.expected_postconditions ?? []).map((p) => <li key={p} className="t-mono">{p}</li>)}
          </ul>
        </section>
        <section className="detail__block">
          <h2 className="t-h3">Safety constraints</h2>
          <ul className="detail__list">
            <li>Embedded deterministic lab only — no external network targets.</li>
            <li>Tool calls are restricted to the registered gateway fixture.</li>
            <li>Model output, when present, is schema-gated and never authorizes actions.</li>
          </ul>
        </section>
      </div>

      <div className="detail__cta">
        <Link className="btn" to={`/app/rehearsals/new?case=${encodeURIComponent(c.case_id)}`}>
          <span>Rehearse this case</span>
        </Link>
      </div>
    </div>
  );
}
