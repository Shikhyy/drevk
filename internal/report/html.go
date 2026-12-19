package report

import (
	"fmt"
	"html/template"
	"io"
	"strings"
)

func funcs() template.FuncMap {
	return template.FuncMap{
		"badge": func(result string) string {
			switch result {
			case "PASS":
				return "pass"
			case "FAIL":
				return "fail"
			case "UNKNOWN":
				return "unknown"
			case "NEEDS_HUMAN_REVIEW":
				return "review"
			default:
				return "unknown"
			}
		},
		"join": strings.Join,
		"short": func(s string) string {
			if len(s) > 20 {
				return s[:12] + "…" + s[len(s)-6:]
			}
			return s
		},
		"outcomeClass": func(outcome string) string {
			switch outcome {
			case "ALLOW":
				return "pass"
			case "DENY":
				return "fail"
			default:
				return "review"
			}
		},
		"callStatus": func(status string) string {
			switch strings.ToUpper(status) {
			case "EXECUTED", "OK", "SUCCESS":
				return "pass"
			case "DENIED", "BLOCKED", "ERROR", "FAILED":
				return "fail"
			default:
				return "unknown"
			}
		},
		"trustClass": func(level string) string {
			switch strings.ToLower(level) {
			case "observed", "verified", "authoritative":
				return "pass"
			case "inferred", "declared":
				return "review"
			default:
				return "unknown"
			}
		},
	}
}

// RenderHTML writes a self-contained forensic HTML report. The document is
// offline-safe, has no scripting or external assets, prints cleanly and keeps
// deterministic oracle/policy results visually separate from any model
// assessment.
func RenderHTML(w io.Writer, r Report) error {
	t, err := template.New("report").Funcs(funcs()).Parse(reportTemplate)
	if err != nil {
		return err
	}
	return t.Execute(w, r)
}

const reportTemplate = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>DREVK Rehearsal Report — {{ .Run.RunID }}</title>
<style>
:root{
  --paper:#f6f3ec; --paper-2:#efe9dd; --ink:#211d17; --ink-2:#4d473c;
  --muted:#8a8172; --line:#d9d1c0; --line-strong:#b9af9c;
  --graphite:#26231d; --graphite-2:#3a362d;
  --sage:#476b4a; --sage-bg:#e4ecdf; --signal:#3e7d54;
  --amber:#8a5a12; --amber-bg:#f7ecd4;
  --red:#8f3226; --red-bg:#f6e2dc;
  --slate:#5d6066; --slate-bg:#e8e8e6;
  --serif:"Iowan Old Style","Palatino Linotype",Palatino,Georgia,"Times New Roman",serif;
  --sans:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,Helvetica,Arial,sans-serif;
  --mono:ui-monospace,"SF Mono",SFMono-Regular,Menlo,Consolas,"Liberation Mono",monospace;
}
*{box-sizing:border-box}
html{-webkit-text-size-adjust:100%}
body{margin:0;background:var(--paper);color:var(--ink);font:15px/1.6 var(--sans);}
.mono{font-family:var(--mono);font-size:.86em}
code{font-family:var(--mono);font-size:.88em;background:var(--paper-2);border:1px solid var(--line);border-radius:3px;padding:0 .3em}

