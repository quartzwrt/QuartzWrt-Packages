#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Generate the MiSans VF GB2312 subset used by luci-theme-quartz.

DEV TOOL ONLY — not installed on the router and not needed at build time.
The generated woff2 is committed under root/www/luci-static/quartz/fonts/.

Input:
  Official MiSans font package (https://hyperos.mi.com/font/zh/download/),
  extracted; the variable font is "可变字体/MiSansVF.ttf" (version 4.009).

Output:
  MiSansVF-GB2312.woff2 (~4.0 MiB):
    - GB2312 full range (7445 chars)
    - ASCII + Latin-1 + common punctuation/symbols
    - CJK punctuation (U+3000..U+303F) + fullwidth forms (U+FF00..U+FFEF)
    - union of the CJK characters actually used by QuartzWrt/LuCI UI
  GSUB/GPOS kept (tnum!), name table kept (copyright/license notices).

Requirements on the development host:
  python3 -m pip install fonttools brotli

Usage:
  ./gen-misans-subset.py /path/to/MiSans/可变字体/MiSansVF.ttf [out.woff2]

License note: the resulting file is MiSans font software, governed by the
MiSans Font Intellectual Property License Agreement — NOT by Apache-2.0.
Keep MiSans-LICENSE.pdf next to the font and keep the software attribution.
"""

import os
import sys

from fontTools.ttLib import TTFont
from fontTools.subset import Options, Subsetter

# CJK characters used by the QuartzWrt UI (kept in sync with the screenshots'
# charset; regenerate with the collector described in dev/fonts/README.md).
UI_CHARS = ""  # optional: paste extra chars here; GB2312 already covers the UI

SYMBOLS = (
    "‘’“”…—–·•°±×÷≤≥≠≈∞←→↑↓↔⇄▲▼●○◆◇★☆✓✔✕✖⌘"
    "¥€£₩₽₹¢§¶†‡‰′″‹›«»"
)


def gb2312_chars() -> set[str]:
    chars = set()
    for hi in range(0xA1, 0xF8):
        for lo in range(0xA1, 0xFF):
            try:
                chars.add(bytes([hi, lo]).decode("gb2312"))
            except UnicodeDecodeError:
                pass
    return chars


def charset() -> set[str]:
    chars = set()
    chars |= gb2312_chars()
    chars |= set(chr(c) for c in range(0x20, 0x7F))      # ASCII
    chars |= set(chr(c) for c in range(0xA0, 0x100))     # Latin-1
    chars |= set(chr(c) for c in range(0x3000, 0x3040))  # CJK punctuation
    chars |= set(chr(c) for c in range(0xFF00, 0xFFF0))  # fullwidth forms
    chars |= set(SYMBOLS)
    chars |= set(UI_CHARS)
    return chars


def main() -> int:
    if len(sys.argv) < 2:
        print(__doc__)
        return 2
    src = sys.argv[1]
    out = sys.argv[2] if len(sys.argv) > 2 else "MiSansVF-GB2312.woff2"

    chars = charset()
    # recalcTimestamp=False: keep output byte-stable across runs
    font = TTFont(src, recalcTimestamp=False)
    opts = Options()
    opts.flavor = "woff2"
    opts.layout_features = ["*"]
    opts.name_IDs = ["*"]
    opts.name_legacy = True
    opts.name_languages = ["*"]
    opts.notdef_outline = True
    opts.recalc_bounds = True
    subsetter = Subsetter(options=opts)
    subsetter.populate(text="".join(sorted(chars)))
    subsetter.subset(font)
    font.save(out)

    check = TTFont(out)
    print(f"charset: {len(chars)} chars")
    print(f"cmap:    {len(check.getBestCmap())} glyphs")
    print(f"family:  {check['name'].getDebugName(1)}")
    print(f"size:    {os.path.getsize(out) / 1048576:.3f} MiB -> {out}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
