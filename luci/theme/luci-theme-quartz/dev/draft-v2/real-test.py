#!/usr/bin/env python3
"""Real-device LuCI theme capture / smoke test.

Runs against a live router. Only GET navigation: no save/apply/reboot actions.

Usage:
    QZ_DEVICE_PASS=... python3 dev/draft-v2/real-test.py \
        --base http://192.168.1.1 --out dev/draft-v2/shots/real-before --theme dark

Requires: playwright + chromium. The router must be reachable from the host.
"""

import argparse
import json
import os
import sys
from pathlib import Path

from playwright.sync_api import sync_playwright

DESKTOP = {"width": 1440, "height": 900}
MOBILE = {"width": 390, "height": 844}

# Read-only pages; all are GET views. Avoid call/function endpoints and anything
# that changes state (apply/save/reboot are buttons, never clicked here).
PAGES = [
    ("dashboard", "/cgi-bin/luci/admin/dashboard"),
    ("status-overview", "/cgi-bin/luci/admin/status/overview"),
    ("status-routes", "/cgi-bin/luci/admin/status/routes"),
    ("status-routesj", "/cgi-bin/luci/admin/status/routesj"),
    ("status-iptables", "/cgi-bin/luci/admin/status/iptables"),
    ("status-nftables", "/cgi-bin/luci/admin/status/nftables"),
    ("status-syslog", "/cgi-bin/luci/admin/status/logs/syslog"),
    ("status-dmesg", "/cgi-bin/luci/admin/status/logs/dmesg"),
    ("status-processes", "/cgi-bin/luci/admin/status/processes"),
    ("status-realtime-load", "/cgi-bin/luci/admin/status/realtime/load"),
    ("status-realtime-bandwidth", "/cgi-bin/luci/admin/status/realtime/bandwidth"),
    ("status-realtime-wireless", "/cgi-bin/luci/admin/status/realtime/wireless"),
    ("status-realtime-connections", "/cgi-bin/luci/admin/status/realtime/connections"),
    ("status-channel-analysis", "/cgi-bin/luci/admin/status/channel_analysis"),
    ("status-dashboard", "/cgi-bin/luci/admin/status/dashboard"),
    ("system-system", "/cgi-bin/luci/admin/system/system"),
    ("system-packages", "/cgi-bin/luci/admin/system/package-manager"),
    ("system-quartz-config", "/cgi-bin/luci/admin/system/quartz-config"),
    ("system-quartz-screen", "/cgi-bin/luci/admin/system/quartz-screen/status"),
    ("system-screen-settings", "/cgi-bin/luci/admin/system/quartz-screen/settings"),
    ("system-password", "/cgi-bin/luci/admin/system/admin/password"),
    ("system-dropbear", "/cgi-bin/luci/admin/system/admin/dropbear"),
    ("system-sshkeys", "/cgi-bin/luci/admin/system/admin/sshkeys"),
    ("system-uhttpd", "/cgi-bin/luci/admin/system/admin/uhttpd"),
    ("system-repokeys", "/cgi-bin/luci/admin/system/admin/repokeys"),
    ("system-ttyd-config", "/cgi-bin/luci/admin/system/ttyd/config"),
    ("system-startup", "/cgi-bin/luci/admin/system/startup"),
    ("system-crontab", "/cgi-bin/luci/admin/system/crontab"),
    ("system-mounts", "/cgi-bin/luci/admin/system/mounts"),
    ("system-leds", "/cgi-bin/luci/admin/system/leds"),
    ("system-flash", "/cgi-bin/luci/admin/system/flash"),
    ("system-reboot", "/cgi-bin/luci/admin/system/reboot"),
    ("system-cpufreq", "/cgi-bin/luci/admin/system/cpufreq"),
    ("network-interfaces", "/cgi-bin/luci/admin/network/network"),
    ("network-wireless", "/cgi-bin/luci/admin/network/wireless"),
    ("network-dhcp", "/cgi-bin/luci/admin/network/dhcp"),
    ("network-dns", "/cgi-bin/luci/admin/network/dns"),
    ("network-diagnostics", "/cgi-bin/luci/admin/network/diagnostics"),
    ("network-switch", "/cgi-bin/luci/admin/network/switch"),
    ("firewall-zones", "/cgi-bin/luci/admin/network/firewall/zones"),
    ("firewall-forwards", "/cgi-bin/luci/admin/network/firewall/forwards"),
    ("firewall-rules", "/cgi-bin/luci/admin/network/firewall/rules"),
    ("firewall-snats", "/cgi-bin/luci/admin/network/firewall/snats"),
    ("firewall-ipsets", "/cgi-bin/luci/admin/network/firewall/ipsets"),
    ("firewall-custom", "/cgi-bin/luci/admin/network/firewall/custom"),
    ("firewall-overview", "/cgi-bin/luci/admin/network/firewall/overview"),
    ("bandix-status", "/cgi-bin/luci/admin/network/bandix/index"),
    ("bandix-connection", "/cgi-bin/luci/admin/network/bandix/connection"),
    ("bandix-dns", "/cgi-bin/luci/admin/network/bandix/dns"),
    ("bandix-settings", "/cgi-bin/luci/admin/network/bandix/settings"),
    ("qmodem", "/cgi-bin/luci/admin/modem/qmodem"),
    ("ttyd", "/cgi-bin/luci/admin/system/ttyd/ttyd"),
    ("openclash-client", "/cgi-bin/luci/admin/services/openclash/client"),
    ("openclash-settings", "/cgi-bin/luci/admin/services/openclash/settings"),
]


