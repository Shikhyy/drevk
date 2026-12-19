import { Link } from 'react-router-dom';
import { Wordmark } from './Masthead';

export function Footer() {
  return (
    <footer className="footer">
      <div className="wrap">
        <div className="footer__grid">
          <div className="footer__col">
            <Wordmark dark />
            <p className="footer__tag">
              Evidence-grounded rehearsal and diagnosis for agentic infrastructure.
              Model output is an untrusted hypothesis; deterministic validation establishes what can be accepted.
            </p>
          </div>
          <nav className="footer__col" aria-label="Product">
            <h4>Product</h4>
            <Link to="/platform">Platform</Link>
            <Link to="/app/scenarios">Scenarios</Link>
            <Link to="/app/rehearsals/new">Run a rehearsal</Link>
            <Link to="/app/graph">Trust graph</Link>
          </nav>
          <nav className="footer__col" aria-label="Research">
            <h4>Research</h4>
            <a href="https://github.com/Shikhyy/drevk" target="_blank" rel="noreferrer">GitHub</a>
            <a href="https://huggingface.co/shikhyy/drevk-qwen35-4b-diagnostic-lora" target="_blank" rel="noreferrer">Model card</a>
            <a href="https://www.kaggle.com/models/shikhyyy/adaption_drev-29cfcf28-722e-4b1c-8c1f-dffc640ce615" target="_blank" rel="noreferrer">Kaggle</a>
            <a href="https://github.com/Shikhyy/drevk/releases/tag/v0.1.0" target="_blank" rel="noreferrer">Release v0.1.0</a>
          </nav>
          <nav className="footer__col" aria-label="Project">
            <h4>Project</h4>
            <Link to="/docs">Documentation</Link>
            <Link to="/app/evidence">Evidence ledger</Link>
            <Link to="/app/policy">Policy decisions</Link>
            <Link to="/app/reports">Reports</Link>
          </nav>
        </div>
        <div className="footer__base">
          <span>DREVK — defensive verification tooling. Synthetic fixtures only; no external targets.</span>
          <span className="t-mono">v0.1.0 · Apache-2.0</span>
        </div>
      </div>
    </footer>
  );
}
