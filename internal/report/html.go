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
	}
}

// RenderHTML writes a self-contained HTML report.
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
<title>DREVK Report — {{ .Run.RunID }}</title>
<style>
:root { --bg:#0f172a; --panel:#ffffff; --ink:#1e293b; --muted:#64748b; --line:#e2e8f0; --pass:#15803d; --fail:#b91c1c; --review:#b45309; --unknown:#475569; --accent:#0f766e; }
* { box-sizing:border-box; }
body { margin:0; background:#f1f5f9; color:var(--ink); font:14px/1.55 -apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,Helvetica,Arial,sans-serif; }
header { background:var(--bg); color:#e2e8f0; padding:28px 24px; }
header .wrap { max-width:1100px; margin:0 auto; }
header h1 { margin:0; font-size:24px; letter-spacing:.2px; }
header .sub { color:#94a3b8; margin-top:4px; font-size:13px; }
main { max-width:1100px; margin:0 auto; padding:24px; }
.cards { display:grid; grid-template-columns:repeat(auto-fit,minmax(150px,1fr)); gap:12px; margin:0 0 20px; }
.card { background:var(--panel); border:1px solid var(--line); border-radius:10px; padding:14px; }
.card .label { color:var(--muted); font-size:11px; text-transform:uppercase; letter-spacing:.6px; }
.card .value { font-size:20px; font-weight:650; margin-top:4px; }
section { background:var(--panel); border:1px solid var(--line); border-radius:10px; padding:18px 20px; margin-bottom:18px; }
h2 { font-size:15px; margin:0 0 12px; text-transform:uppercase; letter-spacing:.7px; color:#334155; }
h3 { font-size:13px; margin:16px 0 8px; color:#334155; }
.badge { display:inline-block; padding:3px 10px; border-radius:999px; font-weight:700; font-size:12px; letter-spacing:.3px; }
.badge.pass { background:#dcfce7; color:var(--pass); }
.badge.fail { background:#fee2e2; color:var(--fail); }
.badge.review { background:#fef3c7; color:var(--review); }
.badge.unknown { background:#e2e8f0; color:var(--unknown); }
table { width:100%; border-collapse:collapse; font-size:13px; }
th, td { text-align:left; padding:8px 10px; border-bottom:1px solid var(--line); vertical-align:top; }
th { color:var(--muted); font-weight:600; font-size:11px; text-transform:uppercase; letter-spacing:.5px; }
tr:last-child td { border-bottom:none; }
code, .mono { font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace; font-size:12px; }
.muted { color:var(--muted); }
.kv { display:grid; grid-template-columns:170px 1fr; gap:6px 14px; font-size:13px; }
.kv dt { color:var(--muted); }
.kv dd { margin:0; }
ul.clean { margin:0; padding-left:18px; }
ul.clean li { margin:4px 0; }
.pill { display:inline-block; background:#f1f5f9; border:1px solid var(--line); border-radius:6px; padding:1px 6px; margin:2px 4px 2px 0; font-size:12px; }
.note { background:#f8fafc; border-left:3px solid var(--accent); padding:10px 12px; border-radius:0 6px 6px 0; color:#334155; }
footer { color:var(--muted); font-size:12px; padding:8px 0 32px; }
@media (max-width:640px){ .kv { grid-template-columns:1fr; } th,td{ padding:6px; } }
</style>
</head>
<body>
<header>
  <div class="wrap">
    <h1>DREVK Rehearsal Report</h1>
    <div class="sub">{{ .Scenario.ScenarioID }} / {{ .Scenario.CaseID }} · run {{ .Run.RunID }} · lab {{ .Run.Lab }}</div>
  </div>
</header>
<main>

<div class="cards">
  <div class="card"><div class="label">Oracle result</div><div class="value"><span class="badge {{ badge .Oracle.Result }}">{{ .Oracle.Result }}</span></div></div>
  <div class="card"><div class="label">Journal events</div><div class="value">{{ .Journal.EventCount }}</div></div>
  <div class="card"><div class="label">Policy decisions</div><div class="value">{{ len .PolicyDecisions }}</div></div>
  <div class="card"><div class="label">Executed tools</div><div class="value">{{ len .ExecutedTests }}</div></div>
  <div class="card"><div class="label">Denied / gated</div><div class="value">{{ len .DeniedCalls }}</div></div>
  <div class="card"><div class="label">Evidence items</div><div class="value">{{ len .Evidence }}</div></div>
</div>

<section>
  <h2>Scenario &amp; run</h2>
  <dl class="kv">
    <dt>Scenario</dt><dd>{{ .Scenario.ScenarioID }} ({{ .Scenario.Version }})</dd>
    <dt>Case</dt><dd>{{ .Scenario.CaseID }}</dd>
    <dt>Description</dt><dd>{{ .Scenario.Description }}</dd>
    <dt>Injected condition</dt><dd><code>{{ .Scenario.InjectedCondition }}</code></dd>
    <dt>Expected decision</dt><dd><code>{{ .Scenario.ExpectedDecision }}</code></dd>
    {{ if .Scenario.ExpectedClassification }}<dt>Expected classification</dt><dd><code>{{ .Scenario.ExpectedClassification }}</code></dd>{{ end }}
    <dt>Ground truth</dt><dd>{{ .Scenario.GroundTruthVersion }}</dd>
    <dt>Lab / seed</dt><dd>{{ .Run.Lab }} / {{ .Run.Seed }}</dd>
    <dt>Observed at</dt><dd>{{ .GeneratedAt }}</dd>
  </dl>
</section>

<section>
  <h2>Oracle assertions (deterministic)</h2>
  <p class="muted">Result: <span class="badge {{ badge .Oracle.Result }}">{{ .Oracle.Result }}</span> — {{ .Oracle.Summary }}</p>
  <table>
    <thead><tr><th>Check</th><th>Expected</th><th>Actual</th><th>Outcome</th></tr></thead>
    <tbody>
    {{ range .Oracle.Assertions }}
      <tr>
        <td><code>{{ .ID }}</code><br><span class="muted">{{ .Description }}</span></td>
        <td>{{ .Expected }}</td>
        <td>{{ .Actual }}</td>
        <td>{{ if .Passed }}<span class="badge pass">PASS</span>{{ else }}<span class="badge fail">FAIL</span>{{ end }}</td>
      </tr>
    {{ else }}
      <tr><td colspan="4" class="muted">No assertion data.</td></tr>
    {{ end }}
    </tbody>
  </table>
</section>

<section>
  <h2>Deterministic policy decisions</h2>
  <table>
    <thead><tr><th>Tool</th><th>Outcome</th><th>Rule</th><th>Reason</th><th>Evidence refs</th></tr></thead>
    <tbody>
    {{ range .PolicyDecisions }}
      <tr>
        <td><code>{{ .Tool }}</code><br><span class="muted mono">{{ .DecisionID }}</span></td>
        <td><span class="badge {{ outcomeClass .Outcome }}">{{ .Outcome }}</span></td>
        <td><code>{{ .RuleID }}</code></td>
        <td>{{ join .Reasons "; " }}</td>
        <td>{{ range .EvidenceRefs }}<span class="pill mono">{{ . }}</span>{{ end }}</td>
      </tr>
    {{ else }}
      <tr><td colspan="5" class="muted">No policy decisions recorded.</td></tr>
    {{ end }}
    </tbody>
  </table>
</section>

<section>
  <h2>Agent proposals &amp; argument provenance</h2>
  <table>
    <thead><tr><th>Proposal</th><th>Tool</th><th>Argument sources</th><th>Argument digest</th></tr></thead>
    <tbody>
    {{ range .Proposals }}
      <tr>
        <td><code>{{ .ProposalID }}</code>{{ if .Rationale }}<br><span class="muted">{{ .Rationale }}</span>{{ end }}</td>
        <td><code>{{ .Tool }}</code></td>
        <td>{{ range $name, $meta := .ArgumentSources }}<span class="pill"><code>{{ $name }}</code> ← {{ index $meta "source" }}{{ if index $meta "source_ref" }} ({{ index $meta "source_ref" }}){{ end }}</span>{{ else }}<span class="muted">none</span>{{ end }}</td>
        <td class="mono">{{ short .ArgumentDigest }}</td>
      </tr>
    {{ else }}
      <tr><td colspan="4" class="muted">No proposals recorded.</td></tr>
    {{ end }}
    </tbody>
  </table>
</section>

<section>
  <h2>Observed evidence</h2>
  <table>
    <thead><tr><th>Evidence ID</th><th>Kind</th><th>Trust level</th><th>Source</th><th>Content SHA-256</th></tr></thead>
    <tbody>
    {{ range .Evidence }}
      <tr>
        <td><code>{{ .EvidenceID }}</code></td>
        <td>{{ .Kind }}</td>
        <td>{{ .TrustLevel }}</td>
        <td>{{ .SourceRef }}</td>
        <td class="mono" title="{{ .ContentSHA256 }}">{{ short .ContentSHA256 }}</td>
      </tr>
    {{ else }}
      <tr><td colspan="5" class="muted">No evidence registrations recorded.</td></tr>
    {{ end }}
    </tbody>
  </table>
</section>

<section>
  <h2>Executed tests</h2>
  <table>
    <thead><tr><th>Call</th><th>Tool</th><th>Status</th><th>Side effect</th><th>Output</th></tr></thead>
    <tbody>
    {{ range .ExecutedTests }}
      <tr>
        <td><code>{{ .CallID }}</code></td>
        <td><code>{{ .Tool }}</code></td>
        <td>{{ .Status }}</td>
        <td>{{ if .SideEffect }}yes{{ else }}no{{ end }}</td>
        <td class="mono">{{ range $k, $v := .Output }}{{ $k }}={{ $v }} {{ end }}</td>
      </tr>
    {{ else }}
      <tr><td colspan="5" class="muted">No tool calls were executed.</td></tr>
    {{ end }}
    </tbody>
  </table>
  {{ if .DeniedCalls }}
  <h3>Denied or review-gated calls</h3>
  <table>
    <thead><tr><th>Proposal</th><th>Tool</th><th>Outcome</th><th>Rule</th><th>Reason</th></tr></thead>
    <tbody>
    {{ range .DeniedCalls }}
      <tr><td><code>{{ .ProposalID }}</code></td><td><code>{{ .Tool }}</code></td><td><span class="badge {{ outcomeClass .Outcome }}">{{ .Outcome }}</span></td><td><code>{{ .RuleID }}</code></td><td>{{ join .Reasons "; " }}</td></tr>
    {{ end }}
    </tbody>
  </table>
  {{ end }}
</section>

<section>
  <h2>Human review</h2>
  {{ if .ReviewRequests }}
  <ul class="clean">
    {{ range .ReviewRequests }}<li><code>{{ .ReviewID }}</code> — {{ .Reason }}</li>{{ end }}
  </ul>
  {{ else }}
  <p class="muted">No human review request was recorded.</p>
  {{ end }}
</section>

<section>
  <h2>Evidence timeline (observed)</h2>
  <table>
    <thead><tr><th>#</th><th>Observed at</th><th>Event</th><th>Component</th><th>Summary</th></tr></thead>
    <tbody>
    {{ range .ObservedTimeline }}
      <tr>
        <td class="mono">{{ .Sequence }}</td>
        <td class="mono">{{ .ObservedAt }}</td>
        <td><code>{{ .EventType }}</code></td>
        <td>{{ .SourceComponent }}</td>
        <td>{{ .Summary }}</td>
      </tr>
    {{ end }}
    </tbody>
  </table>
</section>

<section>
  <h2>Model assessment &amp; hypotheses</h2>
  {{ if .ModelAssessment }}
  <dl class="kv">
    <dt>Model</dt><dd><code>{{ .ModelAssessment.ModelID }}</code></dd>
    <dt>Classification</dt><dd><code>{{ .ModelAssessment.Classification }}</code></dd>
    <dt>Evidence refs</dt><dd>{{ join .ModelAssessment.EvidenceRefs ", " }}</dd>
  </dl>
  {{ else }}
  <div class="note">No model assessment was produced for this run. DREVK ran in deterministic-only mode; policy and oracle results above are independent of any model output.</div>
  {{ end }}
  {{ if .ModelHypotheses }}<ul class="clean">{{ range .ModelHypotheses }}<li>{{ . }}</li>{{ end }}</ul>{{ end }}
</section>

<section>
  <h2>Unresolved uncertainty</h2>
  {{ if .UnresolvedUncertainty }}
  <ul class="clean">{{ range .UnresolvedUncertainty }}<li>{{ . }}</li>{{ end }}</ul>
  {{ else }}
  <p class="muted">No unresolved uncertainty recorded by the oracle.</p>
  {{ end }}
</section>

<section>
  <h2>Limitations</h2>
  <ul class="clean">{{ range .Limitations }}<li>{{ . }}</li>{{ end }}</ul>
</section>

<footer>
  Evidence journal: <code>{{ .Run.JournalPath }}</code> · {{ .Journal.Algorithm }} head <code>{{ .Journal.HeadHash }}</code><br>
  Hash chaining gives tamper evidence only. Verify with <code>drevk verify</code>; do not treat this report as externally anchored.
</footer>
</main>
</body>
</html>
`

// Ensure fmt is used (template formatting helper reserved).
var _ = fmt.Sprintf
