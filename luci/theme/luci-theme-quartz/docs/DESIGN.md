# luci-theme-quartz 设计规范

**版本**: v2.2.1
**日期**: 2026-11-30（v2.2.1：2026-11-30；v2.2：2026-11-30；v2.1：2026-11-29；v2.0：2026-11-29；v1.8：2026-11-04；v1.7：2026-11-02；v1.6：2026-10-25；v1.3：2026-10-14）
**状态**: **v2.2.1 已落地（2026-11-30）**——在 v2.2 基础上按用户反馈**回退自动双列**（2K 保持原本单列，只限宽），并修正表单按钮/表格行内操作的间距与对齐；保留侧栏 64px 图标 rail、搜索间距、2K 控件限宽、9:18 页签单行滚动/无线卡。NL68K 真机 2K 54 页、9:18 54 页 top + 14 页全页、1440 54 页扫描，0 横向溢出、0 重复页头。v1.8 的 W2.0–W2.15 全部保留。v2.2.1 在 v2.2 基础上把配置范围调整为「界面不透明度 20–100 / 模糊强度 0–80」，以本节、§10 W2.18、§13 与 `cascade.css` 的 `§14–§18` 为准。
**依据**: TDD §3.3（`QuartzWrt-Builder/docs/TDD.md`）；视觉参照 [macOS Vibrancy · StyleKit](https://www.stylekit.top/zh/styles/macos-vibrancy)（2026-10-12 抓取提取）；v2 外部依据见 [`docs/DESIGN-V2-DRAFT.md`](DESIGN-V2-DRAFT.md) §1（Apple Liquid Glass/HIG、NN/g、WCAG、LuCI 25.12 契约）

> **v2.2.1（2026-11-30）**：侧栏收起按钮在侧栏内、桌面 64px 图标 rail；搜索图标/placeholder 间距钉死；2K 长表单**保持单列**（v2.1 的自动双列按反馈回退），只做控件限宽/qmodem 33% 列收紧/包描述限宽；9:18 页签单行横滚、无线概览一行一卡；表单/按钮/表格行内操作按 4/6/8/10/12/16/24/32 间距阶修正；配置范围为界面不透明度 20–100 / 模糊 0–80。设计依据/页面矩阵见 [`docs/DESIGN-V2-DRAFT.md`](DESIGN-V2-DRAFT.md)；真机证据 `dev/draft-v2/shots/{audit-2k,audit-9x18,audit-1440}/`。**AI 辅助设计工作法见 §13**；v1.8 的 §2–§4 数值条目以 §2/§3 当前值 + §10 W2.16–W2.18 为准。

---

## 0. 定位

`luci-theme-quartz` 是 QuartzWrt 的全局 LuCI 主题：负责全部页面的换皮（含第三方 LuCI 应用），并为 WP-3 Dashboard 提供 token 与容器约定。

视觉方向（用户定案）：参照 **macOS Vibrancy** —— 以"克制"换质感。层级靠三级灰阶与 1px 半透明描边区分，不靠渐变、发光或重阴影；模糊只服务于固定 chrome（侧边栏 / 顶栏 / 模态）。

参考稿为**暗色原生**（不含浅色规范）；本项目采用**双模**：浅色按 macOS 亮色语义色板派生，遵循同一材质体系与克制规则，不做机械反相。

## 1. 设计语言（硬规则）

| # | 规则 |
| :--- | :--- |
| 1 | 禁止渐变、发光、装饰性动画（pulse/bounce/spin） |
| 2 | 阴影 ≤2px 扩散、仅模态使用；深度一律用灰阶层级 + 1px 描边表达 |
| 3 | 边框一律 1px，透明度 .08 / .12 两档 |
| 4 | 卡片 12px；shell / 登录页 / 模态 16px；按钮/输入框 8px；禁止胶囊化（细小状态圆点除外） |
| 5 | 过渡仅挂 color / background-color / border-color / opacity，160ms `cubic-bezier(.2,0,0,1)`；仅侧栏抽屉允许 transform；禁止缩放类动效 |
| 6 | 按压反馈用 opacity .8，禁止上浮/缩放 |
| 7 | 彩色只用于文字高亮、状态色与主按钮（accent），禁止彩色背景块 |
| 8 | `prefers-reduced-motion` 时移除全部过渡 |

## 2. Token 层（暗/浅双模）

命名空间 `--qz-*`，与 WP-3 Dashboard 的 Tailwind 前缀约定共用；Dashboard 构建配置直接消费这些变量，保证"主题定义 token、Dashboard 只引用"的单一来源。

### 2.1 背景与材质

| Token | 暗色 | 浅色 | 用途 |
| :--- | :--- | :--- | :--- |
| `--qz-bg-base` | `#0e0e10` | `#ededf0` | 窗口底色（壁纸层之上、面板之下；与 chrome 拉开层级） |
| `--qz-bg-panel` | `rgba(34,34,36,α)` | `rgba(255,255,255,α)` | 内容面板、卡片、字段集（α = `--qz-panel-alpha`，默认 1） |
| `--qz-bg-raised` | `#3a3a3d` | `#ffffff` + 描边 | 按钮等抬升元素（保持不透明） |
| `--qz-bg-well` | `rgba(23,23,25,α)` | `rgba(236,236,240,α)` | 输入框、代码块等"下沉"面 |
| `--qz-chrome` | `rgba(30,30,33,α×.76)` | `rgba(250,250,252,α×.78)` | 侧边栏 / 顶栏 / 页面操作条 / 页脚 / 模态遮罩，叠加 `blur(24px) saturate(1.5)`；**透明度与内容面板同源**（`.78`/`.76` 是 `α=1` 时的基准值，配置调低时整界面同步变透，chrome 恒比面板更透） |
| `--qz-scrim` | `rgba(13,13,15,.58)`（壁纸模式 .66） | `rgba(244,244,246,.58)` | 壁纸与内容之间的压暗/提亮层（保证对比度） |
| `--qz-content-bg` | = `--qz-bg-panel` | = `--qz-bg-panel` | **壁纸模式内容面**：严格跟随 `panel_opacity`（= `rgba(var(--qz-bg-panel-rgb), α)`），不是独立透明度；仅作为命名 hook |

暗色三级灰直接取自参考稿。浅色不反相：macOS 亮色下"抬升"是白、面板也是白（靠描边区分），"下沉"面用灰（systemGray6 系）。

### 2.2 描边与文字

| Token | 暗色 | 浅色 | 用途 |
| :--- | :--- | :--- | :--- |
| `--qz-border` | `rgba(255,255,255,.085)` | `rgba(0,0,0,.075)` | 常态描边、分隔线 |
| `--qz-border-strong` | `rgba(255,255,255,.14)` | `rgba(0,0,0,.13)` | 重点描边、按钮 |
| `--qz-text` | `rgba(255,255,255,.94)` | `rgba(0,0,0,.88)` | 正文、标题 |
| `--qz-text-2` | `rgba(255,255,255,.66)` | `rgba(0,0,0,.56)` | 次要信息（目标 ≥4.5:1） |
| `--qz-text-3` | `rgba(255,255,255,.38)` | `rgba(0,0,0,.34)` | 仅装饰/禁用/图标（可读文本不用） |

对比度约束：`--qz-text-3` 暗色下约 3.8:1，**只准用于禁用态与装饰性标签**；任何可读内容最低 `--qz-text-2`（暗色 ≈8:1、浅色 ≈4.7:1）。

### 2.3 强调、状态与交互

| Token | 暗色 | 浅色 | 备注 |
| :--- | :--- | :--- | :--- |
| `--qz-accent` | `#0a84ff` | `#007aff` | macOS 系统蓝 亮/暗配对 |
| `--qz-ok` | `#32d74b` | `#248a3d` | 成功（浅色加深以保对比） |
| `--qz-warn` | `#ff9f0a` | `#b25000` | 警告 |
| `--qz-err` | `#ff453a` | `#d70015` | 错误/危险 |
| `--qz-focus` | `rgba(10,132,255,.35)` | `rgba(0,122,255,.30)` | 焦点环：`0 0 0 3px`，用于输入框/按钮/链接 |
| `--qz-accent-text` | `#6cb4ff` | `#0062cc` | 小字号链接/文本型按钮专用（实测 7.27:1 / 5.80:1）；填充仍用 `--qz-accent` |
| `--qz-err-text` | `#ff8a80` | `#c8141f` | 小字号危险操作文字（实测 6.96:1 / 5.87:1）；填充仍用 `--qz-err` |
| `--qz-warn-text` | `#ffb340` | `#9a4d00` | 顶栏 Refreshing 等警告文字（实测 8.90:1 / 6.11:1） |
| hover 叠加 | `rgba(255,255,255,.05)` | `rgba(0,0,0,.04)` | 列表项/侧边栏项/普通按钮 |
| active 叠加 | `rgba(255,255,255,.10)` | `rgba(0,0,0,.08)` | 选中态 |

### 2.4 形状与字体

| Token | 值 |
| :--- | :--- |
| `--qz-radius-lg` / `--qz-radius` / `--qz-radius-sm` | `16px`（shell/登录/模态）/ `12px`（卡片）/ `8px`（控件） |
| `--qz-shell-gap` / `--qz-sidebar-w` / `--qz-sidebar-rail` / `--qz-topbar-h` | `12px` / `232px`（≤1100px 收窄 218px）/ `64px`（收起图标 rail）/ `52px` |
| `--qz-blur` | v2 视觉基准 `24px`；配置包默认仍为 `20`（现有设备沿用 20，header 内联覆盖），配置范围 0–80 |
| `--qz-font-sans` | `"MiSans VF", -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans CJK SC", sans-serif` |
| `--qz-font-serif` | `"Iowan Old Style", "Palatino Linotype", "Songti SC", "Noto Serif CJK SC", SimSun, Georgia, serif` |
| `--qz-font-mono` | `ui-monospace, "SF Mono", SFMono-Regular, Menlo, Consolas, "Noto Sans Mono CJK SC", monospace` |

字体策略（2026-11-30 用户拍板，**推翻 v1.0 的"零 webfont"定案**）：功能 UI 默认 **MiSans VF**（可变字重 150–700，主题用到的 400/500/550/600/650 全部命中而非合成），以 **GB2312 子集 WOFF2**（`root/www/luci-static/quartz/fonts/MiSansVF-GB2312.woff2`，4.06MB，7649 字形）随包分发，`@font-face` 声明 `font-display: swap`，`header.ut` 预加载。子集外字符（生僻字/用户输入）自动回退系统栈。衬线仍仅用于登录页 / Dashboard hero 等"品牌时刻"；IP / MAC / 吞吐率 / 日志 / 代码块等技术数值仍走等宽栈。

字体许可：MiSans 为小米免费商用字体，嵌入软件须注明；主题页脚已注明并随字体附 `MiSans-LICENSE.pdf`。**字体资产不属于本主题包 Apache-2.0 范围**；生成与来源见 `dev/fonts/README.md`。

## 3. LuCI 组件映射

```
┌──────────────┬───────────────────────────────┐
│ 侧边栏 chrome │ 顶栏 chrome（固定，blur）        │
│ 固定 + blur   ├───────────────────────────────┤
│              │ 内容区 bg-base                  │
│              │  └ 字段集/卡片 bg-panel + 描边   │
│              │    输入 bg-well  按钮 bg-raised  │
└──────────────┴───────────────────────────────┘
  最底层：壁纸层（噪点或用户壁纸）+ scrim
```

| LuCI 元素 | 样式落点 |
| :--- | :--- |
| 侧边栏 mainmenu / 顶栏 | **浮动 glass shell**：侧栏 `inset:12px auto 12px 12px`、宽 232px、16px 圆角；顶栏 `top/right:12px`、高 52px、14px 圆角；`--qz-chrome` + `blur(24px) saturate(1.5)`；品牌区 + 页面搜索（`Ctrl/⌘K`，图标/文字 32px 间距）+ 15px 线性图标（未知回退圆点）；激活项 active 叠加 + 2px accent 内条；**桌面收起 = 64px 图标 rail**（侧栏底部 `#qz-sidebar-collapse` 切换，顶栏汉堡桌面隐藏；rail 只留图标 + `title` 提示 + group 分隔线；内容/顶栏/页脚让位 88px）；移动端该按钮关闭抽屉 |
| 页头（v2 新增） | `menu-quartz.js` 注入 `.qz-page-head`：类别 eyebrow → 页面 h1（优先页面级 h2，其次菜单标题）→ 可选说明/操作；原页面级 h2 加 `.qz-h2-hidden` 隐藏；Dashboard 与 404 跳过 |
| 侧边栏开合（顶栏汉堡） | 窄屏(≤900px)：268px 浮动抽屉（`html.qz-nav-open` + 遮罩，默认收起）；桌面(>900px)：收起切换（`html.qz-nav-collapsed`，侧边栏左移 + 顶栏/内容列/页脚让位），选择存 localStorage、header 首绘前恢复 |
| 内容区背景 | `--qz-bg-base`；内容列 `margin-left: 12+232+12`、padding `88px 24px 24px`；**全宽内容轨**：`#view` / `#tabmenu` / `.cbi-map` 均不设 max-width，页签与所有卡片共用 `#maincontent` 可用宽度（W2.15，撤销 W2.14 的 1400 上限）；`#view` 内**任意非嵌套** `.cbi-section` 始终按面板卡片处理（`--qz-bg-panel` + padding/描边/圆角；`.nft-table > .cbi-section` 纯标题行除外）；壁纸模式：上述区段改用 `--qz-content-bg`，正文不再直接压在壁纸上 |
| 字段集 fieldset / cbi-section / 卡片 | `--qz-bg-panel` + 1px `--qz-border` + `--qz-radius`；**保持原有单列布局**；≥1800px 仅限控件宽度（输入 ≤720px、select ≤520px、textarea ≤1000px），不自动改双列（v2.2 按用户反馈回退） |
| 输入类（cbi-input-*、下拉、textarea） | `--qz-bg-well` + `--qz-border`；focus 时边框提亮 + `--qz-focus` 环 |
| 按钮（cbi-button） | 普通 = `--qz-bg-raised`（浅色配描边）；主按钮（-apply/-save/-action）= accent 实心白字；危险操作 = `--qz-err` |
| 表格（cbi-table / table） | 容器 panel；表头 11px/600 `--qz-text-2` + `thead` sticky（top 80px）；行 10px 内边距、行 hover 叠加；`td.right` 数值右对齐 + tabular-nums；长值 `overflow-wrap:anywhere`；≤900px 时区段卡片横向滚动（排除含 `.cbi-dropdown` 的区段，避免裁剪浮层） |
| 表格卡片化（≤600px，v2） | `menu-quartz.js` 为有表头的表回填 `td[data-title]` 并加 `.qz-cardtable`：一行一卡、字段名/值两列、首列作卡标题、操作列右对齐；有表头无数据的表加 `.qz-emptytable` 隐藏列头；软件包描述单行省略；无表头表（如接口总览）保持 v1.8 专项布局 |
| Tabs（cbi-tabmenu / #tabmenu） | **分段控件**：well 底 + 3px padding + 10px 圆角；选中项白/抬升底 + 1px 描边 + 文字提亮，不用彩色底；≤600px **单行横向滚动**（`li` 不伸缩、`a` 不换行），长标签不压成多行 |
| 页面操作条 | **浮动圆角条**：`position:sticky; bottom:12px`、12px 边距、14px 圆角、`--qz-chrome` + blur；主按钮在右；W2.12 视口高度链保留，短页仍钉窗口底 |
| 模态（cbi-modal） | 遮罩 = scrim + blur；面板 = `--qz-bg-panel` + `--qz-radius` + 2px 阴影（阴影唯一使用点） |
| 通知（LuCI ui.js） | 深/浅面板 + 左侧 2px 状态色条（彩色仅作提示条，不作底） |
| 徽标 / Badge | 8px 圆角矩形 + 状态色文字 |
| 页脚（版本行） | **浮动页底 chrome**：内容列右缩 12px、12px 圆角、`--qz-chrome` + blur；`--qz-text-2` + 11.5px 保持"页脚注脚"层级；与浮动操作条各自成条（W2.11 的合并语义由 v2 浮动条取代） |
| 布局（视口高度链，W2.12） | `body:has(#maincontent)` → `#maincontent` → `#view:has(> .cbi-page-actions)` 依次 flex 列 + `flex:1`，操作条 `margin-top: auto` 吃掉余量 → **「贴底操作条 + 页脚」在短页也钉在窗口底**；长页余量为 0、`auto` 归零，滚动贴底行为与旧版一致。限定在「有内容区/有操作条」的页面 → 登录页（空白页）与只读视图（仪表盘等无操作条）布局零变化 |
| 登录页 | 品牌时刻：噪点/壁纸直出 + 360px chrome 材质卡片（16px 圆角、56px 切面宝石、衬线 wordmark）；输入框 36px、focus 3px ring；减少透明度时实底回退 |
| 移动端抽屉 | ≤900px 浮动抽屉（宽 268、12px 内缩、16px 圆角）与桌面侧边栏同源使用 `--qz-chrome`；透明度严格跟随 `panel_opacity`；≤600px 触控目标 ≥38–44px；表单标签逐行堆叠 |
| 图表（暗色，v2 新增） | 实时图容器与 `#channel_graph` 的上游白底在暗色下用 `filter: invert(1) hue-rotate(180deg)` 转深底浅字；浅色模式保持原样；仅命中 `data-darkmode=true` |
| 下拉控件 | 带描述的 ListValue：`.hide-open` 收起显示标题、`.hide-close` 展开显示描述（与 bootstrap 同款），避免标题/描述重叠 |
| 表格行内操作 | `.table` / `.cbi-section-table` 内的 `-action` 改为描边 + `--qz-accent-text`，仅页面级 `-apply/-save` 保持 accent 实心 |
| 第三方容器区段 | `.cbi-map` 内任意非区段 div 直接包裹的 `.cbi-section`（排除嵌套在区段内的）按面板卡片处理，覆盖 qmodem `#modem_info_container`、自定义 tab 内容、SIM 卡短信外层容器；qmodem 自定义内容容器 `#at_interface_container` / `#sms-list-content` / `#sim_switch_container` 也按内容面卡片处理；`.copyright-section` 在未分层兜底中统一为内容面；自定义 tab 条 `#maincontent > #tabmenu` 在壁纸模式下也套内容面 |

**版式密度**：参考稿是 hero 大标题、大间距的展示型页面；LuCI 是高密度管理界面。风格 DNA 全盘保留，版式按管理界面重设——正文基准 14px（text-sm），大标题体系仅登录页与 Dashboard hero 使用。

## 4. 背景与壁纸

Vibrancy 需要"可模糊之物"：内容从 chrome 下滚过是其一，背景层是其二。

- **默认**：极低对比度石英噪点纹理（可平铺，暗/浅两变体，各 <2KB）。既是"石英质感"的字面落地，又为模糊提供材质采样；不违反禁渐变规则（噪点非渐变）。
- **用户自备壁纸**（用户定案；**上传 UI 见 §5.1，W2.9 已落地**）：
  - 实现：`theme.js` 用一次 `Image()` 探测 `/quartz-wallpaper/wallpaper.jpg`，命中则置 `html[data-qz-wallpaper]`；CSS 据此打开壁纸层（`body::before`）与 scrim 层（`body::after`）。无壁纸时探测即一次 404，可接受。
  - 状态即文件：**存在即启用**，不占 uci 选项；上传/替换/移除都在配置页完成（§5.1）。
  - 踩坑记录：自定义属性中的相对 URL 按声明位置解析，壁纸与预览中的图片 URL 一律使用**绝对路径**。
  - 投放目录 `/www/quartz-wallpaper/` **独立于主题包**，apk 包升级不会覆盖用户文件；配置包投放 `/lib/upgrade/keep.d/quartz-wallpaper`，固件 sysupgrade 后同样保留。
  - scrim 层压在壁纸之上保证文字对比度；`prefers-reduced-transparency` 时壁纸与模糊整体退化为纯色。
  - 约束（上传 UI 落实，DESIGN 原建议项）：源文件 ≤25MB（解码前拒绝，解码炸弹护栏）、最长边收敛到 ≤1920px、统一转 JPEG（透明通道压平到 `#1c1c1e`）、逐档降质至 ≤2MB。落盘文件固定为 `wallpaper.jpg` 名字与 `.jpg` URL，格式由客户端转码保证。
  - **缓存语义（已知边界）**：URL 固定，无版本号。上传方在本页即时生效（带 `?v=<md5>`）；其他已打开的设备在“旧图仍在启发式新鲜期内”可能短暂显示旧壁纸，强制刷新即恢复（配置页已提示）。如需彻底消除，改进方向是服务端把文件 mtime 注入模板（`header.ut` 用 ucode `stat()` 输出 `data-qz-wallpaper-ver`，见 §12）。

## 5. 双模机制（已对齐基座原生机制，源码核实）

基座 LuCI 25.12 原生提供 `html[data-darkmode="true|false"]` 外观开关（luci-theme-bootstrap 同款），且生态应用（OpenClash、luci-mod-dashboard 等）均以此属性响应暗色。本主题直接对齐该机制，不自造一套：

- `ucode/template/themes/quartz/header.ut` 内联脚本在首绘前设定 `data-darkmode` 与 `data-qz-mode`：`localStorage('qz-theme')` 手动选择优先，否则跟随 `prefers-color-scheme`（避免闪烁）。
- 顶栏三态切换钮（跟随系统 / 深 / 浅）由 `theme.js` 维护；`color-scheme` 随模式同步，原生控件与滚动条自动适配。
- 主题注册：`luci.themes.Quartz=/luci-static/quartz`（uci-defaults 注册；全新安装时设为默认，升级不覆盖用户选择）。模板按 `themes/$(basename mediaurlbase)/` 解析为 `ucode/template/themes/quartz/*.ut`。
- **兼容层**：cascade.css 同时提供 bootstrap 旧变量名（`--background-color-*` / `--text-color-*` / `--border-color-*` / `--primary-color-*` / `--error/success/warn-*` 等）到 `--qz-*` 的别名映射，引用旧变量的第三方应用自动适配双模与 Quartz 色板。
- **布局工具类语义（对齐 bootstrap，`0c6f665`）**：`.pull-left/.pull-right` 才是浮动；`.left/.right` 是 `text-align`（`!important`）——LuCI 标记大量以 `td.left`/`td.right` 表示文本对齐，若按浮动实现会把真实表格单元格 block 化（行宽/分隔线/底色半途而止，见 WORKPLAN 坑位 #22）。
- 跨设备持久化（uci）列为后续增强。

### 5.1 外观配置包（luci-app-quartz-config）

> **配置页视图版本化（v2.2.1）**：LuCI 的 view JS URL 带的是 LuCI 核心版本（`?v=...`），主题/配置包更新不改变该 URL，浏览器会缓存旧 `config.js`（用户实测保存仍提示 50–100）。因此视图文件使用版本化名 `config-v221.js`，菜单 path 同步 `quartz/config-v221`；旧 `config.js` 删除。后续修改配置页时同步 bump 文件名/path。

主题的可配置项由**独立配置包**提供（用户定案）：主题本体不含设置界面，未安装配置包或读取失败时一律回退内置默认值，两者可独立工作。

| 选项（`/etc/config/quartz`，section `theme`） | 范围 | 默认 | 作用 |
| :--- | :--- | :--- | :--- |
| `panel_opacity` | 20–100 (%) | 100 | **全界面不透明度**：内容面板/输入井 + chrome（侧边栏/顶栏/页面操作条/登录卡，见 §2.1 chrome 行）；<100% 时自动启用面板毛玻璃（`html[data-qz-translucent]`） |
| `blur` | 0–80 (px) | 20 | `--qz-blur`：侧边栏、顶栏与半透明面板的背景模糊量 |
| `default_mode` | auto / dark / light | auto | 首次访问者的默认外观（浏览器内手动选择优先） |

- **生效路径**：`header.ut` 每次渲染读出 uci，输出 `<style>:root{--qz-panel-alpha;--qz-blur}</style>` 与 `data-qz-translucent` / `data-qz-default` 属性；保存后下次页面加载生效，无需重启服务。**ucode 整除陷阱**：`panel_opacity / 100` 在 ucode 里是**整数除法**（两侧都是 int 时），`50/100 → 0`——`--qz-panel-alpha: 0` 会让面板全透明，必须写成 `/ 100.0`（2026-10-14 用户实测反馈修复，见 §12）。
- **chrome 与面板同源（2026-10-14）**：`--qz-chrome = rgba(var(--qz-chrome-rgb), calc(var(--qz-panel-alpha) * var(--qz-chrome-base-alpha)))`——设计基准 `.72`/`.80` 即 `α=1` 时的取值，配置调低时侧边栏/顶栏/操作条/登录卡同步变透（chrome 恒比面板更透，材质层级不变）；`α=1` 时与旧值逐字节等价，默认观感零变化。
- **性能**：面板毛玻璃仅在半透明时挂 `backdrop-filter`（见 §6）；不透明状态下零额外合成开销。
- **预览**：`dev/preview.html` 右下角提供等价滑杆（面板透明度 / 模糊强度），可实时体验。
- 配置页位于 LuCI「系统 → Quartz Theme」（menu.d `admin/system/quartz-config`）。
- `quartz-defaults` 元包同时依赖主题与配置包（随发行版默认携带，可在 LuCI 主题选择器切换）。

**壁纸管理（W2.9）**——配置页第二块，**不占 uci 选项**（状态即文件，见 §4）：

| 动作 | 机制 | 落地文件 |
| :--- | :--- | :--- |
| 上传/替换 | 浏览器内 canvas 收敛（≤1920px / JPEG / ≤2MB，源图 ≤25MB 护栏）→ `cgi-upload` multipart → 同请求 `filemode=644`（cgi-upload 默认 0600，uhttpd 拒发非全局可读文件） | `/www/quartz-wallpaper/wallpaper.jpg` |
| 移除 | rpcd `file remove`（NotFound 视为已达成，幂等） | 同上（`.placeholder` 保证目录仍在） |
| 状态/预览 | rpcd `file stat`（体积/更新时间）+ 图片自带尺寸，预览 URL 带 `?v=<mtime>` 缓存失效；上传后本页即时生效（改写 `:root` 的 `--qz-wallpaper-on` 与 `[data-qz-wallpaper]`），无需保存表单 | — |

- **ACL 最小化**（`acl.d`）：只逐字授权 `/www/quartz-wallpaper/wallpaper.jpg` 这一个路径（read/list/write/remove）+ 所需 ubus 方法（`file` 的 `stat`/`remove`）与 `cgi-io upload`；目标路径是常量，用户输入不参与路径构造（同 footstrap 的安全姿势）。
- **不随升级覆盖**：`root/www/quartz-wallpaper/.placeholder` 只为随包创建目录（用户文件与包文件同名与否都不会被 apk 删除）；`root/lib/upgrade/keep.d/quartz-wallpaper` → 固件 sysupgrade 后保留 `/www/quartz-wallpaper`（与 bandix/qmodem 同机制）。
- **验收**：`dev/wallpaper-e2e.py`（Playwright + VM，15/15：初始态 / 上传收敛 1920x1080 / 落盘 JPEG 200+魔数 / 本页即时生效 / 跨页探测命中 / 替换 md5 变化 / 移除 404 与回落 / 无 JS 异常）；证据 `dev/shots/vm-wallpaper/`。

## 6. 性能护栏

| 项 | 约束 |
| :--- | :--- |
| blur 范围 | 默认仅固定 chrome 与模态遮罩；面板毛玻璃为用户显式开启（默认关闭）；开启后滚动面板参与模糊，弱机型可通过配置包调低 blur 或保持 100% 不透明 |
| 回退 | `@supports not (backdrop-filter: blur(1px))` → chrome 用不透明 `--qz-bg-panel` |
| 体积预算 | cascade.css raw ≤106KB / gzip ≤26KB（v2.2 实测 99,870 B / 24,349 B；**v2.3 overview + v2.4 MiSans 后 105,138 B / 25,600 B**）；主题 JS <16KB（v2.2 实测 menu 13,994 B + theme 5,979 B）；噪点图 <2KB；字体 **MiSansVF-GB2312.woff2 4.06MB**（一次性首屏，浏览器缓存；woff2 已压缩，镜像净增≈同值） |
| 动效 | 仅颜色过渡，无 transform 动画 |
| 无障碍 | `prefers-reduced-motion` 去过渡；`prefers-reduced-transparency` 去模糊与壁纸 |

## 7. dev/preview.html（评审与回归）

开发目录 `dev/`（**不进安装包**；luci.mk 只收集 htdocs / luasrc / root / po）。单页静态渲染：token 色板、双模切换、cbi 控件样张（输入/按钮/表格/tabs/模态/通知）、侧边栏 + 顶栏布局、登录页、壁纸三态（噪点 / 自备壁纸 / 减少透明度）。

用途：设计评审不用等固件构建；后续换皮以此为视觉回归基线。

## 8. 包结构

```text
luci/theme/luci-theme-quartz/
├── Makefile                     # include $(TOPDIR)/feeds/luci/luci.mk
├── docs/DESIGN.md               # 本文件
├── dev/                         # 开发资源（不进安装包）
│   ├── preview.html             # 主界面设计预览（加载真实 cascade.css）
│   ├── preview-login.html       # 登录页预览（壁纸品牌时刻）
│   ├── gen-assets.py            # 噪点纹理生成（纯标准库，可复现）
│   ├── wallpaper-sample.svg     # 示例壁纸（仅预览用）
│   └── shots/                   # 渲染基准截图（评审与视觉回归）
├── root/
│   ├── www/luci-static/quartz/  # 静态资源（走 root/ 原样安装，见下方说明）
│   │   ├── cascade.css          # 全部样式（手写 CSS，双模 token + cbi 全组件）
│   │   ├── theme.js             # 三态外观切换 / 壁纸探测 / 侧边栏开合（窄屏抽屉 + 桌面收起）
│   │   ├── noise-dark.png / noise-light.png   # 石英噪点（各 <2KB，96px 可平铺）
│   │   └── logo.svg             # 切面宝石标记（方案 B，2026-10-12 暂定）
│   └── etc/uci-defaults/40-luci-theme-quartz   # 注册主题 + 首装设默认
├── htdocs/luci-static/resources/
│   ├── menu-quartz.js           # 侧边栏菜单（改自 menu-bootstrap.js）
│   └── view/quartz/sysauth.js   # 登录视图（注入品牌区）
└── ucode/template/themes/quartz/
    └── header.ut / footer.ut / sysauth.ut  # LuCI 25.12 的 ucode 模板（非旧式 .htm）
```

**静态资源的安装路径（构建期处理链，2026-10-12 容器实测）**：LuCI 构建在 `htdocs/` 安装路径上会跑两个遗留压缩器——csstidy（CSS）与 classic jsmin（JS）。**csstidy 1.x 不认识 CSS `@layer`**：它带 `--remove_last_semicolon` 运行，会剥掉 `@layer theme, base, …;` 语句的分号，导致整张样式表解析失败、主题完全失效（正是"真机全裸"事故的根因）。因此本包的静态资源（含需要入层的 cascade.css）**走 `root/www/` 原样安装**，绕开压缩器；JS 保留在 `htdocs/`（JsMin 实测无损，但**约束：本包 JS 必须保持 ES5 兼容写法**）。其他后续要发现代 CSS（尤其 Tailwind 产物）的包请遵循同一规则，或由 WP-1 统一评估关闭 `CONFIG_LUCI_CSSTIDY`。

主题骨架结构以 luci-theme-bootstrap 为底（Apache-2.0，兼容性最稳）；CSS 100% 自研。注意 25.12 的 LuCI 模板体系已是 **ucode 模板（`.ut`，位于 `ucode/template/themes/<主题名>/`）**，旧式 `luasrc/view/themes/*.htm` 不再适用；`luci.mk` 会把 `ucode/` 安装到 `/usr/share/ucode/luci/`。

配套配置包（独立安装，主题可脱离它工作）：

```text
luci/applications/luci-app-quartz-config/
├── Makefile                     # LUCI_DEPENDS:=+luci-base +luci-theme-quartz
├── htdocs/luci-static/resources/view/quartz/config-v221.js # 配置页（JS CBI：外观 + 壁纸；版本化路径用于缓存失效）
├── root/etc/config/quartz       # 默认配置（section 'theme'）
├── root/usr/share/luci/menu.d/luci-app-quartz-config.json
├── root/usr/share/rpcd/acl.d/luci-app-quartz-config.json
├── root/www/quartz-wallpaper/.placeholder       # 随包创建壁纸投放目录（用户文件不随升级覆盖）
├── root/lib/upgrade/keep.d/quartz-wallpaper     # sysupgrade 保留 /www/quartz-wallpaper
├── po/zh_Hans/quartz-config.po  # 中文翻译
└── dev/                         # 开发资源（不进安装包）
    ├── wallpaper-e2e.py         # 壁纸端到端验收（Playwright + VM 预览台）
    └── shots/vm-wallpaper/      # 验收证据（截图 + run-log.jsonl）
```

## 9. 与 WP-3 的接口约定

- **token 单一来源**：主题 `cascade.css` 的 `:root` 变量；Dashboard 的 Tailwind 配置把颜色映射到 `var(--qz-*)`，不另起色板。
- **Tailwind 隔离**（已实测定案，TDD §8 已写回）：dashboard 侧构建入口为 `@import "tailwindcss" prefix(qz) source(none);` + `@source` 精确圈定源码，类名写 `qz:` 形式（v4 前缀是变体语法且只能配在完整导入上）；**主题 cascade.css 入层**（层序 `theme < base < qz-theme < components < utilities`），使 preflight（base 层）天然弱于主题、utilities 天然强于主题；preflight 的"单侧泄漏"（主题未声明过的属性，如 `img{display}`）由主题内显式中和规则处理（已内置）。实测矩阵与依据见 `dev/spike/tailwind/RESULTS.md`。
- **token 命名重叠提示**：Tailwind 生成的 CSS 变量同样带 `qz` 前缀（`--qz-font-sans`、`--qz-radius-sm` 等）与主题 token 同命名空间；层序上主题值胜出（正是 token 单一来源所期望的方向），`--radius-sm` 等语义差异由 dashboard 侧 `@theme` 显式对齐。
- **容器约定**：Dashboard 渲染在主题内容区内，只消费 token，不改写主题样式（不引入全局 reset 依赖）。
- **分层边界与第三方样式（2026-10-12 复测新增）**：**未分层的第三方 CSS 优先于任何 `@layer` 内声明（级联规则，与特异性无关）**——第三方应用自带的全局 reset（如 OpenClash `oc.css` 的 `* { margin: 0; padding: 0 }`）会整片压掉主题层内样式（实测页面塌向侧边栏）。主题文件末尾（层外）提供增量兜底：`html, body, html *, html *::before, html *::after { margin: revert-layer; padding: revert-layer; }`，把 margin/padding 回退到主题分层级联值；第三方自己组件的类级样式不受影响。新增第三方样式依赖（更多全局 reset、其他属性）时先评估该边界（WORKPLAN 坑位 #20）。

## 10. 交付物分解（W2.x）

| 序号 | 内容 | 依赖 |
| :--- | :--- | :--- |
| W2.0 | 本设计文档 + preview 骨架 | — |
| W2.1 | 包骨架（Makefile + 模板 + 最小 CSS），单包编译验证 | WP-1 基础设施（build-local.sh 或 CI） |
| W2.2 | header / footer / login 模板 + 侧边栏 | W2.1 |
| W2.3 | token 层（双模 + 噪点/壁纸 + 字体栈） | W2.2 |
| W2.4 | cbi 全面换皮（表单/表格/按钮/tabs/模态/通知） | W2.3 |
| W2.5 | Tailwind 隔离 spike + 结论写回 TDD §8 | W2.3 |
| W2.6 | Logo 定稿入库（SVG 候选 → 用户挑选） | W2.3 |
| W2.7 | 收尾：quartz-defaults 追加依赖（共享文件，追加式）、默认主题、验收 | W2.4–W2.6 |
| W2.8 | 外观配置包 `luci-app-quartz-config`（面板透明度/模糊强度/默认外观） | W2.3 |
| W2.9 | 壁纸管理面（配置包内上传/替换/移除；客户端收敛 + ACL 最小化 + sysupgrade 保留） | W2.3 / W2.8 |
| W2.10 | ✅ R1 用户实测反馈（2026-10-14）：`panel_opacity` 语义扩为全界面（chrome 跟随面板，§2.1/§5.1）+ 修 ucode 整除致 `--qz-panel-alpha: 0`（`/100.0`）+ 配置页文案同步 | W2.8 / W2.9 |
| W2.11 | ✅ R1 反馈补充（2026-10-14）：页脚改为页底 chrome（与贴底操作条同源材质、相邻时合并为一条 chrome 面，§3） | W2.4 |
| W2.12 | ✅ R1 反馈补充 2（2026-10-14）：页底钉底——视口高度链（`body`→`#maincontent`→`#view:has(> .cbi-page-actions)`）让「操作条 + 页脚」在短页也贴窗口底（§3 布局行） | W2.4 / W2.11 |

**验收标准**：① 主题可编译进固件（单包编译 + CI 全量双保险）；② 原生 cbi 页面未被污染（preview 注入对比 + 真机/虚拟机过一遍 firewall 等复杂页）；③ 双模在 preview 页评审通过；④ 性能护栏达标（§6）。

**实现状态（2026-10-12）**：

- ✅ W2.0 设计文档 + 预览页（`dev/preview.html`、`dev/preview-login.html`，含渲染截图 `dev/shots/`）
- ✅ W2.1 骨架包 / W2.2 模板 / W2.3 token 层 / W2.4 cbi 换皮——**初版完成**，已通过 Edge 无头渲染校验（暗/浅/壁纸/登录/半透明面板六态）
- ✅ W2.8 外观配置包 `luci-app-quartz-config` 初版；`quartz-defaults` 已追加 `+luci-theme-quartz +luci-app-quartz-config`
- ✅ W2.5 Tailwind 隔离 spike 完成：结论已写回 TDD §8（两副本同步）；实测矩阵见 `dev/spike/tailwind/RESULTS.md`
- 🚧 W2.6 Logo：四方向候选已出（`dev/logo-candidates.html` + `dev/shots/logo-candidates.png`），待用户选定后细化
- ✅ **W2.6.5 全页面逐页真机测试（2026-10-12，VM 预览台）**：Playwright + QEMU VM（`dev/vm-test/`，59 页：菜单树 50 view + OpenClash 6 + 登录/404/退出），暗/浅双轮全量截图（`dev/shots/vm-test-dark/`、`vm-test-light/`）。**发现并修复 4 个 cbi 机制缺口**（均为 bootstrap 有而主题缺失的机制，属 W2.4 换皮遗漏）：
  ① `.cbi-tooltip` 无隐藏/悬停机制（工具提示常显遮挡，防火墙状态页可见）；
  ② `.cbi-progressbar` 缺 `::before{content:attr(title)}`（概览页内存/存储读数不显示）；
  ③ `[data-tab-title]`/`[data-tab-active]` 分区页签收起规则缺失（系统/路由/DHCP 等页所有页签内容同时铺开）；
  ④ `.cbi-value-field{display:flex}` 泛化误伤 `td.cbi-value-field`（可编辑分区表整行塌成竖排——通信规则/区域/DHCP 静态租约等）。
  另确认 3 项非主题问题：实时图表白底（上游内联样式）、Dockerman 概览横向溢出（插件 JSON 长值表，bootstrap 同）、sticky 应用条在全页截图中的中段悬停（截图假象，实际贴视口底）。
- ✅ **W2.6.6 复测轮修复（2026-10-12，用户 VM 实测反馈，`e0d681c`/`bc78dd3`）**：①第三方无分层全局 reset 压制主题 `@layer`（OpenClash 页面整页塌）→ 层外 `revert-layer` 兜底（§9 已记）；②「保存并应用/强制应用」被 `.cbi-dropdown{width:100%}` 撑成大蓝条 → 宽度改 `:not(.btn):not(.cbi-button)` 作用域（bootstrap 同款），应用条恢复右下紧凑排布；③密码控件组 `.control-group` 缺规则 → input 独占整行、显示/隐藏按钮掉行，补 inline-flex 同行合并边框 + 组宽 400px；④**下拉部件收起/展开显隐机制整组补齐**（`li{display:none}`+`li[display]{display:flex}` 收起只显当前项、`[empty]` 显占位、`[open] > ul.dropdown{display:block}` 竖排平铺、`.more` 仅 `[multiple][more/empty]`）——缺失时所有下拉收起态把全部选项铺开。双模 59 页证据全量重拍。
- ✅ **W2.6.7 复测轮补充 2（2026-10-12 用户实测反馈，`5fc60ec`）**：①**桌面侧边栏收起**能力补齐（此前从未实现：汉堡仅 ≤900px 显示）——汉堡全宽度可见，桌面点击切换 `html.qz-nav-collapsed`（侧边栏左移 + 顶栏/内容列让位，.24s 与窄屏一致），localStorage 持久化 + 首绘前恢复 + 跨断点清理互斥态；②横幅 `.alert-message` 浮动按钮**逸出卡片**并挤窄 Dashboard 首卡（非 BFC 根 → 浮动进入共享 BFC，flex 卡避让收缩 1204→1063）→ 卡片 `display: flow-root` 自包含（WORKPLAN 坑位 #21）。证据双模 60 页重拍 + `dev/shots/sidebar-{collapsed,expanded}.png`。
- ✅ **W2.6.8 工具类语义修复（2026-10-12，用户对照 argon 实测，`0c6f665`）**：`.left/.right` 由浮动改回 bootstrap 语义（text-align），修复概览页/实时图表页因 `td.left/td.right` 被 float 块化导致的行宽、分隔线、悬停底色与右对齐统计失效（§5 兼容层已记；坑位 #22）。
- ✅ **W2.7 收尾（2026-10-14，本对话，用户指令「清小尾巴」）**：**默认主题 + 机制逐项在锁定固件上复核通过**（x86_64 镜像 + QEMU VM 首启实测）：
  ① 镜像工厂层：`/etc/config/luci` 为基座预置 `mediaurlbase=/luci-static/bootstrap`，镜像内 `/etc/uci-defaults/40-luci-theme-quartz`（755）待首启执行（debugfs 直读 rootfs 分区核实）；
  ② 首启后（VM 在线态）：`luci.main.mediaurlbase=/luci-static/quartz`、`luci.themes.Quartz=/luci-static/quartz`、`/etc/uci-defaults` 已清空（脚本已消费）——**全新安装默认 quartz 主题成立**（升级保留用户选择的逻辑按 `PKG_UPGRADE` 判定，未动）；
  ③ 模板机制：`/usr/share/ucode/luci/template/themes/quartz/{header,footer,sysauth}.ut` 就位（`themes/$(basename mediaurlbase)` 解析）；
  ④ 静态资源：`/www/luci-static/quartz/` 五件（cascade.css/theme.js/logo.svg/noise-{dark,light}.png）与源码仓库 **sha256 逐字节一致**（未过 csstidy/JsMin，坑位 #15 规避生效）；
  ⑤ 端到端：登录页 HTML 引用 `luci-static/quartz/{cascade.css,theme.js,logo.svg}` 且含 `data-qz-default`/`qz-*` 标记——主题确实渲染。
  证据：本节命令行记录 + `dev/shots/vm-test-{dark,light}/`（此前 59 页×双模全量截图）。
- ✅ **W2.11 页脚页底 chrome（2026-10-14，R1 反馈补充，用户实测「页脚版本行透明、与上方半透明操作条不协调」）**：`footer` 由裸文本改为 `--qz-chrome` + `blur(var(--qz-blur))` 的页底 chrome 面，padding 调整为 `8px 24px 10px`；有页面操作条时 `body:has(.cbi-page-actions) footer{border-top:none}` 抑制描边、两者合并为一条 chrome 面（分隔线由操作条上边框承担），无操作条时保留 1px 描边；`@supports not (backdrop-filter)` 与 `prefers-reduced-transparency` 兜底列表同步纳入 `footer`（此时 chrome 退化为实心、去模糊）。**VM 复验**（用户壁纸 + 不透明度 50% 的实机态）：computed `background-color: rgba(28,28,30,.4)`/`rgba(242,242,247,.36)` + `blur(20px)`；有操作条页 `border-top-width: 0px`、无操作条页 `1px rgba(255,255,255,.08)`；页脚盒 [864,900] 紧接操作条 [806,864]（视口 900）连成一条带。证据 `dev/shots/footer-r1/`（长页×双模×壁纸/无壁纸 + 无操作条 + 短页）。
- ✅ **W2.12 页底钉底（2026-10-14，R1 反馈补充 2，用户实测「版本栏和操作条在其他页面测试是没有贴底的」）**：把「页底 chrome 贴窗口底」从「长页成立、短页落在内容末尾」补成**全页成立**——视觉链 `body:has(#maincontent)`（flex 列）→ `#maincontent`（flex:1 + flex 列）→ `#view:has(> .cbi-page-actions)`（flex:1 + flex 列）→ `.cbi-page-actions { margin-top: auto }`（吃掉余量后落到容器底，其 −24px 下边距贴齐 `#maincontent` 的 padding-box 底 = 页脚上缘）。两处 `:has()` 限定把改动圈在「有内容区 / 有操作条」的页面：**登录页（空白页）`body` 仍是块级、只读视图与仪表盘 `#view` 仍是块级**（子元素 margin 折叠行为不变）。**VM 实测（before/after 同口径 8 页 + 登录页几何）**：短页（管理权/关于/重启/启动项）页脚由内容末尾（348/417/…）→ **视口底 900**；带操作条的短页（管理权）操作条由 [528,586] → **[806,864]，紧接页脚 [864,900]**；长页（Quartz 主题/防火墙/DHCP/概览）行为不变（滚动贴底、文档末尾落位）；横幅→内容间距 14px 保持不变；末卡→操作条间距 24px → 20px（flex 不再折叠 margin，末段自带的 20px 下边距直接生效，差值 4px 不可感）；登录页模态几何逐项一致（`body` display: block、模态 [570,132,360,475]）。证据 `dev/shots/sticky-bottom/`（短页有/无操作条、长页末尾、仪表盘 × 双模）。
- ✅ **W2.13 实机巡检优化（2026-10-25，Hiveton H5000M / QuartzWrt v0.2.0）**：按用户确认的预览落地——①顶层 `#view > .cbi-section` 始终卡片化（`--qz-bg-panel` + padding/描边/圆角）；壁纸模式下 `#view > .cbi-section` / `.cbi-map` / `.cbi-map-tabbed` 区段改用内容面（`--qz-content-bg` = `--qz-bg-panel`，严格跟随 `panel_opacity`）并加深色 scrim .62；②补 `.cbi-map-tabbed > .cbi-section` 与 `.cbi-map div > .cbi-section` 面板选择器（网络→接口、qmodem 信息区段/自定义 tab/SIM 卡短信此前无卡片底），qmodem 自定义内容容器 `#at_interface_container` / `#sms-list-content` / `#sim_switch_container` 与 `.copyright-section` 统一为内容面；③≤600px 把网络接口 / 防火墙 zone / 软件包三张高频表卡片化，390px 视口下页面宽度由 711/575/1031 收到 390；④移动端抽屉恢复与桌面侧边栏同源 `--qz-chrome`，透明度严格跟随 `panel_opacity`（不再覆盖为实底）；⑤补 `.hide-open` / `.hide-close` 四条规则，修复防火墙“流量卸载类型”标题/描述重叠；⑥新增 `--qz-{accent,err,warn}-text` 文字色变体并用于链接、危险操作、Refreshing；表格行内 `-action` 降级为描边；⑦长值 `overflow-wrap:anywhere` 把 Dockerman 概览文档宽从 6063px 收到 1440px；≤900px 区段横向滚动兜底（不含自绘下拉的区段）。真机热更复验：桌面 1440 与手机 390 双模均无页面级横向溢出；设备 CSS md5 与仓库一致。证据与前后对照见 `~/qz-theme-review-20261025/REPORT.md` 与 `preview/index.html`。
- ✅ **W2.14 宽屏内容轨 + 全站卡片化收口（2026-11-02，Hiveton H5000M / QuartzWrt v0.2.1，用户四条实机反馈）**：①**宽屏页签/卡片同宽**——`#view` 与 `#maincontent > #tabmenu` 统一 `max-width:1400px`；此前只有 `.cbi-map` 有 1400 上限，1920 视口下 `#tabmenu` 为 1624 而 `.cbi-map` 卡片停在 1400（1440 视口下两者均 1144，故旧验收未暴露），网络→无线同页出现 1400/1624 两张卡；②**卡片选择器从 `.cbi-map` 白名单放宽到任意非嵌套区段**——`#view .cbi-section:not(.cbi-section .cbi-section)`，覆盖 bandix 自绘容器、状态→路由、状态→防火墙（nft chain）、系统→启动项、qmodem 自定义 tab；`.nft-table > .cbi-section` 纯标题行保持无底色；③**无 `.cbi-section` 的自绘页补内容面**：状态→信道分析（整页 + 图表边框柔化）、系统→计划任务（textarea 外层）、网络→诊断（命令输入表）、状态→路由/启动项的顶层 `.cbi-tabmenu`；④**bandix 内联底色归零**：`dns.js`/`connection.js` 的 `applyThemeColors()` 会把 `body` 底色内联写到容器/统计卡/表头/输入框/响应徽标，主题用限定 `!important` 恢复透明容器 + 主题面板卡 + 透明表头 + `--qz-bg-well` 输入井；⑤≤900px 把新卡片纳入横向滚动兜底，信道扫描表在 tab 容器内单独滚动、诊断命令表块级滚动；390px 复测 8 页均无页面级横向溢出。证据：`~/qz-ui-audit-20261102/`（逐页包围盒 `shots/audit-report.json`、注入预览 `verify/`、宽屏/暗色/手机截图）。
- ✅ **W2.15 宽屏铺满（2026-11-04，用户定案：撤销 W2.14 的 1400 内容轨）**：删除 `#view` / `#tabmenu` / `.cbi-map` 三处 `max-width:1400px`，页签、视图与卡片统一使用 `#maincontent` 可用宽度——1440 视口 1144、1920 视口 1624、2560 视口 2264；1920 宽屏不再出现「tab 1624 / `.cbi-map` 卡片 1400」错位，也不再保留「部分 1400、部分全宽」的混合状态。W2.14 的卡片化 / 自绘页内容面 / bandix 内联底色归零规则全部保留；`.cbi-map` 仅保留注释说明不再单独限宽。
- ✅ **W2.16 / v2.0 Quiet Glass（2026-11-29，用户「按推荐来」拍板 D1–D8）**：生产主题落地——①`cascade.css` §14 新增 token v2、浮动 shell（12px 内缩/16px 圆角/52px 顶栏/232px 侧栏）、页头/卡片/表格/表单/分段页签/浮动操作条/登录/移动端全表卡片化；②`header.ut` 增加品牌副标、页面搜索、面包屑容器、28 个图标 sprite；③`menu-quartz.js` 注入 `.qz-page-head`（页面级 h2 判定 + `#maincontent > h2` 处理 + 404 跳过）、面包屑、图标映射、侧栏过滤、表格 `data-title` 标注（`qz-cardtable` / `qz-emptytable`）；④`theme.js` 增加侧栏过滤与 `Ctrl/⌘K` 聚焦；⑤暗色实时图/信道图白底用 invert+hue-rotate 修正；⑥移动端软件包筛选区 `#view .controls` 逐行堆叠、软件包卡描述单行省略、空表隐藏列头。**真机验收（NL68K / rockchip-armv8 / QuartzWrt local-20261123-screen-r2）**：54 页 × 暗/浅双模全量截图，0 页面级横向溢出、0 重复页头；14 页移动端（390×844）双模 0 溢出；侧栏过滤/⌘K、桌面收起、移动抽屉、主题三态、表格卡片化、空表、图表暗色全部实测；主题资源无 404（仅 wallpaper.jpg 预期 404），无新增 pageerror。证据 `dev/draft-v2/shots/real-before/`（基线）与 `real-final/{dark,light,mobile-dark,mobile-light}/`；设备热装备份 `/root/qz-theme-backup-20261129/`（`restore.sh` 可回滚）。**边界**：本次为热装验收，未构建 apk/未提交/未发 feed；页面级主操作仍在原位置（未搬到页头右侧）；移动端页签超长时横滚；`status/routes` 与 `network/switch` 在该镜像返回 404（菜单/上游路径问题，非主题）。
- ✅ **W2.17 / v2.1（2026-11-29，用户三条反馈）**：①**侧栏收起进侧栏 + 图标 rail**——`header.ut` 增加 `#qz-sidebar-collapse`（底部），`theme.js` 切换 `qz-nav-collapsed`；桌面收起不再整体移出屏幕，而是 64px 窄栏（仅图标 + `title` 提示 + group 分隔线），顶栏汉堡桌面隐藏，内容/顶栏/页脚让位到 88px；移动端该按钮关闭抽屉。②**搜索框重叠**——`#qz-nav-filter` 用 ID 钉住 `padding-left:32px`（表单输入规则在后覆盖的问题），图标 10–24px、文字 32px 起、⌘K 右留 42px。③**2K 16:9**——≥1800px 时输入 ≤720px、select ≤520px、textarea ≤1000px、qmodem `td[width=33%]` 收 240px、软件包描述 ≤1000px、页边距 32px/标题 24px/行距加松；v2.1 曾自动双列，v2.2 已按反馈回退为单列。④**手机 9:18（360×720）**——`#tabmenu` 与 `.cbi-tabmenu` 单行横向滚动（长标签不再压成多行）、无线概览 radio 行一行一卡（ifacebox 自适应宽）、软件包筛选区已在前版堆叠。**验收**：2K 54 页 × 暗/浅 top 截图、9:18 54 页 × 暗/浅 top + 14 页全页、1440 54 页扫描；0 横向溢出、0 重复页头；证据 `dev/draft-v2/shots/{audit-2k,audit-9x18,audit-1440}/` + `AUDIT-v2.2.md`。**边界**：rail 用原生 `title` 提示；2K 保持单列；移动页签无渐隐提示。
- ✅ **W2.18 / v2.2（2026-11-30，用户反馈：部分页面原本单列、被改成双列）**：①**回退自动双列**——删除 `menu-quartz.js` 的 `renderFormGrid()`/`qz-form-grid` 与对应 CSS；2K 下所有表单恢复原单列，只保留控件限宽（输入 ≤720/select ≤520/textarea ≤1000）。②**间距/对齐**——表单行内按钮 36px 与输入同高、直接并排按钮 8px；`control-group` 多按钮 6px gap（input+button 合并组不受影响）；表格行内操作外层 div `flex + gap 6px`、操作列宽 250px，`☰/Edit/Clone/Delete` 单行不贴边；区段操作 gap 10px。③**范围**：2K/9:18/1440 复测；System/Zones 恢复单列，Firewall 行内操作不再贴紧或换行。证据 `dev/draft-v2/shots/{audit-2k,audit-9x18,audit-1440}/` + `AUDIT-v2.2.md`。
- ✅ **单包编译验证（随每次全量构建持续复核）**：`luci-theme-quartz` apk 每次固件构建产出并在 manifest 在列（x86_64 与 rockchip/armv8 双目标；镜像级三层验证见 WORKPLAN §7 日志 2026-10-12 条目）。
- ✅ **W2.9 壁纸管理面（2026-10-14，本对话，用户指令「WP-2 的壁纸功能没加上，在 config 软件包里加进去」）**：把 DESIGN §4「机制先行、上传 UI 后置」的欠账补进 `luci-app-quartz-config`——配置页新增壁纸区块（预览 + 体积/尺寸/更新时间 + 上传/替换/移除），客户端收敛（源图 ≤25MB 护栏、最长边 ≤1920px、转 JPEG 压平透明、逐档降质至 ≤2MB），上传走 `cgi-upload`（同请求 `filemode=644`）、移除走 rpcd `file remove`；ACL 只逐字授权单一路径 + 所需方法；投放目录随包创建、`/lib/upgrade/keep.d` 保 sysupgrade 后保留。**验收 15/15**（VM 预览台 Playwright：初始/上传/跨页探测/替换/移除 + 服务端 200/JPEG 魔数 + mode=644 + 无 JS 异常），证据 `dev/shots/vm-wallpaper/`，工具 `dev/wallpaper-e2e.py`。全程**零主题改动**（机制与探测路径原样复用）。

## 11. TDD 同步清单（待写入两处副本，需用户/架构确认）

1. §8 待决事项「UI 隔离」✅ 已写回（2026-10-12）：移入已决策项并附实测依据指针。
2. §3.3 / §8：新增「主题双模」决策条目与 DESIGN.md 指针。
3. §4.4 运行时资源：壁纸投放目录（`/www/quartz-wallpaper/`，用户文件、不随包升级；W2.9 起由配置包创建目录、`/lib/upgrade/keep.d/quartz-wallpaper` 保 sysupgrade 后保留、ACL 单路径授权）——**是否登记进 §4.4 清单待用户/架构确认**（当前定位为「用户数据」而非「运行时下载资源」）。
4. 外观配置包（§5.1）：主题配置的 uci 归属（`/etc/config/quartz`，section `theme`）与 `luci-app-quartz-config` 包建议在 TDD 中登记。

## 12. 未决与验证项

- **Logo**：方向 B「切面宝石」暂定（2026-10-12，用户选定）并已入库——结构为六边形外廓 + 顶部切面折线 + 中轴（顶点网格 2/4/12/20/22，stroke 1.6），四处同源：`logo.svg`（favicon）、`header.ut`（侧边栏内联）、`view/quartz/sysauth.js`（登录页内联）、预览页。候选页（A–D）保留在 `dev/logo-candidates.html` 供日后回看；如需再迭代在此方向上细化。
- **机制核实结果（原"检出后验证"项，已通过基座源码核实并落入实现）**：`luci.mk` 收集并安装 `ucode/` 至 `/usr/share/ucode/luci`；模板解析 = `themes/$(basename mediaurlbase)/*`；双模 = `html[data-darkmode]`；主题注册 = `luci.themes.*` uci 项。**已在锁定固件上逐项复核通过（W2.7，2026-10-14）**：模板落点 `/usr/share/ucode/luci/template/themes/quartz/*.ut`、`luci.themes.Quartz` 注册、`data-qz-*` 首绘前生效均实测。
- **可选增强（后置）**：~~短页粘底布局~~ → W2.12 已实现、~~移动端表格~~ → W2.13 已实现（高频三表卡片化 + 区段滚动兜底）、~~Dockerman 横向溢出~~ → W2.13 已用 `overflow-wrap:anywhere` 收敛、~~暗色下实时图表白底~~ → v2.0 已用暗色 `filter:invert(1) hue-rotate(180deg)` 修正（实时图容器 + `#channel_graph`；浅色不变）、强调色可换（macOS 本身允许）、跨设备主题持久化（uci）、**壁纸层缓存失效的彻底方案**（把文件 mtime 经 `header.ut` 的 ucode `stat()` 注入为 `data-qz-wallpaper-ver` / `--qz-wallpaper-url`，取代固定 URL；现状见 §4 缓存语义）。
- **v2.1 已知边界**：页面级主操作仍在 LuCI 原位置（页头右侧暂只保留 `.qz-page-head-actions` 容器，未搬运动作按钮）；移动端页签超长时单行横向滚动、无渐隐提示；表格卡片化依赖 `menu-quartz.js` 回填 `data-title`，无表头的自绘表（接口总览/无线概览）走专项卡片规则；2K 下保持原本单列布局，只限制控件宽度；桌面收起只显示图标（依赖 `title` 原生 tooltip，无自绘浮层）；`status/routes` 与 `network/switch` 在该 NL68K 镜像返回 404 属菜单/上游路径问题，非主题。**用户当前配置为 `panel_opacity=50` + 壁纸**：内容面板按设计保持半透明，壁纸会透出；若追求最高可读性，建议在「Quartz Theme」把界面不透明度调到 80–100。
- **已完成（原后置项）**：~~壁纸上传 UI~~ → W2.9（见 §5.1；壁纸上传/替换/移除已在配置包落地）。
- **测试工具（dev/vm-test/）**：VM 逐页截图套件（Playwright + 页面清单 + run-log）；续测/回归直接 `python3 shoot.py --mode dark|light`，说明见该目录 README。

---

## 13. AI 辅助设计工作法（v2.1）

> 本节把外部设计方法与本项目实践固化成可执行流程，避免“一句 prompt 生成一套皮”。
> 来源：[NN/g AI/UX 专题](https://www.nngroup.com/topic/ai/)（先沉淀研究/上下文、早做原型测试、人类保留判断权）、[Laws of UX](https://lawsofux.com/)（Proximity / Common Region / Hick / Jakob / Miller / Aesthetic-Usability）、[Apple HIG / Liquid Glass](https://developer.apple.com/design/human-interface-guidelines/materials)、[WCAG 对比度](https://web.dev/articles/color-and-contrast-accessibility)。

### 13.1 八条硬规则

1. **Context before prompt**：先把页面清单、现有 token、组件机制、不可动文件、目标设备（2K 16:9 / 手机 9:18）压成上下文，再让 AI 产出；不要用“做个好看的后台”这种无约束 prompt。
2. **一套视觉语言，落到 token**：先定参考系统（本项目为 macOS Vibrancy/Liquid Glass 的克制版），把所有颜色/圆角/间距/字号写成 `--qz-*`；AI 只能组合 token，不能临时造值。
3. **按页面原型拆解，而不是按截图抄**：概览 / 数据表 / 表单 / 日志 / 图表 / 特殊动作 / 第三方自绘 / 错误页，各自有结构规则；同时覆盖空态、加载、错误、长值、权限不足。
4. **约束必须是可执行的**：`@layer` 顺序、csstidy 规避、ucode 整除、`data-title` 卡片化、Tailwind 隔离等工程约束写进规范；AI 输出必须能在真实 LuCI 编译/运行。
5. **批判循环代替一次成型**：生成 → 在真实页面渲染 → 按 §13.2 评分表找问题 → 只改问题 → 再截图；至少两轮，保留 before/after。
6. **真实内容与真机**：长表格（软件包 7000+）、第三方应用（qmodem/OpenClash/Bandix）、真实壁纸/透明度、真实浏览器与手机宽度；预览页通过不算完成。
7. **人类负责安全与取舍**：AI 不碰 network/wireless/firewall；热装前备份、可一键回滚；破坏性操作必须由人确认。
8. **记录坑位，防止 AI 重复犯错**：把“页头 flex 两端分叉”“`#view` 外 h2”“`#view .controls` 被 node.css 覆盖”“qmodem td width=33%”“无线 ifacebox 被挤成竖排”等写进 §12/本文件，下一轮先读。

### 13.2 设计评审评分表（每页/每原型）

| 维度 | 通过标准 |
| :--- | :--- |
| 信息层级 | 页头（上下文/标题/说明）→ 卡片 → 行；主操作可达；无第二个大标题 |
| 邻接与分区 | 相关标签/控件/操作靠近；无关组有间距或卡片边界（Proximity/Common Region） |
| 密度与行宽 | 2K 下表单控件 ≤720px、文本行 ≤1000px；表格单元格不出现 2000px 长行 |
| 一致性 | 卡片/按钮/页签/状态点只使用主题 token 与既有模式；第三方页不被压塌 |
| 可读性 | 正文/次要文字 ≥4.5:1；`text-3` 只做装饰；壁纸/半透明下仍可读 |
| 响应式 | 2560×1440 与 360×720：0 页面级横向溢出；页签单行滚动；表格一行一卡 |
| 状态完整 | 空态/加载/错误/禁用/长值均有样式；空表不显示挤压列头 |
| 可操作性 | 焦点环、触控 ≥38–44px、主题三态/侧栏收起/搜索过滤可用 |
| 性能 | CSS gzip ≤25KB、JS <15KB、MiSans 子集一次 4.06MB（缓存后 0）、blur 只在 chrome |

### 13.3 本项目的落地映射

- **输入**：`docs/DESIGN-V2-DRAFT.md` 的页面矩阵（60 页 + 扩展页）、TDD 约束、现有 `cascade.css` 机制规则、真机菜单树。
- **生成**：只改 `cascade.css` §14–§17、`header.ut`、`menu-quartz.js`、`theme.js`；不碰网络配置；先做 8 类原型预览，再套真实页面。
- **批判**：真机 54 页 × 暗/浅（1440 与 2560×1440）+ 14 页 360×720；截图 + `report.json` 的 `docScrollWidth/innerWidth`；每轮记录修复项。
- **收敛**：v2.0 修页头/表格/图表/移动卡片；v2.1 修侧栏 rail、搜索间距、2K 控件限宽、9:18 页签/无线卡；v2.2 回退自动双列并修间距/对齐。三轮均 0 溢出、0 重复页头。
- **证据**：`dev/draft-v2/shots/real-final/`、`audit-2k/`、`audit-9x18/`、`real-final/REPORT.md`；设备备份 `/root/qz-theme-backup-20261129*/`。

### 13.4 反“AI 味”清单

- 不用大面积渐变、霓虹发光、无意义玻璃叠玻璃；玻璃只服务 chrome。
- 不编造指标/图表/文案；真实页面用真实数据，空态就显示空态。
- 不把所有卡片做成同一个模板；表格、表单、日志、图表各按任务选结构。
- 不为“看起来高级”牺牲对比度、触控尺寸和密度；管理界面优先可扫读。
- 不隐藏系统状态：未保存、错误、空数据必须有明确文案，不用颜色单独表达。

### 13.5 间距与对齐基线（v2.2）

- 间距阶：`4px`（圆点/最小间隙）→ `6px`（图标-文字、并排按钮、表格行内操作）→ `8px`（按钮组/页头操作）→ `10px`（区段操作条）→ `12px`（表单行）→ `16/18px`（卡片内边距）→ `24px`（页面栏距/区块）→ `32px`（2K 页面栏距）。
- 控件高度：输入/选择器 `36px`；表单行内按钮同 `36px`；普通/页面操作按钮 `32px`；表格行内操作 `26px`；移动端按钮 `38px`、复选行 `44px`。
- 对齐：表单标签顶端留 `8px` 对齐 36px 输入的文字基线；同一字段的按钮与输入同高；表格数值右对齐；行内操作统一右端对齐。
- 禁止：并排按钮 0 间距、表单控件在 2K 拉到 2000px、同一字段里按钮高低不齐、把原本单列的页面为了填满宽度改成双列。


---

*变更记录：2026-10-12 v1.0 —— 依据用户定案（参照 macOS Vibrancy / 系统字体 / 双模 / 噪点 + 自备壁纸 / preview 评审）成文。*
*2026-10-14 v1.1 —— W2.7 收尾：默认主题与模板/注册/资源机制在锁定固件上逐项复核通过，WP-2 全量关闭（见 §10 实现状态）。*
*2026-10-14 v1.2 —— W2.9 壁纸管理面：上传/替换/移除落地配置包（§5.1），§4 补约束与缓存语义，§12 勾销"壁纸上传 UI"后置项。*
*2026-10-14 v1.3 —— W2.10 R1 用户实测反馈轮（三条现象中的两条属主题）：①**`panel_opacity` 语义扩为全界面**——`--qz-chrome` 改为 `rgba(var(--qz-chrome-rgb), calc(var(--qz-panel-alpha) * var(--qz-chrome-base-alpha)))`（§2.1 token 表 / §5.1），侧边栏/顶栏/页面操作条/登录卡随面板同步变透，`α=1` 时与旧值逐字节等价；②**修 `header.ut` ucode 整除**——`panel_opacity / 100` 两侧皆 int 时为整除，`50/100 → 0` 使 `--qz-panel-alpha: 0`（面板全透明），改 `/ 100.0`（坑位 #48）；③配置页选项文案随语义更新（"内容面板不透明度"→"界面不透明度"，zh 同步）。VM 热更复验：50% → 面板 .5 / chrome .36，100% → 面板 1 / chrome .72（默认观感零变化）。*
*2026-10-14 v1.4 —— W2.11（R1 反馈轮补充，用户实测「页脚版本行透明、与上方半透明操作条不协调」）：**页脚改为页底 chrome**——`--qz-chrome` + `blur()`，版本行不再直接压在壁纸/噪点上（`--qz-text-3` 在杂背景上可读性不足），且与贴底操作条连成一条 chrome 面；有操作条时用 `body:has(.cbi-page-actions) footer { border-top: none }` 抑制页脚描边（分隔线由操作条上边框承担），无操作条（只读视图/仪表盘）时保留 1px 描边；`@supports`/`prefers-reduced-transparency` 兜底列表同步纳入 `footer`。padding `0 24px 24px` → `8px 24px 10px`（成条后文字垂直居中）。§2.1/§3 同步。*
*2026-10-14 v1.5 —— W2.12（R1 反馈补充 2，用户实测「版本栏和操作条在其他页面测试是没有贴底的」）：**页底钉底**——视口高度链 `body:has(#maincontent)` → `#maincontent`（flex 列 + flex:1）→ `#view:has(> .cbi-page-actions)`（flex 列 + flex:1）→ `.cbi-page-actions{margin-top:auto}`；短页（内容 < 视口）时「操作条 + 页脚」钉在窗口底，长页余量 0 行为不变；两处 `:has()` 把改动限定在有内容区/有操作条的页面（登录页与只读视图不受影响）。§3 增布局行、§12 勾销短页粘底候选。*
*2026-10-25 v1.6 —— W2.13 实机巡检优化：顶层区段始终卡片化 + 第三方容器区段/版权条卡片化 + 壁纸内容面（严格跟随 panel_opacity）+ 暗色 scrim .62、`.cbi-map-tabbed` 面板选择器、≤600px 接口/zone/软件包卡片化、移动端抽屉透明度跟随配置、`.hide-open/.hide-close` 四条规则、`--qz-{accent,err,warn}-text` 文字色变体、行内 `-action` 描边、长值 `overflow-wrap:anywhere`。§2.1/§2.3/§3/§10/§12 同步。*
*2026-11-02 v1.7 —— W2.14 宽屏内容轨 + 全站卡片化收口：`#view`/`#tabmenu` 同宽 1400；任意非嵌套 `.cbi-section` 卡片化（nft 纯标题行除外）；信道分析/计划任务/诊断/顶层 cbi-tabmenu 内容面；bandix 内联底色用限定 `!important` 归零；≤900px 滚动兜底补齐。§2.1/§3/§10/§12 同步。*
*2026-11-04 v1.8 —— W2.15 宽屏铺满（用户定案，撤销 v1.7 的 1400 内容轨）：移除 `#view`/`#tabmenu`/`.cbi-map` 的 `max-width:1400px`，页签与卡片统一铺满 `#maincontent`（1440→1144 / 1920→1624 / 2560→2264）；W2.14 的卡片化与特殊页内容面规则不变。§2.1/§3/§10/§12 同步。*
*2026-11-29 v2.0 —— **Quiet Glass**（D1–D8 推荐方案）：浮动 glass shell（12px 内缩 / 16px 圆角 / 52px 顶栏 / 232px 侧栏）+ `menu-quartz.js` 页头/面包屑/图标/侧栏过滤/表格 `data-title` + 分段页签 + 浮动操作条 + 手机全表卡片化 + 暗色图表反色 + 移动端软件包筛选区堆叠。token/几何见 §2、组件映射见 §3、交付与真机证据见 §10 W2.16、边界见 §12。NL68K 真机 54 页双模 + 14 页移动端验收，0 横向溢出、0 重复页头。*
*2026-11-29 v2.1 —— **侧栏 rail + 2K/9:18 细节**：收起按钮移入侧栏底部；桌面 `qz-nav-collapsed` 由整体隐藏改为 64px 图标窄栏（顶栏汉堡桌面隐藏），移动端按钮关闭抽屉。搜索框用 `#qz-nav-filter` 钉住左内边距修复图标重叠。≥1800px 长表单双列/控件限宽/qmodem 33% 列收紧/包描述限宽/2K 边距与标题放大；≤600px 页签单行滚动、无线概览一行一卡。新增 §13 AI 辅助设计工作法（<https://www.nngroup.com/topic/ai/>、<https://lawsofux.com/> 等）。真机 2K 54 页双模 + 9:18 54 页 top（14 页全页），0 溢出/0 重复页头；证据 `audit-2k/`、`audit-9x18/`。*
*2026-11-30 v2.2 —— **间距/对齐修正 + 回退自动双列**：按用户反馈删除 2K 自动双列（`renderFormGrid`/`qz-form-grid`），2K 恢复原单列、仅控件限宽；表单行内按钮 36px 与输入同高、直接并排按钮 8px、`control-group` 多按钮 6px gap、表格行内操作外层 flex+6px gap / 操作列 250px、区段操作 10px；新增 §13.5 间距与对齐基线。复测 2K/9:18/1440，0 溢出/0 重复页头。*
*2026-11-30 v2.2.1 —— **配置范围调整**：`panel_opacity` 50–100 → **20–100**，`blur` 0–40 → **0–80**；同步 `luci-app-quartz-config` 的 `datatype`、`header.ut` 服务端 clamp、默认配置注释与文档。现有 50/20 配置保持不变。*
*2026-11-30 v2.4 —— **默认字体改 MiSans VF（GB2312 子集）**：`cascade.css` 顶部 `@font-face`（`font-weight: 150 700`、`font-display: swap`）+ `--qz-font-sans` 前置 `"MiSans VF"`；`header.ut` 预加载 4.06MB woff2；`footer.ut` 注明"字体 MiSans (© Xiaomi)"并链接许可 PDF。推翻 v1.0"零 webfont"定案（§2.4/§6/§13 已同步）。字体为官方 MiSans 4.009 的 GB2312+界面用字子集（7649 字形），生成脚本 `dev/fonts/gen-misans-subset.py`；子集外字符回退系统 CJK。许可：MiSans 知识产权许可协议（嵌入软件需注明，字体资产非 Apache-2.0）。验证：本地真实 cascade.css 渲染与 Playwright 抽查；全量 54 页回归待做。*
