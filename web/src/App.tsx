import { BrowserRouter, Routes, Route, useLocation } from 'react-router-dom';
import { useEffect, type ReactNode } from 'react';
import { Masthead } from './components/Masthead';
import { Footer } from './components/Footer';
import Landing from './pages/public/Landing';
import Docs from './pages/public/Docs';
import { AppLayout } from './pages/app/AppLayout';
import { Overview } from './pages/app/Overview';
import { Scenarios, ScenarioDetail } from './pages/app/Scenarios';
import { RehearsalNew } from './pages/app/RehearsalNew';
import { Rehearsals } from './pages/app/Rehearsals';
import { RehearsalDetail } from './pages/app/RehearsalDetail';
import { GraphView } from './pages/app/GraphView';
import { EvidenceLedger } from './pages/app/EvidenceLedger';
import { PolicyDecisions } from './pages/app/PolicyDecisions';
import { Reports } from './pages/app/Reports';

function ScrollTop() {
  const { pathname } = useLocation();
  useEffect(() => { window.scrollTo(0, 0); }, [pathname]);
  return null;
}

const basename = import.meta.env.BASE_URL.replace(/\/$/, '') || '/';

export default function App() {
  return (
    <BrowserRouter basename={basename}>
      <ScrollTop />
      <Routes>
        <Route path="/" element={<SitePage><Landing /></SitePage>} />
        <Route path="/platform" element={<SitePage><Landing /></SitePage>} />
        <Route path="/docs" element={<SitePage><Docs /></SitePage>} />
        <Route path="/app" element={<AppLayout />}>
          <Route index element={<Overview />} />
          <Route path="scenarios" element={<Scenarios />} />
          <Route path="scenarios/:id/:caseId" element={<ScenarioDetail />} />
          <Route path="rehearsals" element={<Rehearsals />} />
          <Route path="rehearsals/new" element={<RehearsalNew />} />
          <Route path="rehearsals/:id" element={<RehearsalDetail />} />
          <Route path="graph" element={<GraphView />} />
          <Route path="evidence" element={<EvidenceLedger />} />
          <Route path="policy" element={<PolicyDecisions />} />
          <Route path="reports" element={<Reports />} />
          <Route path="*" element={<Overview />} />
        </Route>
        <Route path="*" element={<SitePage><Landing /></SitePage>} />
      </Routes>
    </BrowserRouter>
  );
}

function SitePage({ children }: { children: ReactNode }) {
  return (
    <>
      <Masthead />
      <div className="site">{children}</div>
      <Footer />
    </>
  );
}
