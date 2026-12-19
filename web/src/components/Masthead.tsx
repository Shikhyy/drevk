import { NavLink, Link } from 'react-router-dom';
import { useEffect, useState } from 'react';
import { scrollToTarget } from '../lib/motion';

const links = [
  { to: '/platform', label: 'Platform' },
  { to: '/#scenarios', label: 'Scenarios' },
  { to: '/#architecture', label: 'Architecture' },
  { to: '/#research', label: 'Research' },
  { to: '/docs', label: 'Documentation' },
];

export function Wordmark({ dark = false }: { dark?: boolean }) {
  return (
    <Link to="/" className="wordmark" aria-label="DREVK home">
      <svg width="26" height="26" viewBox="0 0 32 32" aria-hidden="true">
        <rect x="1" y="1" width="30" height="30" fill="none" stroke={dark ? '#eef1f5' : '#10151b'} strokeWidth="2" />
        <path d="M7 23V9l9 7 9-7v14" fill="none" stroke={dark ? '#eef1f5' : '#10151b'} strokeWidth="2.2" />
        <circle cx="23.5" cy="8.5" r="2.4" fill="#2f6df6" />
      </svg>
      <span>DREVK</span>
    </Link>
  );
}

export function Masthead() {
  const [scrolled, setScrolled] = useState(false);
  const [open, setOpen] = useState(false);

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 40);
    onScroll();
    window.addEventListener('scroll', onScroll, { passive: true });
    return () => window.removeEventListener('scroll', onScroll);
  }, []);

  const go = (to: string) => (e: React.MouseEvent) => {
    if (to.startsWith('/#')) {
      e.preventDefault();
      setOpen(false);
      if (window.location.pathname !== '/') {
        window.location.href = to;
        return;
      }
      scrollToTarget(to.slice(1));
    } else setOpen(false);
  };

  return (
    <header className={`masthead ${scrolled ? 'masthead--solid' : ''}`}>
      <div className="masthead__inner">
        <Wordmark dark={!scrolled || open} />
        <nav className={`masthead__nav ${open ? 'masthead__nav--open' : ''}`} aria-label="Primary">
          {links.map((l) =>
            l.to.startsWith('/#') ? (
              <a key={l.to} href={l.to} onClick={go(l.to)}>{l.label}</a>
            ) : (
              <NavLink key={l.to} to={l.to} onClick={() => setOpen(false)}>{l.label}</NavLink>
            ),
          )}
          <NavLink to="/app" className="masthead__cta" onClick={() => setOpen(false)}>Launch Application</NavLink>
        </nav>
        <button
          className="masthead__burger"
          aria-expanded={open}
          aria-label={open ? 'Close menu' : 'Open menu'}
          onClick={() => setOpen((v) => !v)}
        >
          <span /><span />
        </button>
      </div>
    </header>
  );
}
