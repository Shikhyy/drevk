import { NavLink, Outlet, Link } from 'react-router-dom';
import { useEffect, useState } from 'react';
import { api, type Health } from '../../lib/api';
import { Wordmark } from '../../components/Masthead';

const nav = [
  { to: '/app', label: 'Overview', end: true },
  { to: '/app/scenarios', label: 'Scenarios' },
  { to: '/app/rehearsals/new', label: 'New rehearsal' },
  { to: '/app/rehearsals', label: 'Rehearsals' },
  { to: '/app/graph', label: 'Trust graph' },
  { to: '/app/evidence', label: 'Evidence ledger' },
  { to: '/app/policy', label: 'Policy decisions' },
  { to: '/app/reports', label: 'Reports' },
];

export function AppLayout() {
  const [health, setHealth] = useState<Health | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api.health()
      .then(setHealth)
      .catch((e) => setError(e instanceof Error ? e.message : 'unreachable'));
  }, []);

  const online = !!health && health.status === 'ok';

  return (
    <div className="app">
      <a className="skip-link" href="#app-main">Skip to content</a>
      <aside className="app__rail">
        <Link to="/" className="app__brand">
          <Wordmark dark />
        </Link>
        <nav className="app__nav" aria-label="Application">
          {nav.map((n) => (
            <NavLink key={n.to} to={n.to} end={n.end} className={({ isActive }) => `app__link ${isActive ? 'app__link--active' : ''}`}>
              {n.label}
            </NavLink>
          ))}
        </nav>
        <div className="app__status">
          {online ? (
            <>
              <span className="status status--pass">engine online</span>
              <p className="t-mono app__meta">
                {health.version} · {health.commit.slice(0, 7)}<br />
                lab: {health.lab}<br />
                ws: {health.workspace}
              </p>
            </>
          ) : (
            <>
              <span className="status status--fail">engine offline</span>
              <p className="app__meta">
                {error ?? 'connecting…'}<br />
                Start the local engine with <code>drevk serve</code>, or run{' '}
                <code>npm run dev</code> in <code>web/</code> for the Vite proxy.
              </p>
            </>
          )}
          <Link to="/" className="app__exit">← Back to site</Link>
        </div>
      </aside>
      <main className="app__main" id="app-main">
        <Outlet context={{ health, online }} />
      </main>
    </div>
  );
}
