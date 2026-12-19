# DREVK Web — Reference Specification (from kopetzki.law inspection)

Captured via headless Chrome + DOM/computed-style extraction at 1440/1920/1024/768/390/375px.

## Typography
- Display face: **Helvetica Now Display** (commercial, Pangram Pangram). Two weights only: 500 Medium, 700 Bold.
- Licensed stand-in for DREVK: **Inter** (or Archivo) — same neutral grotesque, tight tracking. Weights 500/700.
- Scale (desktop 1440 → mobile 390, fluid):
  - Hero H1: 150px → 70px, w700, lh 0.92 (138px/64.4px), ls -0.03em (-4.5px/-2.1px)
  - Section title H2: 110px → 42px, w700, lh 0.94, ls -0.03em
  - Sub heading H2/H3-large: 42px → 28px, w700, lh 0.94, ls -0.01em
  - Card/row title H3: 24px (fixed), w500, lh 1.05, ls -0.01em
  - Body: 16px, w500, lh 1.2 (19.2px), ls normal
  - Meta/label: ≤14px, tracked
- Headline max ~5 words; tight leading; negative tracking on display only.

## Colour
- Ink: #000 / #232931 (brand-black)
- Paper: #ffffff, muted paper #fafafa
- Field grey: #e4e9f1 (alternating section backgrounds)
- Accent blue: #3094f8 (button hover wipe, links)
- Accent red: #f84e30 (sparingly)
- Muted text on dark: #d8dfe9 / brand-gray-400 family
- Status colours (DREVK domain, functional only): green=verified/allowed, amber=review, red=failed/denied, neutral=unknown.

## Layout
- Sections alternate white / #e4e9f1 full-bleed bands; hero is full-viewport image.
- Inner container asymmetric padding: `15px 0 56px` top block; generous vertical rhythm (~800–1900px sections).
- Grid: 2-col hero (headline left, copy+list+CTA right); numbered rows; 2–3 col card grids with 10px radius white cards on grey fields.
- Breakpoints: 768 / 1024 / 1280 / 1366 / 1440.
- Footer: black band, 3-col nav + contact, muted grey links.

## Components
- `.btn`: 70px-tall pill, radius 8px, 16px/500, padding 12px, arrow icon.
  Hover = two-layer vertical wipe (::after 0s, ::before brand-blue 0.1s delay), arrow slides 150% with clone swap, 0.5s ease-in-out.
- Nav: text links 16px/500, no boxes; transparent over hero → sticky white-bg/black-text state on scroll.
- Numbered rows "01 …" for audience paths; numbered service grids.
- Giant numbered process steps (110px, muted colour) — scroll-linked sequence.
- Animated SVG line motif at hero bottom ("evidence trail" analog → DREVK hash-chain/evidence lines).

## Motion
- Lenis smooth scroll (lerp ~0.08–0.1), ScrollTrigger-style reveals via data-animate attributes: split-lines, move, fade, parallax (speed 0.7 hero bg), animated-lines.
- Eases: power3/power4.out equivalents; reveals ~0.9–1.1s; stagger 0.05–0.11s; trigger ~top 82–84%.
- Keyframes present: slide-in-up, fade-in-scale, pin-bounce, crawling-line (decorative line draws).
- Respect prefers-reduced-motion (media query present).

## DREVK translation
- Hero bg: original full-bleed visual — trust-boundary/evidence-trail composition (dark, technical, editorial).
- "Beyond Winning" → DREVK proposition lines.
- Audience path cards → platform engineers / product-security / agent devs / researchers.
- Numbered process → Connect / Rehearse / Verify / Improve.
- Status vocabulary kept functional: PASS green, REVIEW amber, FAIL/denied red, UNKNOWN neutral.
