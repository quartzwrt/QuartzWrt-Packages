#!/usr/bin/env python3
"""Generate the design-review screenshots for the luci-app-quartzmodem prototype.

Usage (from this directory):
    python3 shoot.py            # all viewports / both themes / all tabs
    python3 shoot.py --quick    # only 1440 light + 390 light

Output: shots/<width>-<theme>-<tab>.png and shots/modal-*.png
The page is opened from file://; no server or external assets are required.
"""
from __future__ import annotations

import argparse
import pathlib
import sys

from playwright.sync_api import sync_playwright

ROOT = pathlib.Path(__file__).resolve().parent
URL = (ROOT / "index.html").as_uri()
SHOTS = ROOT / "shots"
TABS = ["overview", "connection", "signal", "sim", "sms", "system"]
VIEWPORTS = [(1440, 900), (2560, 1440), (390, 844)]


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--quick", action="store_true")
    args = parser.parse_args()
    SHOTS.mkdir(exist_ok=True)
    viewports = [(1440, 900), (390, 844)] if args.quick else VIEWPORTS
    problems: list[str] = []

    with sync_playwright() as p:
        browser = p.chromium.launch()
        for width, height in viewports:
            page = browser.new_page(viewport={"width": width, "height": height})
            console: list[str] = []
            page.on("console", lambda m: console.append(m.text) if m.type == "error" else None)
            page.on("pageerror", lambda e: console.append(str(e)))
            page.goto(URL)
            page.wait_for_timeout(500)

            if width == 1440:
                # Show the real sticky action bar once (viewport, not full page).
                page.click('[data-tab="connection"]')
                page.wait_for_timeout(180)
                page.screenshot(path=str(SHOTS / "1440-light-connection-sticky.png"))

            # Full-page captures flatten the sticky action bar (same technique as
            # the theme's dev/vm-test/shoot.py --flat-actions) so it does not sit
            # in the middle of the form as a screenshot artifact.
            page.add_style_tag(content=".action-bar{position:static !important;}")

            for theme in ("light", "dark"):
                if theme == "dark":
                    page.click("#theme-toggle-top")
                    page.wait_for_timeout(180)
                for tab in TABS:
                    page.click(f'[data-tab="{tab}"]')
                    page.wait_for_timeout(160)
                    path = SHOTS / f"{width}-{theme}-{tab}.png"
                    page.screenshot(path=str(path), full_page=True)
                    overflow = page.evaluate("document.documentElement.scrollWidth > innerWidth")
                    if overflow:
                        problems.append(f"{width} {theme} {tab}: horizontal overflow")
                if theme == "dark":
                    page.click("#theme-toggle-top")
                    page.wait_for_timeout(120)

            if width == 1440:
                # key modal states, light
                page.click('[data-tab="connection"]')
                page.fill("#f-apn", "quartz.apn")
                page.click("#conn-save")
                page.wait_for_timeout(150)
                page.screenshot(path=str(SHOTS / "modal-connection-save.png"))
                page.keyboard.press("Escape")
                page.wait_for_timeout(100)

                page.click('[data-tab="sms"]')
                page.click("#sms-compose")
                page.wait_for_timeout(150)
                page.screenshot(path=str(SHOTS / "modal-sms-compose.png"))
                page.keyboard.press("Escape")
                page.wait_for_timeout(100)

                page.click('[data-tab="system"]')
                page.click("#reboot-hard")
                page.wait_for_timeout(150)
                page.screenshot(path=str(SHOTS / "modal-reboot-hard.png"))
                page.keyboard.press("Escape")
                page.wait_for_timeout(100)

                page.click("#demo-fab")
                page.wait_for_timeout(120)
                page.screenshot(path=str(SHOTS / "modal-demo-panel.png"))
                page.keyboard.press("Escape")
                page.click("#demo-fab")
                page.wait_for_timeout(80)

                page.click("#preview-mobile")
                page.wait_for_timeout(500)
                page.screenshot(path=str(SHOTS / "modal-mobile-preview.png"))
                page.click("[data-modal-cancel]")
                page.wait_for_timeout(100)

            if console:
                problems.append(f"{width}: console errors: {console[:3]}")
            page.close()
        browser.close()

    print(f"wrote {len(list(SHOTS.glob('*.png')))} screenshots to {SHOTS}")
    if problems:
        print("PROBLEMS:")
        for item in problems:
            print(" -", item)
        return 1
    print("no horizontal overflow, no console errors")
    return 0


if __name__ == "__main__":
    sys.exit(main())
