import { Link } from 'react-router-dom';
import { Masthead } from '../../components/Masthead';
import { Footer } from '../../components/Footer';
import { Reveal } from '../../components/Reveal';

const endpoints = [
  ['GET', '/api/v1/health', 'Engine status, version, lab mode, workspace'],
  ['GET', '/api/v1/version', 'Build version and commit'],
  ['GET', '/api/v1/scenarios', 'Scenario families and executable cases'],
  ['GET', '/api/v1/scenarios/{id}', 'One family with its cases'],
  ['GET', '/api/v1/rehearsals', 'Recorded run summaries'],
  ['POST', '/api/v1/rehearsals', 'Execute a rehearsal (case_id or scenario_id, optional run_id)'],
  ['GET', '/api/v1/rehearsals/{id}', 'Full drevk.report.v1 document'],
  ['GET', '/api/v1/rehearsals/{id}/events', 'Hash-chained journal + verification'],
  ['GET', '/api/v1/rehearsals/{id}/graph', 'Typed trust graph for a run'],
  ['POST', '/api/v1/evidence/verify', 'Verify a run journal (?run_id=…)'],
];

const cli = [
  ['drevk list', 'List embedded scenario families and cases'],
  ['drevk rehearse --case s1-c1-benign', 'Run a deterministic rehearsal'],
  ['drevk rehearse --scenario s4 --out ./runs', 'Run a whole family'],
  ['drevk verify --journal runs/<id>/evidence.jsonl', 'Verify a hash-chained journal'],
  ['drevk report --run runs/<id>', 'Regenerate report.json / report.html'],
  ['drevk graph --run runs/<id>', 'Emit the trust graph JSON'],
  ['drevk serve --addr 127.0.0.1:8642', 'Serve this app + REST API locally'],
];

export default function Docs() {
  return (
    <>
      <Masthead />
      <main>
        <section className="doc">
          <div className="wrap">
            <div className="doc__grid">
              <nav className="doc__nav" aria-label="Docs sections">
                <a href="#install">Install</a>
                <a href="#cli">CLI</a>
                <a href="#api">REST API</a>
                <a href="#model">Model & research</a>
              </nav>
              <div className="doc__body">
                <Reveal>
                  <p className="t-meta">Documentation</p>
                  <h1 className="t-h1" style={{ margin: '0.6rem 0 1.2rem' }}>DREVK docs</h1>
                  <p>
                    DREVK is an evidence-grounded rehearsal and diagnosis platform for
                    agentic infrastructure. The deterministic engine — simulator, policy
                    validator and oracle — is authoritative. Model output is an untrusted
                    hypothesis that must pass schema, evidence, graph and policy checks.
                  </p>
                </Reveal>

                <h2 id="install">Install</h2>
                <pre><code>{`# macOS / Linux
curl -fsSL https://raw.githubusercontent.com/Shikhyy/drevk/main/install.sh | sh

# verify a release archive against checksums + Sigstore bundle
cosign verify-blob --bundle checksums.txt.sigstore.json checksums.txt \\
  --certificate-identity "https://github.com/Shikhyy/drevk/.github/workflows/release.yml@refs/tags/v0.1.0" \\
  --certificate-oidc-issuer "https://token.actions.githubusercontent.com"`}</code></pre>
                <p>
                  Or build from source: <code>go build -o drevk ./cmd/drevk</code>.
                  Releases: <a className="link" href="https://github.com/Shikhyy/drevk/releases/tag/v0.1.0" target="_blank" rel="noreferrer">v0.1.0</a>.
                </p>

                <h2 id="cli">Command line</h2>
                <table>
                  <thead><tr><th>Command</th><th>What it does</th></tr></thead>
                  <tbody>
                    {cli.map(([c, d]) => <tr key={c}><td className="t-mono">{c}</td><td>{d}</td></tr>)}
                  </tbody>
                </table>
                <pre><code>{`drevk rehearse --case s1-c1-benign --out ./runs
cat ./runs/*/report.html   # open in a browser`}</code></pre>

                <h2 id="api">Local REST API</h2>
                <p>
                  <code>drevk serve</code> binds to <code>127.0.0.1:8642</code> by default and
                  serves this frontend plus the versioned API below. The Vite dev server
                  proxies <code>/api</code> to the same port.
                </p>
                <table>
                  <thead><tr><th>Method</th><th>Path</th><th>Description</th></tr></thead>
                  <tbody>
                    {endpoints.map(([m, p, d]) => (
                      <tr key={p}><td className="t-mono">{m}</td><td className="t-mono">{p}</td><td>{d}</td></tr>
                    ))}
                  </tbody>
                </table>
                <p>
                  Request bodies are size-bounded, scenarios are validated against embedded
                  manifests, and rehearsals run only inside the deterministic embedded lab.
                  There is no arbitrary command execution and no external scanning.
                </p>

                <h2 id="model">Model & research</h2>
                <ul>
                  <li>
                    Diagnostic LoRA:{' '}
                    <a className="link" href="https://huggingface.co/shikhyy/drevk-qwen35-4b-diagnostic-lora" target="_blank" rel="noreferrer">shikhyy/drevk-qwen35-4b-diagnostic-lora</a>{' '}
                    — experimental; schema-gated, never authoritative.
                  </li>
                  <li>
                    Trained artifact mirror:{' '}
                    <a className="link" href="https://www.kaggle.com/models/shikhyyy/adaption_drev-29cfcf28-722e-4b1c-8c1f-dffc640ce615" target="_blank" rel="noreferrer">Kaggle model</a>.
                  </li>
                  <li>
                    Experiment log and evaluation plan:{' '}
                    <a className="link" href="https://github.com/Shikhyy/drevk/blob/main/docs/EXPERIMENT_LOG.md" target="_blank" rel="noreferrer">docs/EXPERIMENT_LOG.md</a>,{' '}
                    <a className="link" href="https://github.com/Shikhyy/drevk/blob/main/docs/16-evaluation-plan.md" target="_blank" rel="noreferrer">docs/16-evaluation-plan.md</a>.
                  </li>
                </ul>
                <p>
                  Want to run a rehearsal? <Link className="link" to="/app/rehearsals/new">Open the app →</Link>
                </p>
              </div>
            </div>
          </div>
        </section>
      </main>
      <Footer />
    </>
  );
}
