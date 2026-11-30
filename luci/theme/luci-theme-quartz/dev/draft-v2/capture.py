#!/usr/bin/env python3
"""luci-theme-quartz v2 草稿截图 / 溢出 / 对比度检查。

用法:
    python3 dev/draft-v2/capture.py            # 全套
    python3 dev/draft-v2/capture.py --quick    # 只拍暗色桌面 4 页

依赖: playwright（WSL 内 pip 安装）、chromium、Noto CJK 字体。
输出: dev/draft-v2/shots/*.png + shots/report.json
"""

import argparse
import json
import threading
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parents[2]          # luci-theme-quartz/
OUT = Path(__file__).resolve().parent / "shots"
PORT = 8765

DESKTOP = {"width": 1440, "height": 900}
MOBILE = {"width": 390, "height": 844}

PAGES = ["overview", "form", "table", "logs", "packages", "wireless", "thirdparty", "empty"]


def serve():
    handler = partial(SimpleHTTPRequestHandler, directory=str(ROOT))
    httpd = ThreadingHTTPServer(("127.0.0.1", PORT), handler)
    threading.Thread(target=httpd.serve_forever, daemon=True).start()
    return httpd


def url(page: str, theme: str, extra: str = "") -> str:
    return f"http://127.0.0.1:{PORT}/dev/draft-v2/preview-v2.html?page={page}&theme={theme}&bare=1{extra}"


def login_url(theme: str, extra: str = "") -> str:
    return f"http://127.0.0.1:{PORT}/dev/draft-v2/preview-v2-login.html?theme={theme}&bare=1{extra}"


def overflow_metrics(pg) -> dict:
    return pg.evaluate(
        """() => ({
            innerWidth: window.innerWidth,
            docScrollWidth: document.documentElement.scrollWidth,
            bodyScrollWidth: document.body.scrollWidth
        })"""
    )


TOKENS = [
    "--qz-text", "--qz-text-2", "--qz-text-3",
    "--qz-accent-text", "--qz-err-text", "--qz-warn-text",
    "--qz-bg-base", "--qz-bg-panel", "--qz-bg-well",
]


def read_tokens(pg) -> dict:
    return pg.evaluate(
        """(names) => {
            const cs = getComputedStyle(document.documentElement);
            const out = {};
            for (const n of names) out[n] = cs.getPropertyValue(n).trim();
            return out;
        }""",
        TOKENS,
    )


def parse_color(value: str):
    """Parse rgb()/rgba()/#hex into (r, g, b, a)."""
    value = value.strip()
    if value.startswith("#"):
        h = value[1:]
        if len(h) == 3:
            h = "".join(c * 2 for c in h)
        return tuple(int(h[i:i + 2], 16) for i in (0, 2, 4)) + (1.0,)
    if value.startswith("rgb"):
        body = value[value.index("(") + 1:value.rindex(")")]
        parts = [float(p.strip()) for p in body.split(",")]
        while len(parts) < 4:
            parts.append(1.0)
        return tuple(parts)
    return None


def composite(fg, bg):
    r, g, b, a = fg
    br, bgc, bb, _ = bg
    return (r * a + br * (1 - a), g * a + bgc * (1 - a), b * a + bb * (1 - a), 1.0)


def luminance(rgb):
    def ch(v):
        v = v / 255.0
        return v / 12.92 if v <= 0.03928 else ((v + 0.055) / 1.055) ** 2.4
    r, g, b = (ch(rgb[0]), ch(rgb[1]), ch(rgb[2]))
    return 0.2126 * r + 0.7152 * g + 0.0722 * b


def contrast(fg, bg):
    l1, l2 = luminance(fg), luminance(bg)
    hi, lo = max(l1, l2), min(l1, l2)
    return (hi + 0.05) / (lo + 0.05)


def audit_contrast(tokens: dict, mode: str) -> dict:
    bg_panel = parse_color(tokens["--qz-bg-panel"])
    bg_base = parse_color(tokens["--qz-bg-base"])
    out = {}
    for name in ("--qz-text", "--qz-text-2", "--qz-text-3",
                 "--qz-accent-text", "--qz-err-text", "--qz-warn-text"):
        fg = parse_color(tokens[name])
        if not fg:
            continue
        over_panel = composite(fg, bg_panel)
        over_base = composite(fg, bg_base)
        out[name] = {
            "vs_panel": round(contrast(over_panel, bg_panel), 2),
            "vs_base": round(contrast(over_base, bg_base), 2),
        }
    return {"mode": mode, "raw": tokens, "ratios": out}


