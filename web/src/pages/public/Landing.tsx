import { useEffect, useRef } from 'react';
import { Link } from 'react-router-dom';
import { Reveal, Lines, RevealGroup, TrailDraw } from '../../components/Reveal';
import { Button, SectionHead } from '../../components/ui';
import { scrollToTarget } from '../../lib/motion';

/* ------------------------------------------------------------------ */
/* Original hero artwork: trust boundaries as an evidence map.         */
/* Five planes separated by dashed policy boundaries; evidence packets */
/* travel observed edges; hash-chain ticks mark verified links.        */
/* ------------------------------------------------------------------ */

function HeroArt() {
  return (
    <svg className="hero-art" viewBox="0 0 1440 810" preserveAspectRatio="xMidYMid slice" aria-hidden="true">
      <defs>
        <pattern id="grid" width="48" height="48" patternUnits="userSpaceOnUse">
          <path d="M48 0H0V48" fill="none" stroke="#1b2330" strokeWidth="1" />
        </pattern>
        <linearGradient id="fade" x1="0" y1="0" x2="1" y2="0">
          <stop offset="0" stopColor="#0b0e12" stopOpacity="0.9" />
          <stop offset="0.55" stopColor="#0b0e12" stopOpacity="0.35" />
          <stop offset="1" stopColor="#0b0e12" stopOpacity="0" />
        </linearGradient>
      </defs>
      <rect width="1440" height="810" fill="url(#grid)" />
      <rect width="1440" height="810" fill="url(#fade)" />

      {/* plane boundary lines */}
      <g stroke="#2a3546" strokeWidth="1.5" strokeDasharray="10 8">
        <line x1="288" y1="60" x2="288" y2="750" />
        <line x1="576" y1="60" x2="576" y2="750" />
        <line x1="864" y1="60" x2="864" y2="750" />
        <line x1="1152" y1="60" x2="1152" y2="750" />
      </g>
      <g fontFamily="ui-monospace,Menlo,monospace" fontSize="15" fill="#5b6780" letterSpacing="4">
        <text x="144" y="700" fill="#4d5866">AGENT</text>
        <text x="432" y="700" fill="#4d5866">TOOLING</text>
        <text x="720" y="700" fill="#4d5866">ARTIFACT</text>
        <text x="1008" y="700" fill="#4d5866">NETWORK</text>
        <text x="1296" y="700" fill="#4d5866">RECOVERY</text>
      </g>

      {/* evidence chain across planes */}
      <g stroke="#3d4c60" strokeWidth="1.5" fill="none">
        <path d="M120 300 H1320" strokeDasharray="2 6" opacity="0.7" />
      </g>
      <g fill="#0b0e12" stroke="#4d84ff" strokeWidth="2">
        {[
          [120, 300], [288, 300], [576, 300], [864, 300], [1152, 300], [1320, 300],
        ].map(([x, y], i) => (
          <g key={i}>
            <rect x={x - 14} y={y - 14} width="28" height="28" fill="#11151b" />
            <rect x={x - 8} y={y - 8} width="16" height="16" fill="none" stroke="#4d84ff" strokeWidth="1.4" />
            <circle cx={x} cy={y} r="2.6" fill={i % 2 ? '#4d84ff' : '#2f6df6'} />
          </g>
        ))}
      </g>

      {/* vertical evidence drops into each plane */}
      <g stroke="#33445c" strokeWidth="1.2">
        {[432, 720, 1008, 1296].map((x) => (
          <g key={x}>
            <line x1={x} y1="300" x2={x} y2="470" strokeDasharray="3 5" />
            <rect x={x - 60} y="470" width="120" height="34" fill="#10151b" stroke="#232b36" />
            <text x={x} y="492" textAnchor="middle" fontFamily="ui-monospace,Menlo,monospace" fontSize="12" fill="#7d8a99" letterSpacing="1">
              {['ev.agent.001', 'ev.artifact.014', 'ev.net.207', 'ev.recovery.003'][[432, 720, 1008, 1296].indexOf(x)]}
            </text>
          </g>
        ))}
      </g>

      {/* hash-chain ticks along bottom */}
      <g stroke="#2f6df6" strokeWidth="1.4" opacity="0.85">
        {Array.from({ length: 24 }).map((_, i) => (
          <line key={i} x1={80 + i * 55} y1="600" x2={80 + i * 55} y2={i % 4 === 0 ? 636 : 618} />
        ))}
      </g>
      <text x="80" y="668" fontFamily="ui-monospace,Menlo,monospace" fontSize="12" fill="#4d5866" letterSpacing="2">
        sha256 chain — journal head verified
      </text>

      {/* crossing fault marker */}
      <g transform="translate(720 210)">
        <circle r="26" fill="none" stroke="#f84e30" strokeWidth="1.6" strokeDasharray="4 4" />
        <path d="M-9 -9 L9 9 M9 -9 L-9 9" stroke="#f84e30" strokeWidth="2" />
      </g>
      <text x="742" y="216" fontFamily="ui-monospace,Menlo,monospace" fontSize="12" fill="#e08a7a" letterSpacing="1.5">
        cross-plane failure
      </text>
    </svg>
  );
}

