---
name: quartz
sources:
  - ../../../../../theme/luci-theme-quartz/root/www/luci-static/quartz/cascade.css
  - ../index.html
---

# Quartz (luci-theme-quartz v2.2.1)

Design-system file for the design skill. Token values mirror the production theme; the two
`-bg` button tokens are accessibility-derived fill colors (white text ≥4.5:1), not new theme
surfaces. Dark values are listed as `*-dark` for the lint; the page overrides the same custom
properties under `html[data-darkmode="true"]`.

## Colors

| Token | Value | Use |
| --- | --- | --- |
| `--qz-bg-base` | `#ededf0` | 窗口底色（亮） |
| `--qz-bg-base-dark` | `#0e0e10` | 窗口底色（暗） |
| `--qz-bg-panel-rgb` | `rgb(255, 255, 255)` | 面板/卡片（亮） |
| `--qz-bg-panel-rgb-dark` | `rgb(34, 34, 36)` | 面板/卡片（暗） |
| `--qz-bg-well-rgb` | `rgb(236, 236, 240)` | 输入井/下沉面（亮） |
| `--qz-bg-well-rgb-dark` | `rgb(23, 23, 25)` | 输入井/下沉面（暗） |
| `--qz-bg-raised` | `#ffffff` | 抬升面/按钮（亮） |
| `--qz-bg-raised-dark` | `#3a3a3d` | 抬升面/按钮（暗） |
| `--qz-chrome-rgb` | `rgb(250, 250, 252)` | 侧栏/顶栏 chrome（亮） |
| `--qz-chrome-rgb-dark` | `rgb(30, 30, 33)` | 侧栏/顶栏 chrome（暗） |
| `--qz-chrome-solid` | `#fafafc` | 无模糊回退（亮） |
| `--qz-chrome-solid-dark` | `#141416` | 无模糊回退（暗） |
| `--qz-scrim` | `rgba(244, 244, 246, .58)` | 模态遮罩（亮） |
| `--qz-scrim-dark` | `rgba(13, 13, 15, .58)` | 模态遮罩（暗） |
| `--qz-border` | `rgba(0, 0, 0, .075)` | 常态描边（亮） |
| `--qz-border-dark` | `rgba(255, 255, 255, .085)` | 常态描边（暗） |
| `--qz-border-strong` | `rgba(0, 0, 0, .13)` | 强描边（亮） |
| `--qz-border-strong-dark` | `rgba(255, 255, 255, .14)` | 强描边（暗） |
| `--qz-text` | `rgba(0, 0, 0, .88)` | 正文/标题（亮） |
| `--qz-text-dark` | `rgba(255, 255, 255, .94)` | 正文/标题（暗） |
| `--qz-text-2` | `rgba(0, 0, 0, .56)` | 次要文本 ≥4.5:1（亮） |
| `--qz-text-2-dark` | `rgba(255, 255, 255, .66)` | 次要文本（暗） |
| `--qz-text-3` | `rgba(0, 0, 0, .34)` | 仅装饰/禁用（亮） |
| `--qz-text-3-dark` | `rgba(255, 255, 255, .38)` | 仅装饰/禁用（暗） |
| `--qz-accent` | `#007aff` | 主题强调色（亮） |
| `--qz-accent-dark` | `#0a84ff` | 主题强调色（暗） |
| `--qz-accent-text` | `#0062cc` | 链接/小字强调 ≥4.5:1（亮） |
| `--qz-accent-text-dark` | `#6cb4ff` | 链接/小字强调（暗） |
| `--qz-primary-bg` | `#0062cc` | 主按钮填充；白字 ≥4.5:1（亮） |
| `--qz-primary-bg-dark` | `#0a5bbf` | 主按钮填充（暗） |
| `--qz-danger-bg` | `#b3261e` | 危险确认按钮填充；白字 ≥4.5:1 |
| `--qz-ok` | `#248a3d` | 成功状态点（亮） |
| `--qz-ok-dark` | `#32d74b` | 成功状态点（暗） |
| `--qz-warn` | `#b25000` | 警告状态点/文字（亮） |
| `--qz-warn-dark` | `#ff9f0a` | 警告状态点/文字（暗） |
| `--qz-err` | `#d70015` | 错误/危险（亮） |
| `--qz-err-dark` | `#ff453a` | 错误/危险（暗） |
| `--qz-focus` | `rgba(0, 122, 255, .30)` | 焦点环（亮） |
| `--qz-focus-dark` | `rgba(10, 132, 255, .35)` | 焦点环（暗） |
| `--qz-hover` | `rgba(0, 0, 0, .04)` | hover 叠加（亮） |
| `--qz-hover-dark` | `rgba(255, 255, 255, .05)` | hover 叠加（暗） |
| `--qz-active` | `rgba(0, 0, 0, .08)` | active 叠加（亮） |
| `--qz-active-dark` | `rgba(255, 255, 255, .10)` | active 叠加（暗） |
| `--qz-shadow-modal` | `rgba(0, 0, 0, .35)` | 模态阴影（唯一阴影） |
| `--qz-shadow-modal-dark` | `rgba(0, 0, 0, .55)` | 模态阴影（暗） |

## Fonts

| Token | Value | Use |
| --- | --- | --- |
| `--qz-font-sans` | `"MiSans VF", -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans CJK SC", sans-serif` | 正文/标题 |
| `--qz-font-mono` | `ui-monospace, "SF Mono", SFMono-Regular, Menlo, Consolas, "Noto Sans Mono CJK SC", monospace` | 技术数值 |

## Spacing

| Token | Value | Use |
| --- | --- | --- |
| `--qz-space-1` | `4px` | 最小间距 |
| `--qz-space-2` | `6px` | 图标与文字 |
| `--qz-space-3` | `8px` | 控件内/按钮组 |
| `--qz-space-4` | `10px` | 紧凑行 |
| `--qz-space-5` | `12px` | 卡片/网格间距 |
| `--qz-space-6` | `16px` | 卡片内边距 |
| `--qz-space-7` | `24px` | 页面边距 |
| `--qz-space-8` | `32px` | 大区块 |

## Radii

| Token | Value | Use |
| --- | --- | --- |
| `--qz-radius-lg` | `16px` | shell/模态/登录卡 |
| `--qz-radius` | `12px` | 卡片 |
| `--qz-radius-sm` | `8px` | 按钮/输入/chip |

## Usage

- Only these tokens for color, font, spacing and radii. The theme's `--qz-*` tokens are the single source of truth.
- Accent is used for primary actions, focus and active navigation; status colors only on dots, labels and 4px KPI bars, never as a card background.
- `--qz-text-3` is decorative/disabled only; readable text starts at `--qz-text-2`.
- Dark mode overrides the same custom properties under `html[data-darkmode="true"]`; values above with `-dark` document the dark pair.
- Buttons: `--qz-primary-bg` / `--qz-danger-bg` are accessibility-derived fills (white text ≥4.5:1); do not use `--qz-accent` as a fill with white 12px text.
- No gradients, no glow, no pill shapes except 7px status dots; shadows only on modals.
