import { useEffect, useMemo, useState } from 'react';
import { ReactFlow, Background, Controls, MiniMap, type Node, type Edge } from '@xyflow/react';
import '@xyflow/react/dist/base.css';
import '@xyflow/react/dist/style.css';
import { api, type Graph, type GraphNode, type RunSummary } from '../../lib/api';
import { Status } from '../../components/ui';

const TYPE_COLORS: Record<string, string> = {
  agent: '#2f6fed', tool: '#7c5cf0', identity: '#0e9f6e', artifact: '#b7791f',
  provider: '#4b5563', service: '#0e7490', policy: '#be123c', endpoint: '#475569',
  backup: '#15803d', recovery: '#a16207', default: '#334155',
};

function nodeStyle(n: GraphNode) {
  const c = TYPE_COLORS[n.type] ?? TYPE_COLORS.default;
  return {
    background: '#fff', border: `1.5px solid ${c}`, borderRadius: 10,
    padding: '8px 12px', fontSize: 12, color: '#111827', minWidth: 120,
    boxShadow: n.status === 'observed' ? '0 0 0 1px rgba(15,118,110,.15)' : 'none',
  };
}

// Deterministic layered layout: group by node type into columns.
function layout(nodes: GraphNode[]): Node[] {
  const cols = new Map<string, GraphNode[]>();
  for (const n of nodes) {
    const k = cols.has(n.type) ? n.type : 'default';
    if (!cols.has(k)) cols.set(k, []);
    cols.get(k)!.push(n);
  }
  const order = ['agent', 'identity', 'tool', 'artifact', 'service', 'provider', 'policy', 'endpoint', 'backup', 'recovery', 'default'];
  const keys = [...cols.keys()].sort((a, b) => (order.indexOf(a) + 1 || 99) - (order.indexOf(b) + 1 || 99));
  const out: Node[] = [];
  keys.forEach((k, ci) => {
    cols.get(k)!.forEach((n, ri) => {
      out.push({
        id: n.id, position: { x: 40 + ci * 230, y: 60 + ri * 90 },
        data: { label: `${n.name}\n${n.type}${n.status ? ` · ${n.status}` : ''}` },
        style: nodeStyle(n),
      });
    });
  });
  return out;
}

export function GraphView() {
  const [runs, setRuns] = useState<RunSummary[]>([]);
  const [runId, setRunId] = useState('');
  const [graph, setGraph] = useState<Graph | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [selected, setSelected] = useState<GraphNode | null>(null);

  useEffect(() => {
    api.rehearsals().then((r) => {
      setRuns(r.runs);
      if (r.runs.length && !runId) setRunId(r.runs[0].run_id);
    }).catch(() => {});
  }, []);

  useEffect(() => {
    if (!runId) return;
    setErr(null); setGraph(null); setSelected(null);
    api.rehearsalGraph(runId).then(setGraph).catch((e) => setErr(e.message));
  }, [runId]);

  const { nodes, edges } = useMemo(() => {
    if (!graph) return { nodes: [] as Node[], edges: [] as Edge[] };
    const edges: Edge[] = graph.edges.map((e) => ({
      id: e.edge_id,
      source: e.source_node,
      target: e.target_node,
      label: `${e.relationship}${e.inferred ? ' (inferred)' : ''}`,
      animated: e.inferred === true,
      style: {
        stroke: e.status === 'observed' ? '#0e7490' : e.inferred ? '#b7791f' : '#94a3b8',
        strokeDasharray: e.inferred ? '6 4' : undefined,
        strokeWidth: 1.5,
      },
      labelStyle: { fontSize: 10, fill: '#475569' },
      labelBgStyle: { fill: '#fff' },
    }));
    return { nodes: layout(graph.nodes), edges };
  }, [graph]);

  const observed = graph?.edges.filter((e) => e.status === 'observed').length ?? 0;
  const inferred = graph?.edges.filter((e) => e.inferred).length ?? 0;

  return (
    <div className="page page--graph">
      <header className="page__head">
        <p className="t-meta page__kicker">Trust graph</p>
        <h1 className="t-h2 page__title">Dependency graph</h1>
        <p className="page__sub">
          Typed nodes and relationships emitted by the rehearsal engine. Dashed amber
          edges are inferred; solid teal edges are observed. Selection shows provenance.
        </p>
      </header>

      <div className="graph-bar">
        <label className="setup__label" htmlFor="graph-run">Rehearsal run</label>
        <select id="graph-run" className="setup__select" value={runId} onChange={(e) => setRunId(e.target.value)}>
          {runs.length === 0 && <option value="">No runs recorded</option>}
          {runs.map((r) => <option key={r.run_id} value={r.run_id}>{r.run_id} — {r.case_id}</option>)}
        </select>
        {graph && (
          <p className="t-mono graph-bar__stats">
            {graph.nodes.length} nodes · {graph.edges.length} edges · {observed} observed · {inferred} inferred
            {graph.warnings && graph.warnings.length > 0 && ` · ${graph.warnings.length} warnings`}
          </p>
        )}
      </div>

      {err && <div className="notice notice--fail">{err}</div>}
      {!runId && !err && <div className="notice">Run a rehearsal first — the graph is built from run artifacts.</div>}

      {graph && (
        <div className="graph-wrap">
          <div className="graph-canvas">
            <ReactFlow
              nodes={nodes}
              edges={edges}
              fitView
              minZoom={0.2}
              nodesDraggable
              onNodeClick={(_, n) => {
                const src = graph.nodes.find((x) => x.id === n.id);
                setSelected(src ?? null);
              }}
              onPaneClick={() => setSelected(null)}
              proOptions={{ hideAttribution: false }}
            >
              <Background gap={22} size={1} color="#d7dde5" />
              <Controls />
              <MiniMap pannable zoomable />
            </ReactFlow>
          </div>
          <aside className="graph-detail">
            {selected ? (
              <>
                <p className="t-meta">Selected node</p>
                <h2 className="t-h3">{selected.name}</h2>
                <dl className="kv">
                  <div><dt>Type</dt><dd className="t-mono">{selected.type}</dd></div>
                  <div><dt>Status</dt><dd><Status kind={selected.status === 'observed' ? 'pass' : 'unknown'}>{selected.status}</Status></dd></div>
                  <div><dt>ID</dt><dd className="t-mono">{selected.id}</dd></div>
                </dl>
                {selected.attributes && Object.keys(selected.attributes).length > 0 && (
                  <>
                    <h3 className="t-h3">Attributes</h3>
                    <pre className="graph-attrs">{JSON.stringify(selected.attributes, null, 2)}</pre>
                  </>
                )}
                {selected.evidence_refs && selected.evidence_refs.length > 0 && (
                  <>
                    <h3 className="t-h3">Evidence refs</h3>
                    <p className="t-mono">{selected.evidence_refs.join(', ')}</p>
                  </>
                )}
              </>
            ) : (
              <p className="ov__empty">Select a node to inspect provenance and attributes.</p>
            )}
          </aside>
        </div>
      )}
    </div>
  );
}