function Hero() {
  return (
    <section className="hero" data-parallax-section>
      <div className="hero__art" data-parallax-image>
        <HeroArt />
      </div>
      <div className="wrap hero__inner">
        <div className="hero__copy">
          <p className="t-meta hero__kicker">Defensive cross-plane verification</p>
          <Lines
            as="h1"
            className="t-display hero__title"
            text={'Security failures\ncross boundaries.'}
            delay={0.15}
          />
          <p className="hero__sub t-lead">Evidence should cross them too.</p>
        </div>
        <div className="hero__side">
          <p className="hero__lede">
            DREVK rehearses agent, artifact, network and recovery failures in a
            deterministic local lab — and grounds every conclusion in a
            hash-chained evidence journal.
          </p>
          <ul className="hero__planes" aria-label="Verified planes">
            {['Agent provenance', 'Artifact signatures', 'Network policy', 'Recovery paths'].map((p) => (
              <li key={p}><span className="hero__dot" aria-hidden="true" />{p}</li>
            ))}
          </ul>
          <div className="hero__actions">
            <Button to="/app">Launch Application</Button>
            <Button to="/platform" variant="light">How it works</Button>
          </div>
        </div>
      </div>
      <TrailDraw className="hero__trail">
        <path d="M0 60 H1440" stroke="#2f6df6" strokeWidth="1.6" strokeDasharray="600 840" opacity="0.9" />
        <path d="M0 84 H1440" stroke="#33445c" strokeWidth="1" opacity="0.5" />
      </TrailDraw>
    </section>
  );
}

/* ------------------------------------------------------------------ */

function BigIdea() {
  const planes = [
    { n: '01', name: 'Agent', desc: 'Identity, delegation and tool authorization.' },
    { n: '02', name: 'Tooling', desc: 'MCP schemas, fingerprints and drift.' },
    { n: '03', name: 'Artifact', desc: 'Signatures and build provenance.' },
    { n: '04', name: 'Network', desc: 'Declared vs observed connections.' },
    { n: '05', name: 'Recovery', desc: 'Backups, dependencies, RTO/RPO.' },
  ];
  return (
    <section className="section section--dim" id="idea">
      <div className="wrap">
        <SectionHead
          index="01"
          label="The problem"
          title={'Trust doesn’t fail\nin isolation.'}
          lead="A compromised agent identity can produce a plausible artifact failure. A network-policy breach can masquerade as a dependency outage. Single-plane tools see fragments; the failure lives between them."
        />
        <RevealGroup className="idea__planes">
          {planes.map((p) => (
            <div className="idea__plane" data-reveal-item key={p.n}>
              <span className="idea__num t-mono">{p.n}</span>
              <h3 className="t-h3">{p.name}</h3>
              <p>{p.desc}</p>
            </div>
          ))}
        </RevealGroup>
        <Reveal className="idea__note">
          <p>
            DREVK connects all five planes into one trust graph, replays the failure
            deterministically, and lets policy — not a language model — decide what
            may execute.
          </p>
        </Reveal>
      </div>
    </section>
  );
}

/* ------------------------------------------------------------------ */

const pipeline = [
  { step: 'Evidence', desc: 'Sources register with trust levels and content hashes.' },
  { step: 'Graph', desc: 'Typed nodes and provenance-labelled edges.' },
  { step: 'Hypothesis', desc: 'The model proposes — untrusted, schema-gated.' },
  { step: 'Validation', desc: 'Deterministic policy allows, denies or escalates.' },
  { step: 'Rehearsal', desc: 'Calls execute only inside the local lab.' },
  { step: 'Oracle', desc: 'Assertions grade the outcome against ground truth.' },
  { step: 'Report', desc: 'A verifiable record: decisions, evidence, integrity.' },
];

