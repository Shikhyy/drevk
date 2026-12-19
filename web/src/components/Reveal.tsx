import { useEffect, useRef, type ReactNode } from 'react';
import { revealUp, revealLines, revealGroup, parallax, drawLines, reduceMotion } from '../lib/motion';

/** Single fade-up reveal on scroll into view. */
export function Reveal({ children, className, y = 36, delay = 0 }: { children: ReactNode; className?: string; y?: number; delay?: number }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = ref.current;
    if (!el || reduceMotion) return;
    revealUp(el, { y, delay });
    return () => { /* ScrollTrigger cleans on refresh; once:true triggers self-remove */ };
  }, [y, delay]);
  return <div ref={ref} className={className}>{children}</div>;
}

/** Masked multi-line headline reveal. Pass lines via children text with \n. */
export function Lines({ text, className, delay = 0, as: Tag = 'h2' }: { text: string; className?: string; delay?: number; as?: 'h1' | 'h2' | 'h3' | 'p' }) {
  const ref = useRef<HTMLElement>(null);
  useEffect(() => {
    if (ref.current) revealLines(ref.current as HTMLElement, { delay });
  }, [delay]);
  return <Tag ref={ref as never} className={className}>{text}</Tag>;
}

/** Stagger container: children opt in with data-reveal-item. */
export function RevealGroup({ children, className }: { children: ReactNode; className?: string }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => { revealGroup(ref.current); }, []);
  return <div ref={ref} className={className}>{children}</div>;
}

/** Scroll-linked parallax wrapper. */
export function Parallax({ children, speed = 0.18, className }: { children: ReactNode; speed?: number; className?: string }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => { parallax(ref.current, speed); }, [speed]);
  return <div ref={ref} className={className} data-parallax-section>{children}</div>;
}

/** Evidence-trail SVG draw-on. Children: <path> elements. */
export function TrailDraw({ children, className }: { children: ReactNode; className?: string }) {
  const ref = useRef<SVGSVGElement>(null);
  useEffect(() => {
    if (ref.current) drawLines(ref.current.querySelectorAll('path'));
  }, []);
  return (
    <svg ref={ref} className={className} viewBox="0 0 1200 120" preserveAspectRatio="none" fill="none" aria-hidden="true">
      {children}
    </svg>
  );
}
