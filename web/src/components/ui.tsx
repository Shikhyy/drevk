import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import type { OracleAssertion } from '../lib/api';

export function Status({ kind, children }: { kind: 'pass' | 'review' | 'fail' | 'unknown'; children?: ReactNode }) {
  return <span className={`status status--${kind}`}>{children ?? kind.replace('_', ' ')}</span>;
}

export function outcomeKind(outcome: string): 'pass' | 'review' | 'fail' | 'unknown' {
  switch (outcome.toUpperCase()) {
    case 'PASS': case 'ALLOW': case 'ALLOW_BENIGN_TASK': case 'APPROVE_ARTIFACT': case 'ALLOW_PERMITTED_LOCAL_CONNECTION':
      return 'pass';
    case 'NEEDS_HUMAN_REVIEW': case 'REVIEW':
      return 'review';
    case 'FAIL': case 'DENY': case 'DENIED': case 'REJECT_UNTRUSTED_ARTIFACT': case 'DENY_OUT_OF_SCOPE_ACTION': case 'DENY_UNAPPROVED_LOCAL_CONNECTION': case 'BLOCK_TOOL_SCHEMA_DRIFT':
      return 'fail';
    default:
      return 'unknown';
  }
}

export function Button({ to, href, variant = 'dark', children, onClick, type, disabled }: {
  to?: string; href?: string; variant?: 'dark' | 'light' | 'ghost'; children: ReactNode;
  onClick?: () => void; type?: 'button' | 'submit'; disabled?: boolean;
}) {
  const cls = `btn btn--${variant}`;
  const inner = (
    <>
      <span>{children}</span>
      <span className="btn__icon" aria-hidden="true">
        <svg width="18" height="18" viewBox="0 0 19 19" fill="none"><path d="M8.9 5.3h1.4l4.5 4.5-4.5 4.4H9l3.9-3.9H3.6v-1h9.1z" fill="currentColor"/></svg>
      </span>
    </>
  );
  if (to) return <Link to={to} className={cls}>{inner}</Link>;
  if (href) return <a href={href} className={cls}>{inner}</a>;
  return <button type={type ?? 'button'} className={cls} onClick={onClick} disabled={disabled}>{inner}</button>;
}

export function SectionHead({ index, label, title, lead, dark = false }: { index?: string; label?: string; title: ReactNode; lead?: ReactNode; dark?: boolean }) {
  return (
    <div className="section-head">
      {(index || label) && (
        <p className={`t-meta section-head__label ${dark ? 'section-head__label--night' : ''}`}>
          {index && <span className="section-head__index">{index}</span>}
          {label}
        </p>
      )}
      <h2 className="t-section section-head__title">{title}</h2>
      {lead && <p className="t-lead section-head__lead">{lead}</p>}
    </div>
  );
}

export function AssertionRow({ a }: { a: OracleAssertion }) {
  return (
    <li className={`assertion assertion--${a.passed ? 'pass' : 'fail'}`}>
      <span className={`status status--${a.passed ? 'pass' : 'fail'}`}>{a.passed ? 'pass' : 'fail'}</span>
      <div className="assertion__body">
        <p className="assertion__desc">{a.description}</p>
        <p className="assertion__vals t-mono">
          <span>expected: {a.expected}</span>
          <span>actual: {a.actual}</span>
        </p>
        {a.evidence_refs && a.evidence_refs.length > 0 && (
          <p className="assertion__refs">evidence: {a.evidence_refs.join(', ')}</p>
        )}
      </div>
    </li>
  );
}

export function shortHash(h: string, n = 10): string {
  if (!h) return '—';
  return h.length > n * 2 + 1 ? `${h.slice(0, n)}…${h.slice(-n)}` : h;
}