function Proof() {
  return (
    <section className="section section--field" id="proof">
      <div className="wrap">
        <SectionHead
          index="02"
          label="Product proof"
          title="From evidence to verdict."
          lead="Every rehearsal moves through the same auditable pipeline. The model may hypothesise; only deterministic checks produce an accepted decision."
        />
        <RevealGroup className="pipeline">
          {pipeline.map((p, i) => (
            <div className="pipeline__step" data-reveal-item key={p.step}>
              <span className="pipeline__idx t-mono">{String(i + 1).padStart(2, '0')}</span>
              <h3 className="t-h3">{p.step}</h3>
              <p>{p.desc}</p>
              {i < pipeline.length - 1 && <span className="pipeline__arrow" aria-hidden="true">→</span>}
            </div>
          ))}
        </RevealGroup>
        <Reveal className="proof__split">
          <div className="proof__card">
            <p className="t-meta">Model hypothesis</p>
            <p className="proof__card-title">“Untrusted output — schema-gated, never authoritative.”</p>
            <p className="proof__card-body">
              A fine-tuned diagnostic adapter proposes classifications and plans.
              Its output must resolve evidence IDs, match allowed-action enums and
              pass policy before anything happens.
            </p>
          </div>
          <div className="proof__card proof__card--solid">
            <p className="t-meta">Accepted decision</p>
            <p className="proof__card-title">Policy engine + oracle</p>
            <p className="proof__card-body">
              Deterministic rules over observed evidence decide allow, deny or
              human review. The oracle grades the run against scenario ground truth.
            </p>
          </div>
        </Reveal>
      </div>
    </section>
  );
}

/* ------------------------------------------------------------------ */

const paths = [
  { n: '01', audience: 'Platform engineers', text: 'Verify infrastructure dependencies and recovery paths before they fail in production.', to: '/app/rehearsals/new?family=s4-recovery-dependency' },
  { n: '02', audience: 'Product-security engineers', text: 'Rehearse agent and tool authorization boundaries against adversarial proposals.', to: '/app/rehearsals/new?family=s1-agent-provenance' },
  { n: '03', audience: 'Agent developers', text: 'Prove your MCP tools behave under injection, drift and delegation abuse.', to: '/app/rehearsals/new?family=s5-tool-delegation' },
  { n: '04', audience: 'Researchers', text: 'Reproduce oracle-graded evaluations and inspect the evidence behind every label.', to: '/docs' },
];

function Paths() {
  return (
    <section className="section" id="paths">
      <div className="wrap">
        <SectionHead
          index="03"
          label="Pick your path"
          title="Who is DREVK for?"
          lead="Four entry points into the same evidence-grounded engine."
        />
        <RevealGroup className="paths">
          {paths.map((p) => (
            <Link to={p.to} className="paths__card" data-reveal-item key={p.n}>
              <span className="paths__num t-mono">{p.n}</span>
              <h3 className="t-h3">{p.audience}</h3>
              <p>{p.text}</p>
              <span className="paths__go" aria-hidden="true">→</span>
            </Link>
          ))}
        </RevealGroup>
      </div>
    </section>
  );
}

/* ------------------------------------------------------------------ */

const toolkit = [
  { name: 'Agent & MCP provenance', desc: 'Task authorization, capability scoping, argument-source tracking and tool fingerprints.' },
  { name: 'Artifact verification', desc: 'Signature checks, digest comparison and build-provenance requirements per artifact.' },
  { name: 'Network policy', desc: 'Declared policy vs observed connections; allow, deny and review outcomes with rule IDs.' },
  { name: 'Recovery rehearsal', desc: 'Backup dependency inspection, restore checks, RTO/RPO measurement and access review.' },
  { name: 'Trust graph', desc: 'Typed nodes and edges with observed, declared and inferred provenance — inspectable in React Flow.' },
  { name: 'Evidence ledger', desc: 'Hash-chained JSONL journal with per-event integrity fields and tamper-evident verification.' },
];

function Toolkit() {
  return (
    <section className="section section--night" id="toolkit">
      <div className="wrap">
        <SectionHead
          dark
          index="04"
          label="The toolkit"
          title="Six planes. One ledger."
          lead="Each capability emits evidence into the same journal, so a conclusion can always be traced back to what was actually observed."
        />
        <RevealGroup className="toolkit">
          {toolkit.map((t, i) => (
            <article className="toolkit__item" data-reveal-item key={t.name}>
              <span className="toolkit__idx t-mono">{String(i + 1).padStart(2, '0')}</span>
              <h3 className="t-h3">{t.name}</h3>
              <p>{t.desc}</p>
            </article>
          ))}
        </RevealGroup>
      </div>
    </section>
  );
}

/* ------------------------------------------------------------------ */

const principles = [
  { n: '01', name: 'Observe', desc: 'Collect evidence with trust levels, source references and content hashes.' },
  { n: '02', name: 'Relate', desc: 'Compose the trust graph — observed facts labelled, inferred links marked.' },
  { n: '03', name: 'Propose', desc: 'Let the model suggest a diagnosis. It is untrusted by construction.' },
  { n: '04', name: 'Validate', desc: 'Schema, evidence-ID, action-enum and policy checks gate every proposal.' },
  { n: '05', name: 'Rehearse', desc: 'Execute only permitted calls inside the local, default-deny lab.' },
  { n: '06', name: 'Verify', desc: 'The oracle grades assertions; the journal proves what happened.' },
];