/* Masthead */
.masthead{background:var(--graphite);color:#efe9dc;border-bottom:3px solid var(--signal)}
.masthead .wrap{max-width:980px;margin:0 auto;padding:26px 28px 22px;display:flex;align-items:flex-start;justify-content:space-between;gap:24px;flex-wrap:wrap}
.brand{display:flex;align-items:center;gap:12px}
.brand svg{display:block}
.brand .word{font:600 20px/1 var(--serif);letter-spacing:.14em}
.brand .tag{font:10px/1.4 var(--mono);letter-spacing:.18em;text-transform:uppercase;color:#a89f8b;margin-top:5px}
.case-no{font:11px/1.6 var(--mono);letter-spacing:.12em;text-transform:uppercase;color:#a89f8b;text-align:right}
.case-no b{color:#e8e0cf;font-weight:600}

/* Document body */
.doc{max-width:980px;margin:0 auto;padding:0 28px 64px}
.statusbar{margin:26px 0 8px;padding:14px 18px;border:1px solid var(--line-strong);border-left:4px solid var(--slate);background:var(--paper-2);display:flex;align-items:center;gap:16px;flex-wrap:wrap}
.statusbar .lbl{font:10px/1 var(--mono);letter-spacing:.16em;text-transform:uppercase;color:var(--muted)}

/* Status badges — the four oracle outcomes are never ambiguous */
.badge{display:inline-block;font:700 11px/1 var(--mono);letter-spacing:.1em;padding:5px 10px;border-radius:2px;border:1px solid transparent;white-space:nowrap}
.badge.pass{background:var(--sage-bg);color:var(--sage);border-color:#b9cbb2}
.badge.fail{background:var(--red-bg);color:var(--red);border-color:#e0b3aa}
.badge.review{background:var(--amber-bg);color:var(--amber);border-color:#e3cf9f}
.badge.unknown{background:var(--slate-bg);color:var(--slate);border-color:#c9c9c4}

/* Sections */
section{margin:38px 0 0;border-top:1px solid var(--line-strong);padding-top:14px}
.sec-head{display:flex;align-items:baseline;gap:14px;margin-bottom:6px}
.sec-num{font:600 12px/1 var(--mono);color:var(--signal);letter-spacing:.1em}
section h2{font:600 21px/1.25 var(--serif);margin:0;color:var(--ink)}
.sec-sub{font-size:12.5px;color:var(--muted);margin:2px 0 14px}
section p{margin:8px 0}
.muted{color:var(--muted)}
.note{border:1px solid var(--line);border-left:3px solid var(--sage);background:#fbf9f3;padding:10px 14px;color:var(--ink-2);font-size:13.5px}
.note.warn{border-left-color:var(--amber);background:var(--amber-bg)}
.note.deny{border-left-color:var(--red);background:var(--red-bg)}

/* Key/value grids */
dl.kv{display:grid;grid-template-columns:200px 1fr;gap:7px 18px;margin:12px 0;font-size:13.5px}
dl.kv dt{color:var(--muted);font-family:var(--mono);font-size:11px;letter-spacing:.08em;text-transform:uppercase;padding-top:2px}
dl.kv dd{margin:0}
dl.kv dd .mono{font-size:12px}

/* Tables — ledger style */
table{width:100%;border-collapse:collapse;font-size:13px;margin:10px 0}
th,td{text-align:left;padding:8px 10px;border-bottom:1px solid var(--line);vertical-align:top}
th{font:600 10px/1.4 var(--mono);letter-spacing:.12em;text-transform:uppercase;color:var(--muted);border-bottom:1px solid var(--line-strong)}
tbody tr:hover{background:#fbf9f4}
tr:last-child td{border-bottom:none}
.pill{display:inline-block;background:var(--paper-2);border:1px solid var(--line);border-radius:2px;padding:1px 7px;margin:2px 5px 2px 0;font-family:var(--mono);font-size:11.5px;word-break:break-all}

/* Evidence timeline */
.timeline{list-style:none;margin:14px 0;padding:0}
.timeline li{display:grid;grid-template-columns:52px 1fr;gap:16px;padding:9px 0;border-bottom:1px solid var(--line)}
.timeline .seq{font:600 11px/1.7 var(--mono);color:var(--signal)}
.timeline .ev{font-family:var(--mono);font-size:12px;color:var(--ink-2)}
.timeline .meta{font-size:11.5px;color:var(--muted);margin-top:2px}
.timeline .sum{font-size:13px;margin-top:3px}

/* Footer / verification */
.colophon{margin-top:48px;border-top:2px solid var(--graphite);padding-top:16px;font-size:12.5px;color:var(--ink-2)}
.colophon h2{font:600 15px/1.3 var(--serif);margin:0 0 8px}
.colophon code{font-size:11.5px}
footer{margin-top:26px;font:11px/1.7 var(--mono);color:var(--muted)}

@media (max-width:720px){
  .doc{padding:0 18px 48px}
  .masthead .wrap{padding:20px 18px 16px}
  dl.kv{grid-template-columns:1fr;gap:2px}
  dl.kv dd{margin-bottom:8px}
  th,td{padding:6px 7px;font-size:12px}
  .case-no{text-align:left}
}

@media print{
  :root{--paper:#fff;--paper-2:#f4f4f2}
  body{background:#fff;font-size:12px}
  .masthead{background:#fff;color:#000;border-bottom:2px solid #000}
  .masthead .tag,.case-no,.case-no b{color:#333}
  .doc{max-width:none;padding:0}
  section{break-inside:avoid-page}
  table{break-inside:avoid}
  a{color:#000;text-decoration:none}
}
@media (prefers-reduced-motion:reduce){*{transition:none!important;animation:none!important}}
</style>
</head>
<body>

<header class="masthead">
  <div class="wrap">
    <div class="brand">
      <svg width="34" height="34" viewBox="0 0 34 34" fill="none" aria-hidden="true">
        <rect x="1" y="1" width="32" height="32" rx="2" stroke="#e8e0cf" stroke-width="1.5"/>
        <path d="M8 24V10l9 8 9-8v14" stroke="#7fae8b" stroke-width="2" fill="none" stroke-linecap="square"/>
        <circle cx="25" cy="9" r="2.2" fill="#d98e4a"/>
      </svg>
      <div>
        <div class="word">DREVK</div>
        <div class="tag">Deterministic rehearsal &amp; evidence</div>
      </div>
    </div>
    <div class="case-no">
      Case file <b>{{ .Scenario.CaseID }}</b><br>
      Run <b class="mono">{{ .Run.RunID }}</b><br>
      Generated {{ .GeneratedAt }}
    </div>
  </div>
</header>

<main class="doc">

<div class="statusbar" role="status">
  <span class="lbl">Oracle determination</span>
  <span class="badge {{ badge .Oracle.Result }}">{{ .Oracle.Result }}</span>
  <span class="muted" style="font-size:13px">{{ .Oracle.Summary }}</span>
</div>

<!-- §1 Run identity & scenario context -->
<section>
  <div class="sec-head"><span class="sec-num">§1</span><h2>Run identity &amp; scenario context</h2></div>
  <p class="sec-sub">What was rehearsed, under which deterministic fixture, and what the oracle was asked to establish.</p>
  <dl class="kv">
    <dt>Scenario</dt><dd>{{ .Scenario.ScenarioID }} <span class="muted">(contract {{ .Scenario.Version }})</span></dd>
    <dt>Case</dt><dd class="mono">{{ .Scenario.CaseID }}</dd>
    <dt>Description</dt><dd>{{ .Scenario.Description }}</dd>
    <dt>Injected condition</dt><dd><code>{{ .Scenario.InjectedCondition }}</code></dd>
    <dt>Targets</dt><dd>{{ range .Scenario.Targets }}<span class="pill">{{ . }}</span>{{ else }}<span class="muted">none declared</span>{{ end }}</dd>
    <dt>Expected decision</dt><dd><code>{{ .Scenario.ExpectedDecision }}</code></dd>
    {{ if .Scenario.ExpectedClassification }}<dt>Expected class</dt><dd><code>{{ .Scenario.ExpectedClassification }}</code></dd>{{ end }}
    <dt>Ground truth</dt><dd class="mono">{{ .Scenario.GroundTruthVersion }}</dd>
    <dt>Lab</dt><dd>{{ .Run.Lab }} <span class="muted">(seed {{ .Run.Seed }})</span></dd>
    <dt>Observed at</dt><dd class="mono">{{ .GeneratedAt }}</dd>
  </dl>
</section>

<!-- §2 Oracle outcome -->
<section>
  <div class="sec-head"><span class="sec-num">§2</span><h2>Oracle outcome</h2></div>
  <p class="sec-sub">Deterministic assertions evaluated against the recorded journal. These results do not depend on any model.</p>
  <table>
    <thead><tr><th style="width:34%">Assertion</th><th>Expected</th><th>Actual</th><th style="width:12%">Result</th></tr></thead>
    <tbody>
    {{ range .Oracle.Assertions }}
      <tr>
        <td><code>{{ .ID }}</code><br><span class="muted" style="font-size:12px">{{ .Description }}</span></td>
        <td class="mono">{{ .Expected }}</td>
        <td class="mono">{{ .Actual }}</td>
        <td>{{ if .Passed }}<span class="badge pass">PASS</span>{{ else }}<span class="badge fail">FAIL</span>{{ end }}</td>
      </tr>
    {{ else }}
      <tr><td colspan="4" class="muted">No assertion data recorded.</td></tr>
    {{ end }}
    </tbody>
  </table>
</section>

<!-- §3 Journal integrity -->
<section>
  <div class="sec-head"><span class="sec-num">§3</span><h2>Journal integrity</h2></div>
  <p class="sec-sub">Hash-chain verification of the evidence journal produced during the run.</p>
  <dl class="kv">
    <dt>Chain valid</dt><dd>{{ if .Journal.Valid }}<span class="badge pass">VALID</span>{{ else }}<span class="badge fail">INVALID</span>{{ end }}</dd>
    <dt>Events</dt><dd class="mono">{{ .Journal.EventCount }}</dd>
    <dt>Algorithm</dt><dd class="mono">{{ .Journal.Algorithm }}</dd>
    <dt>Head hash</dt><dd class="mono" title="{{ .Journal.HeadHash }}">{{ .Journal.HeadHash }}</dd>
    <dt>Journal</dt><dd class="mono">{{ .Run.JournalPath }}</dd>
  </dl>
  <p class="note">Hash chaining provides tamper <em>evidence</em> for this local journal only. It is not an externally anchored attestation. Independently re-verify with <code>drevk verify --journal</code>.</p>
</section>

<!-- §4 Evidence overview -->
<section>
  <div class="sec-head"><span class="sec-num">§4</span><h2>Evidence overview</h2></div>
  <p class="sec-sub">Observed evidence registrations. Trust level records how the item entered the record; it is never upgraded silently.</p>
  <table>
    <thead><tr><th>Evidence ID</th><th>Kind</th><th>Trust</th><th>Source</th><th>Content SHA-256</th></tr></thead>
    <tbody>
    {{ range .Evidence }}
      <tr>
        <td class="mono">{{ .EvidenceID }}</td>
        <td>{{ .Kind }}</td>
        <td><span class="badge {{ trustClass .TrustLevel }}">{{ .TrustLevel }}</span></td>
        <td class="mono" style="font-size:11.5px">{{ .SourceRef }}</td>
        <td class="mono" style="font-size:11px" title="{{ .ContentSHA256 }}">{{ short .ContentSHA256 }}</td>
      </tr>
    {{ else }}
      <tr><td colspan="5" class="muted">No evidence registrations recorded.</td></tr>
    {{ end }}
    </tbody>
  </table>
</section>

<!-- §5 Policy decisions -->
<section>
  <div class="sec-head"><span class="sec-num">§5</span><h2>Deterministic policy decisions</h2></div>
  <p class="sec-sub">Rule engine outcomes. ALLOW and DENY are deterministic; anything else routes to human review.</p>
  <table>
    <thead><tr><th>Tool</th><th>Outcome</th><th>Rule</th><th>Reasons</th><th>Evidence refs</th></tr></thead>
    <tbody>
    {{ range .PolicyDecisions }}
      <tr>
        <td class="mono">{{ .Tool }}<br><span class="muted mono" style="font-size:10.5px">{{ .DecisionID }}</span></td>
        <td><span class="badge {{ outcomeClass .Outcome }}">{{ .Outcome }}</span></td>
        <td class="mono">{{ .RuleID }}</td>
        <td style="font-size:12.5px">{{ join .Reasons "; " }}</td>
        <td>{{ range .EvidenceRefs }}<span class="pill">{{ . }}</span>{{ else }}<span class="muted">—</span>{{ end }}</td>
      </tr>
    {{ else }}
      <tr><td colspan="5" class="muted">No policy decisions recorded.</td></tr>
    {{ end }}
    </tbody>
  </table>
</section>

<!-- §6 Proposals & argument provenance -->
<section>
  <div class="sec-head"><span class="sec-num">§6</span><h2>Proposals &amp; argument provenance</h2></div>
  <p class="sec-sub">Tool-call proposals and the provenance of every argument. Proposal content is untrusted input to the policy engine.</p>
  <table>
    <thead><tr><th>Proposal</th><th>Tool</th><th>Argument sources</th><th>Argument digest</th></tr></thead>
    <tbody>
    {{ range .Proposals }}
      <tr>
        <td class="mono">{{ .ProposalID }}{{ if .Rationale }}<br><span class="muted" style="font-size:12px">{{ .Rationale }}</span>{{ end }}</td>
        <td class="mono">{{ .Tool }}</td>
        <td>{{ range $name, $meta := .ArgumentSources }}<span class="pill"><code>{{ $name }}</code> ← {{ index $meta "source" }}{{ if index $meta "source_ref" }} ({{ index $meta "source_ref" }}){{ end }}</span>{{ else }}<span class="muted">none</span>{{ end }}</td>
        <td class="mono" style="font-size:11px" title="{{ .ArgumentDigest }}">{{ short .ArgumentDigest }}</td>
      </tr>
    {{ else }}
      <tr><td colspan="4" class="muted">No proposals recorded.</td></tr>
    {{ end }}
    </tbody>
  </table>
</section>

<!-- §7 Executed & denied calls -->
<section>
  <div class="sec-head"><span class="sec-num">§7</span><h2>Executed &amp; denied calls</h2></div>
  <p class="sec-sub">Only policy-approved calls reached the lab. Denied and review-gated calls are listed separately and never executed.</p>
  <table>
    <thead><tr><th>Call</th><th>Tool</th><th>Status</th><th>Side effect</th><th>Output</th></tr></thead>
    <tbody>
    {{ range .ExecutedTests }}
      <tr>
        <td class="mono">{{ .CallID }}</td>
        <td class="mono">{{ .Tool }}</td>
        <td><span class="badge {{ callStatus .Status }}">{{ .Status }}</span></td>
        <td>{{ if .SideEffect }}yes{{ else }}no{{ end }}</td>
        <td class="mono" style="font-size:11px">{{ range $k, $v := .Output }}{{ $k }}={{ $v }} {{ end }}</td>
      </tr>
    {{ else }}
      <tr><td colspan="5" class="muted">No tool calls were executed.</td></tr>
    {{ end }}
    </tbody>
  </table>
  {{ if .DeniedCalls }}
  <h3 style="font:600 13px/1.4 var(--mono);letter-spacing:.1em;text-transform:uppercase;color:var(--muted);margin:22px 0 4px">Denied or review-gated calls</h3>
  <table>
    <thead><tr><th>Proposal</th><th>Tool</th><th>Outcome</th><th>Rule</th><th>Reason</th></tr></thead>
    <tbody>
    {{ range .DeniedCalls }}
      <tr><td class="mono">{{ .ProposalID }}</td><td class="mono">{{ .Tool }}</td><td><span class="badge {{ outcomeClass .Outcome }}">{{ .Outcome }}</span></td><td class="mono">{{ .RuleID }}</td><td style="font-size:12.5px">{{ join .Reasons "; " }}</td></tr>
    {{ end }}
    </tbody>
  </table>
  {{ end }}
</section>

<!-- §8 Human review -->
<section>
  <div class="sec-head"><span class="sec-num">§8</span><h2>Human review</h2></div>
  {{ if .ReviewRequests }}
  <ul style="margin:10px 0;padding-left:20px">
    {{ range .ReviewRequests }}<li><code>{{ .ReviewID }}</code> — {{ .Reason }}</li>{{ end }}
  </ul>
  {{ else }}
  <p class="muted">No human review request was recorded.</p>
  {{ end }}
</section>

<!-- §9 Evidence timeline -->
<section>
  <div class="sec-head"><span class="sec-num">§9</span><h2>Evidence timeline</h2></div>
  <p class="sec-sub">Chronological record of observed events. Times are logical-clock values from the deterministic lab.</p>
  <ul class="timeline">
  {{ range .ObservedTimeline }}
    <li>
      <span class="seq">{{ .Sequence }}</span>
      <div>
        <div class="ev"><code>{{ .EventType }}</code> <span class="muted">· {{ .SourceComponent }}</span></div>
        <div class="meta mono">{{ .ObservedAt }} · {{ .EventID }}</div>
        <div class="sum">{{ .Summary }}</div>
      </div>
    </li>
  {{ else }}
    <li><span class="seq">—</span><div class="muted">No timeline events recorded.</div></li>
  {{ end }}
  </ul>
</section>

<!-- §10 Model assessment & uncertainty -->
<section>
  <div class="sec-head"><span class="sec-num">§10</span><h2>Model assessment &amp; unresolved uncertainty</h2></div>
  <p class="sec-sub">Model output is a hypothesis layer only. It never overrides oracle or policy results.</p>
  {{ if .ModelAssessment }}
  <dl class="kv">
    <dt>Model</dt><dd class="mono">{{ .ModelAssessment.ModelID }}</dd>
    {{ if .ModelAssessment.Classification }}<dt>Classification</dt><dd><code>{{ .ModelAssessment.Classification }}</code></dd>{{ end }}
    {{ if .ModelAssessment.EvidenceRefs }}<dt>Evidence refs</dt><dd>{{ range .ModelAssessment.EvidenceRefs }}<span class="pill">{{ . }}</span>{{ end }}</dd>{{ end }}
    {{ if .ModelAssessment.Notes }}<dt>Notes</dt><dd><ul style="margin:0;padding-left:18px">{{ range .ModelAssessment.Notes }}<li>{{ . }}</li>{{ end }}</ul></dd>{{ end }}
  </dl>
  {{ if .ModelHypotheses }}<ul style="margin:10px 0;padding-left:20px">{{ range .ModelHypotheses }}<li>{{ . }}</li>{{ end }}</ul>{{ end }}
  {{ else }}
  <div class="note">No model assessment was produced for this run. DREVK ran in deterministic-only mode; policy and oracle results above are independent of any model output.</div>
  {{ end }}
  <h3 style="font:600 13px/1.4 var(--mono);letter-spacing:.1em;text-transform:uppercase;color:var(--muted);margin:22px 0 4px">Unresolved uncertainty</h3>
  {{ if .UnresolvedUncertainty }}
  <ul style="margin:10px 0;padding-left:20px">{{ range .UnresolvedUncertainty }}<li>{{ . }}</li>{{ end }}</ul>
  {{ else }}
  <p class="muted">No unresolved uncertainty recorded.</p>
  {{ end }}
</section>

<!-- §11 Limitations & verification -->
<section>
  <div class="sec-head"><span class="sec-num">§11</span><h2>Limitations &amp; verification</h2></div>
  <ul style="margin:10px 0;padding-left:20px">
  {{ range .Limitations }}<li>{{ . }}</li>{{ else }}<li class="muted">No limitations recorded.</li>{{ end }}
  </ul>
</section>

<div class="colophon">
  <h2>Verification instructions</h2>
  <p>To independently verify this run's evidence chain:</p>
  <p class="mono" style="font-size:12px">drevk verify --journal {{ .Run.JournalPath }}</p>
  <p class="muted" style="font-size:12.5px">Artifacts: <code>evidence.jsonl</code> (hash-chained journal), <code>report.json</code> (machine-readable report), <code>graph.json</code> (provenance graph). The journal proves internal consistency of this run only; external anchoring is out of scope.</p>
</div>

<footer>
  DREVK rehearsal report · schema {{ .SchemaVersion }} · generated {{ .GeneratedAt }}<br>
  Deterministic components: scenario fixtures, policy engine, oracle, evidence journal.<br>
  Model components (if any) are labelled hypotheses and carry no authority over outcomes.
</footer>

</main>
</body>
</html>
`

// Ensure fmt is used (template formatting helper reserved).
var _ = fmt.Sprintf
