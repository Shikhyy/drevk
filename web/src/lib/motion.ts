import gsap from 'gsap';
import { ScrollTrigger } from 'gsap/ScrollTrigger';
import Lenis from 'lenis';

gsap.registerPlugin(ScrollTrigger);
gsap.defaults({ ease: 'power3.out', duration: 0.9 });

export const reduceMotion =
  typeof window !== 'undefined' &&
  window.matchMedia('(prefers-reduced-motion: reduce)').matches;

let lenis: Lenis | null = null;

export function initLenis(): Lenis | null {
  if (reduceMotion || lenis) return lenis;
  lenis = new Lenis({ lerp: 0.09, smoothWheel: true, wheelMultiplier: 0.9, anchors: true });
  lenis.on('scroll', ScrollTrigger.update);
  gsap.ticker.add((t) => lenis?.raf(t * 1000));
  gsap.ticker.lagSmoothing(0);
  return lenis;
}

export function destroyLenis() {
  lenis?.destroy();
  lenis = null;
}

export function scrollToTarget(target: string | number) {
  if (lenis) lenis.scrollTo(target as never, { offset: -70 });
  else if (typeof target === 'string') document.querySelector(target)?.scrollIntoView({ behavior: 'smooth' });
  else window.scrollTo({ top: target, behavior: 'smooth' });
}

/** Fade-up reveal for a single element, once, when it enters the viewport. */
export function revealUp(el: Element | null | undefined, opts: { y?: number; delay?: number; start?: string } = {}) {
  if (!el || reduceMotion) return;
  gsap.fromTo(
    el,
    { y: opts.y ?? 36, autoAlpha: 0, filter: 'blur(8px)' },
    {
      y: 0, autoAlpha: 1, filter: 'blur(0px)',
      duration: 0.95, delay: opts.delay ?? 0,
      scrollTrigger: { trigger: el, start: opts.start ?? 'top 85%', once: true },
    },
  );
}

/** Masked line reveal for headings: split text into masked lines. */
export function revealLines(el: HTMLElement | null, opts: { delay?: number; stagger?: number } = {}) {
  if (!el || reduceMotion) return;
  const text = el.textContent ?? '';
  el.setAttribute('aria-label', text.trim());
  const lines = text.split('\n').map((l) => l.trim()).filter(Boolean);
  if (lines.length < 2) { revealUp(el, { delay: opts.delay }); return; }
  el.textContent = '';
  el.setAttribute('aria-hidden', 'true');
  const masks = lines.map((line) => {
    const mask = document.createElement('span');
    mask.className = 'reveal-mask';
    const inner = document.createElement('span');
    inner.className = 'reveal-line';
    inner.textContent = line;
    mask.appendChild(inner);
    return { mask, inner };
  });
  masks.forEach(({ mask }) => el.appendChild(mask));
  gsap.fromTo(
    masks.map((m) => m.inner),
    { yPercent: 115, autoAlpha: 0 },
    {
      yPercent: 0, autoAlpha: 1, duration: 1.05, ease: 'power4.out',
      stagger: opts.stagger ?? 0.1, delay: opts.delay ?? 0,
      scrollTrigger: { trigger: el, start: 'top 86%', once: true },
    },
  );
}

/** Stagger children marked [data-reveal-item] inside a group. */
export function revealGroup(group: Element | null) {
  if (!group || reduceMotion) return;
  const items = group.querySelectorAll('[data-reveal-item]');
  if (!items.length) return;
  gsap.fromTo(
    items,
    { y: 40, autoAlpha: 0 },
    {
      y: 0, autoAlpha: 1, duration: 0.9, stagger: 0.08, ease: 'power4.out',
      scrollTrigger: { trigger: group, start: 'top 84%', once: true },
    },
  );
}

/** Gentle scrub parallax on an element. */
export function parallax(el: Element | null, speed = 0.18) {
  if (!el || reduceMotion) return;
  gsap.to(el, {
    y: () => -window.innerHeight * speed,
    ease: 'none',
    scrollTrigger: { trigger: el.closest('[data-parallax-section]') || el, start: 'top bottom', end: 'bottom top', scrub: 1.2, invalidateOnRefresh: true },
  });
}

/** Animated SVG stroke draw (evidence trail). */
export function drawLines(paths: NodeListOf<SVGElement> | SVGElement[] | null) {
  if (!paths || reduceMotion) return;
  const list = Array.from(paths as Iterable<SVGElement>);
  gsap.fromTo(
    list,
    { strokeDashoffset: (_i, t) => (t as unknown as SVGGeometryElement).getTotalLength?.() ?? 1000 },
    {
      strokeDashoffset: 0, duration: 2.2, ease: 'power2.inOut', stagger: 0.25,
      scrollTrigger: { trigger: list[0]?.closest('section') ?? list[0], start: 'top 70%', once: true },
    },
  );
}

/** Refresh ScrollTrigger after layout settles (fonts, images). */
export function refreshMotion() {
  requestAnimationFrame(() => ScrollTrigger.refresh());
}