def login(page, base, user, password):
    page.goto(base + "/", wait_until="domcontentloaded", timeout=30000)
    page.wait_for_selector("#luci_username", timeout=20000)
    page.fill("#luci_username", user)
    page.fill("#luci_password", password)
    page.click("button.cbi-button-positive.important")
    page.wait_for_selector("#maincontent", timeout=30000)
    page.wait_for_timeout(800)


def metrics(page):
    return page.evaluate(
        """() => ({
            url: location.href,
            title: document.title,
            innerWidth: window.innerWidth,
            docScrollWidth: document.documentElement.scrollWidth,
            bodyScrollWidth: document.body.scrollWidth,
            hasView: !!document.querySelector('#view'),
            hasPageHead: !!document.querySelector('.qz-page-head')
        })"""
    )


def run(base, out, theme, password, user, pages, mobile=False, login_shot=True,
        viewport=None, top_only=False, clean=False):
    out.mkdir(parents=True, exist_ok=True)
    viewport = viewport or (MOBILE if mobile else DESKTOP)
    report = {"base": base, "theme": theme, "viewport": viewport, "screens": [], "login": None}
    errors = []
    state = {"slug": "login"}

    with sync_playwright() as pw:
        browser = pw.chromium.launch()

        # Fresh context: localStorage theme before first paint.
        ctx = browser.new_context(viewport=viewport, device_scale_factor=1)
        ctx.add_init_script(
            "try{localStorage.setItem('qz-theme','%s')}catch(e){}" % theme
        )
        page = ctx.new_page()
        page.on("pageerror", lambda e: errors.append({"slug": state["slug"], "kind": "pageerror", "msg": str(e)}))
        page.on("console", lambda m: errors.append({"slug": state["slug"], "kind": "console-" + m.type, "msg": m.text})
                if m.type == "error" else None)
        page.on("response", lambda r: errors.append({"slug": state["slug"], "kind": "http-" + str(r.status), "msg": r.url})
                if r.status >= 400 else None)

        if login_shot:
            # Login screen in a clean context (no session).
            anon = browser.new_context(viewport=viewport, device_scale_factor=1)
            anon.add_init_script(
                "try{localStorage.setItem('qz-theme','%s')}catch(e){}" % theme
            )
            ap = anon.new_page()
            ap.goto(base + "/", wait_until="domcontentloaded", timeout=30000)
            ap.wait_for_timeout(1200)
            if clean:
                ap.evaluate("document.documentElement.removeAttribute('data-qz-wallpaper'); document.documentElement.removeAttribute('data-qz-translucent'); document.documentElement.style.setProperty('--qz-panel-alpha','1')")
            file = out / "login.png"
            ap.screenshot(path=str(file), full_page=True)
            report["login"] = {"file": file.name, **metrics(ap)}
            anon.close()

        login(page, base, user, password)

        for slug, path in pages:
            state["slug"] = slug
            try:
                page.goto(base + path, wait_until="domcontentloaded", timeout=30000)
                wait_ms = 1400
                if slug in ("qmodem", "dashboard", "status-overview"):
                    wait_ms = 5000
                page.wait_for_timeout(wait_ms)
                # Wait out the initial LuCI spinner when present.
                try:
                    page.wait_for_selector("#view", timeout=8000)
                except Exception:
                    pass
                # status/overview 模板异步加载，移动端偶尔 5s 仍在 spinner
                if slug == "status-overview":
                    try:
                        page.wait_for_selector("#view .cbi-section, #view .cbi-progressbar", timeout=15000)
                    except Exception:
                        pass
                if clean:
                    page.evaluate("document.documentElement.removeAttribute('data-qz-wallpaper'); document.documentElement.removeAttribute('data-qz-translucent'); document.documentElement.style.setProperty('--qz-panel-alpha','1')")
                    page.wait_for_timeout(120)
                page.wait_for_timeout(400)
                # 全页截图假象修正：sticky 操作条会被定格在视口底（真实浏览正常）
                page.add_style_tag(content=".cbi-page-actions{position:static !important;}")
                top_file = out / f"{slug}-top.png"
                page.screenshot(path=str(top_file))
                if top_only:
                    report["screens"].append({"slug": slug, "path": path, "top_file": top_file.name, **metrics(page)})
                else:
                    file = out / f"{slug}.png"
                    page.screenshot(path=str(file), full_page=True)
                    report["screens"].append({"slug": slug, "path": path, "file": file.name, "top_file": top_file.name, **metrics(page)})
            except Exception as exc:
                report["screens"].append({"slug": slug, "path": path, "error": str(exc)})

        ctx.close()
        browser.close()

    report["errors"] = errors
    (out / "report.json").write_text(json.dumps(report, ensure_ascii=False, indent=2), encoding="utf-8")

    ok = [s for s in report["screens"] if "error" not in s]
    bad = [s for s in ok if s["docScrollWidth"] > s["innerWidth"] + 1]
    print(f"theme={theme} viewport={viewport['width']} screens={len(ok)}/{len(report['screens'])}")
    print("overflow:", "none" if not bad else [(s["slug"], s["docScrollWidth"], s["innerWidth"]) for s in bad])
    if errors:
        print("errors:", len(errors))
        for e in errors[:10]:
            print(" -", e["kind"], e["msg"][:160])


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--base", default="http://192.168.1.1")
    ap.add_argument("--out", required=True)
    ap.add_argument("--theme", default="dark", choices=["auto", "dark", "light"])
    ap.add_argument("--user", default="root")
    ap.add_argument("--password", default=os.environ.get("QZ_DEVICE_PASS"))
    ap.add_argument("--mobile", action="store_true")
    ap.add_argument("--viewport", help="explicit WxH, e.g. 2560x1440 or 360x720")
    ap.add_argument("--top-only", action="store_true", help="only viewport-top screenshots")
    ap.add_argument("--clean", action="store_true", help="remove wallpaper/translucency for layout audit")
    ap.add_argument("--no-login-shot", action="store_true")
    ap.add_argument("--pages", nargs="*", help="slug=path ... (default: built-in list)")
    args = ap.parse_args()

    if not args.password:
        sys.exit("set QZ_DEVICE_PASS or pass --password")

    pages = PAGES
    if args.pages:
        pages = [tuple(p.split("=", 1)) for p in args.pages]

    viewport = None
    if args.viewport:
        w, h = args.viewport.lower().split("x", 1)
        viewport = {"width": int(w), "height": int(h)}

    run(args.base, Path(args.out), args.theme, args.password, args.user,
        pages, mobile=args.mobile, login_shot=not args.no_login_shot,
        viewport=viewport, top_only=args.top_only, clean=args.clean)


if __name__ == "__main__":
    main()
