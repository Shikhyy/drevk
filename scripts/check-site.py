#!/usr/bin/env python3
"""Static consistency checks for the DREVK site.

Verifies that every local asset referenced by the HTML pages exists, that
pages have titles and a shared stylesheet, and that no page loads scripts,
stylesheets, fonts or images from external origins (documentation links to
github.com are fine; runtime dependencies are not).
"""

import re
import sys
from pathlib import Path
from urllib.parse import urlparse

ROOT = Path(__file__).resolve().parent.parent / "site"
HTML_PAGES = sorted(ROOT.glob("*.html"))
ASSET_REF = re.compile(r'(?:src|href)="([^"]+)"')

# External URLs are allowed only for navigational links, never for subresources.
SUBRESOURCE_ATTRS = re.compile(
    r'<(?:script|img|link|source|video|audio|iframe|embed|object)\b[^>]*?(?:src|href)="([^"]+)"',
    re.IGNORECASE,
)

failures = []


def check(cond, msg):
    if not cond:
        failures.append(msg)


if not HTML_PAGES:
    sys.exit("check-site: no HTML pages found under site/")

for page in HTML_PAGES:
    text = page.read_text(encoding="utf-8")
    check("<title>" in text, f"{page.name}: missing <title>")
    check('rel="stylesheet"' in text or "assets/css/site.css" in text,
          f"{page.name}: not using the shared stylesheet")
    check("skip" in text, f"{page.name}: missing skip link")
    check("prefers-reduced-motion" in (ROOT / "assets/css/site.css").read_text(encoding="utf-8"),
          "site.css: missing prefers-reduced-motion handling")

    for m in SUBRESOURCE_ATTRS.finditer(text):
        url = m.group(1)
        if url.startswith(("http://", "https://", "//")):
            failures.append(f"{page.name}: external subresource {url}")

    for m in ASSET_REF.finditer(text):
        url = m.group(1)
        if url.startswith(("http://", "https://", "mailto:", "#", "data:")):
            continue
        path = url.split("#", 1)[0].split("?", 1)[0]
        if not path:
            continue
        target = (page.parent / path).resolve()
        if not str(target).startswith(str(ROOT.resolve())):
            failures.append(f"{page.name}: asset escapes site root: {url}")
            continue
        check(target.exists(), f"{page.name}: missing local asset {url}")

required = [
    "index.html",
    "quickstart.html",
    "architecture.html",
    "cli.html",
    "security.html",
    "research.html",
    "install.html",
    "troubleshooting.html",
    "assets/css/site.css",
    "assets/js/site.js",
    "assets/img/favicon.svg",
]
for rel in required:
    check((ROOT / rel).exists(), f"missing required file: site/{rel}")

if failures:
    for f in failures:
        print(f"FAIL: {f}", file=sys.stderr)
    sys.exit(1)
print(f"check-site: OK ({len(HTML_PAGES)} pages, all local assets resolve, no external subresources)")