def shoot(pw, shots: list, report: dict):
    browser = pw.chromium.launch()
    ctx = browser.new_context(viewport=DESKTOP, device_scale_factor=1)
    pg = ctx.new_page()

    for page_name, theme in shots:
        pg.goto(url(page_name, theme), wait_until="networkidle")
        pg.wait_for_timeout(250)
        # 全页截图假象修正：sticky 操作条在长图里会停在视口底（真实浏览正常）。
        # 截图前置为文档流内位置，见 v1.8 `shoot.py --flat-actions`。
        pg.add_style_tag(content=".cbi-page-actions{position:static !important;}")
        file = OUT / f"{page_name}-{theme}.png"
        pg.screenshot(path=str(file), full_page=True)
        report["screens"].append({"page": page_name, "theme": theme, "file": file.name, **overflow_metrics(pg)})

    # 额外状态：壁纸、半透明
    for extra_name, extra, theme in [
        ("overview-wallpaper-dark", "&wallpaper=1", "dark"),
        ("overview-translucent-dark", "&alpha=50", "dark"),
    ]:
        pg.goto(url("overview", theme, extra), wait_until="networkidle")
        pg.wait_for_timeout(250)
        file = OUT / f"{extra_name}.png"
        pg.screenshot(path=str(file), full_page=True)
        report["screens"].append({"page": extra_name, "theme": theme, "file": file.name, **overflow_metrics(pg)})

    # 桌面侧栏收起
    pg.goto(url("overview", "dark"), wait_until="networkidle")
    pg.evaluate("document.documentElement.classList.add('qz-nav-collapsed')")
    pg.wait_for_timeout(320)
    file = OUT / "overview-collapsed-dark.png"
    pg.screenshot(path=str(file))
    report["screens"].append({"page": "overview-collapsed", "theme": "dark", "file": file.name, **overflow_metrics(pg)})

    # 登录页
    for theme in ("dark", "light"):
        pg.goto(login_url(theme), wait_until="networkidle")
        pg.wait_for_timeout(250)
        file = OUT / f"login-{theme}.png"
        pg.screenshot(path=str(file), full_page=True)
        report["screens"].append({"page": "login", "theme": theme, "file": file.name, **overflow_metrics(pg)})

    # 对比度（暗/浅各取一次 token 快照）
    for theme in ("dark", "light"):
        pg.goto(url("overview", theme), wait_until="networkidle")
        report.setdefault("contrast", []).append(audit_contrast(read_tokens(pg), theme))

    ctx.close()

    # 移动端
    mctx = browser.new_context(viewport=MOBILE, device_scale_factor=1)
    mpg = mctx.new_page()
    for page_name, theme in [("overview", "dark"), ("table", "dark"), ("packages", "light"),
                             ("wireless", "light"), ("thirdparty", "dark")]:
        mpg.goto(url(page_name, theme), wait_until="networkidle")
        mpg.wait_for_timeout(250)
        file = OUT / f"mobile-{page_name}-{theme}.png"
        mpg.screenshot(path=str(file), full_page=True)
        report["screens"].append({"page": f"mobile-{page_name}", "theme": theme, "file": file.name, **overflow_metrics(mpg)})

    mpg.goto(login_url("dark"), wait_until="networkidle")
    mpg.wait_for_timeout(250)
    file = OUT / "mobile-login-dark.png"
    mpg.screenshot(path=str(file), full_page=True)
    report["screens"].append({"page": "mobile-login", "theme": "dark", "file": file.name, **overflow_metrics(mpg)})

    # 移动端抽屉展开
    mpg.goto(url("overview", "dark"), wait_until="networkidle")
    mpg.click("#qz-nav-toggle")
    mpg.wait_for_timeout(320)
    file = OUT / "mobile-drawer-dark.png"
    mpg.screenshot(path=str(file))
    report["screens"].append({"page": "mobile-drawer", "theme": "dark", "file": file.name, **overflow_metrics(mpg)})

    mctx.close()
    browser.close()


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--quick", action="store_true")
    args = ap.parse_args()

    OUT.mkdir(parents=True, exist_ok=True)
    httpd = serve()
    report = {"screens": [], "contrast": []}

    if args.quick:
        shots = [("overview", "dark"), ("form", "dark"), ("table", "dark"), ("thirdparty", "dark")]
    else:
        shots = [(p, t) for p in PAGES for t in ("dark", "light")]

    try:
        with sync_playwright() as pw:
            shoot(pw, shots, report)
    finally:
        httpd.shutdown()

    (OUT / "report.json").write_text(json.dumps(report, ensure_ascii=False, indent=2), encoding="utf-8")

    print(f"screens: {len(report['screens'])} -> {OUT}")
    bad = [s for s in report["screens"] if s["docScrollWidth"] > s["innerWidth"] + 1]
    print("horizontal overflow:", "none" if not bad else bad)
    for c in report["contrast"]:
        print(f"contrast {c['mode']}:")
        for k, v in c["ratios"].items():
            print(f"  {k:18s} panel {v['vs_panel']:5.2f}  base {v['vs_base']:5.2f}")


if __name__ == "__main__":
    main()