function Methodology() {
  const ref = useRef<HTMLDivElement>(null);
  return (
    <section className="section methodology" id="methodology" ref={ref}>
      <div className="wrap">
        <SectionHead
          index="05"
          label="Methodology"
          title="The model advises. The engine decides."
          lead="Six principles, applied in order, on every run."
        />
        <ol className="method">
          {principles.map((p) => (
            <li className="method__row" key={p.n} data-reveal-item>
              <span className="method__num t-display">{p.n}</span>
              <div className="method__body">
                <h3 className="t-h2">{p.name}</h3>
                <p className="t-lead">{p.desc}</p>
              </div>
              <span className="method__rule" aria-hidden="true" />
            </li>
          ))}
        </ol>
      </div>
    </section>
  );
}

/* ------------------------------------------------------------------ */

const stages = [
  { n: '01', name: 'Connect', desc: 'Point DREVK at a scenario family. The embedded lab exposes a restricted MCP gateway — no external targets, ever.' },
  { n: '02', name: 'Rehearse', desc: 'Run a deterministic case. The simulator drives proposals through policy and the gateway while journaling every step.' },
  { n: '03', name: 'Verify', desc: 'Inspect the trust graph, policy decisions and hash-chained evidence. Re-verify the journal anytime.' },
  { n: '04', name: 'Improve', desc: 'Compare oracle assertions across runs and feed findings back into scenario design.' },
];

function HowItWorks() {
  return (
    <section className="section section--field" id="how">
      <div className="wrap">
        <SectionHead
          index="06"
          label="How it works"
          title="Four moves. Zero surprises."
        />
        <div className="stages">
          {stages.map((s, i) => (
            <Reveal key={s.n} delay={i * 0.08} className="stages__col">
              <span className="stages__num t-display">{s.n}</span>
              <h3 className="t-h2">{s.name}</h3>
              <p className="t-lead">{s.desc}</p>
            </Reveal>
          ))}
        </div>
      </div>
    </section>
  );
}

/* ------------------------------------------------------------------ */

function Research() {
  return (
    <section className="section" id="research">
      <div className="wrap">
        <SectionHead
          index="07"
          label="Research"
          title="Measured, not marketed."
          lead="DREVK's research artefacts are public and reproducible — including the parts that did not work."
        />
        <RevealGroup className="research">
          <div className="research__item" data-reveal-item>
            <h3 className="t-h3">Diagnostic model</h3>
            <p>Qwen3.5-4B LoRA adapter trained on 1,266 oracle-verified dre-v1 records. Published with its model card and training provenance.</p>
            <a className="link" href="https://huggingface.co/shikhyy/drevk-qwen35-4b-diagnostic-lora" target="_blank" rel="noreferrer">Model card →</a>
          </div>
          <div className="research__item" data-reveal-item>
            <h3 className="t-h3">Dataset & evaluation</h3>
            <p>1,692 validated rows, family-aware splits, frozen two-case public test. Baseline harness reports schema-gated accuracy — zeros included.</p>
            <Link className="link" to="/docs">Evaluation docs →</Link>
          </div>
          <div className="research__item" data-reveal-item>
            <h3 className="t-h3">Known limitations</h3>
            <p>No served endpoint for the fine-tuned adapter; class-coverage gaps remain; all fixtures are synthetic. Stated plainly in the experiment log.</p>
            <a className="link" href="https://github.com/Shikhyy/drevk/blob/main/docs/EXPERIMENT_LOG.md" target="_blank" rel="noreferrer">Experiment log →</a>
          </div>
        </RevealGroup>
      </div>
    </section>
  );
}

/* ------------------------------------------------------------------ */

function FinalCta() {
  return (
    <section className="section section--night cta">
      <div className="wrap cta__inner">
        <Lines as="h2" className="t-section cta__title" text={'Make your next\nfailure reproducible.'} />
        <div className="cta__actions">
          <Button to="/app">Launch DREVK</Button>
          <Button to="/docs" variant="ghost">Explore the research</Button>
        </div>
        <p className="cta__fine">
          Local-first. Deterministic. Synthetic fixtures only — DREVK never scans
          or mutates external infrastructure.
        </p>
      </div>
    </section>
  );
}

export default function Landing() {
  const mainRef = useRef<HTMLElement>(null);
  useEffect(() => {
    const onHash = () => {
      if (location.hash.length > 1) {
        setTimeout(() => scrollToTarget(location.hash), 60);
      }
    };
    onHash();
    window.addEventListener('hashchange', onHash);
    return () => window.removeEventListener('hashchange', onHash);
  }, []);

  return (
    <main ref={mainRef}>
      <Hero />
      <BigIdea />
      <Proof />
      <Paths />
      <Toolkit />
      <Methodology />
      <HowItWorks />
      <Research />
      <FinalCta />
    </main>
  );
}
