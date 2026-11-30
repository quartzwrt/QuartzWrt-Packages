# luci-theme-quartz v2 设计草稿 · Quiet Glass

**状态**：草稿 v0.1（2026-11-29）· **已按 D1–D8 推荐方案落地，并完成 v2.2 细节轮（2026-11-30）**——生产实现与真机验收见 `docs/DESIGN.md` v2.2 §10 W2.16–W2.18；AI 辅助设计工作法见 `docs/DESIGN.md` §13；本文件保留设计依据、组件规范与页面适配矩阵。
**基线**：`docs/DESIGN.md` v1.8（W2.15，2026-11-04）
**范围**：主题本体（shell / token / cbi / 响应式）+ **全部页面适配**（60 页 VM 基线 + Quartz 自有扩展页 + 第三方扩展页）
**不在本轮**：Dashboard 内部卡面重设计（另案 `dev/preview-redesign*.html`）、Flutter App、固件/包结构变更、主题 feed 收录策略

**配套可视化草稿**：

| 文件 | 用途 |
| :--- | :--- |
| `dev/draft-v2/preview-v2.html` | 多页面评审稿（概览 / 表单 / 表格 / 日志 / 软件包 / 无线 / 第三方 / 空态） |
| `dev/draft-v2/preview-v2-login.html` | 登录页品牌时刻 |
| `dev/draft-v2/draft-v2.css` | 草稿样式（叠加在 v1.8 `cascade.css` 之上，**不是生产文件**） |
| `dev/draft-v2/shots/` | Playwright 双模 + 390px 截图 |
| `dev/draft-v2/capture.py` | 截图/溢出检查脚本 |

> 评审方式：`python3 dev/draft-v2/capture.py`（生成截图）或直接用浏览器打开 `preview-v2.html?page=overview&theme=dark`。
> 草稿 CSS 只在 `dev/` 下被引用，生产 `header.ut` 仍加载 v1.8 `cascade.css`。

---

## 0. 为什么更新

v1.8 已经完成 60 页逐页验证、第三方样式隔离、壁纸/透明度配置、短页钉底等硬骨头；本轮不是推翻，而是把「补丁式适配」升级成「系统化适配」。当前存在的四类结构性问题：

1. **chrome 与内容同层**：侧边栏/顶栏贴死窗口边缘，1920 宽屏下更像传统网页后台，缺少桌面级窗口的「框架感」；玻璃材质只体现在颜色，没体现在空间关系。
2. **页面头部缺层级**：`h2`、`.cbi-map-descr`、区段 `h3`、操作条各自为政；同一屏里标题、说明、主操作没有稳定的阅读顺序。
3. **数据视觉弱**：表格数值不齐、状态色只靠文字、长表没有 sticky 表头、移动端靠逐表卡片化；高频页面（概览/防火墙/软件包/无线/qmodem）缺少可复用的数据组件。
4. **适配靠选择器清单**：W2.13–W2.15 用大量 `:has()`/特例补齐第三方容器；新增一个自绘应用就要再补一轮。v2 要把「页面原型 → 规则」写清楚，让新页面默认落在正确原型上。

外部设计趋势也支持这个方向：Apple 在 2025–2026 的 **Liquid Glass** 把「材质分层 + 浮动控件」推进为主流，但公开反馈明确指出透明度过高会伤害可读性，Apple 随后增加了不透明度/着色滑杆与更实的导航条。对路由器管理界面的正确解读不是「全站玻璃」，而是：

> **只有 chrome 浮起来，内容永远可读；材质服务于层级，不服务于炫技。**

这正好延续本项目 v1.8 的克制规则，也复用了已有的 `panel_opacity` / `blur` 配置与 `prefers-reduced-transparency` 兜底。

---

## 1. 外部设计指导（检索记录与取舍）

| 来源 | 关键结论 | 本草案的采用方式 |
| :--- | :--- | :--- |
| Apple HIG · Materials（`developer.apple.com/design/human-interface-guidelines/materials`，JS 渲染页，正文以公开摘要/维基交叉核对） | 材质用于建立内容与控件的层级；半透明必须保证对比度；提供透明度/着色控制 | 只让 shell（侧栏/顶栏/操作条/模态/登录卡）用玻璃；内容面板不透明；保留 `panel_opacity`/`blur` 与减少透明度兜底 |
| Liquid Glass（WWDC 2025，`en.wikipedia.org/wiki/Liquid_Glass` 汇总） | 控件浮动于内容之上；导航/工具栏按上下文收缩；透明度过高会被批评并回调；可访问性是硬约束 | 采用「浮动 shell + 浮动操作条」；不采用折射/流动高光/无处不在的玻璃；导航不做自动隐藏 |
| NN/g · Visual Hierarchy | 先排内容优先级，再用对比/字号/间距；复杂界面最多三级对比；容器只在间距不足时使用 | 页头三级信息（面包屑/标题/说明）；字号按 6 个角色组织；卡片只用于真正分组 |
| NN/g · Dashboard Preattentive | 用长度和二维位置编码数量；颜色只做分类；避免 3D/仪表盘；关键信息单屏可见 | 概览 KPI 用数字+进度条；趋势用折线；状态用「圆点+文字」；不引入 gauge/3D |
| WCAG 2.x（`web.dev/articles/color-and-contrast-accessibility`） | 正文 4.5:1；大字号 3:1；不能只靠颜色传达状态 | 正文最低 `--qz-text-2`；`--qz-text-3` 只做装饰/禁用；状态一律「圆点 + 文案」；焦点环 2px |
| LuCI 25.12 主题契约（`QuartzWrt-Themes/themes/vantage/docs/luci-contract.md`，按 LuCI 26.124 源码整理） | `mediaurlbase` 选主题；模板目录名 = 媒体 URL 末段；`header.ut`/`footer.ut` 必需；cbi 有自己的状态类 | 不改变主题选择/模板机制；新结构全部落在现有模板与 CSS 内，不要求 LuCI 核心改动 |

**落到设计的五条原则**：

1. **Chrome floats, content reads.** 只有固定 chrome 使用玻璃与模糊；内容面（卡片/表格/表单）保持可读的实底。
2. **One page, one header.** 每个页面都有同一套页头：上下文（面包屑）→ 标题 → 一句说明 → 主操作。
3. **Data before decoration.** 数值等宽、右对齐、`tabular-nums`；状态用「点 + 文字」；颜色只表达语义。
4. **Density with air.** 默认舒适密度：表格行 40px、表单行 12px 间距、卡片 16/18px 内边距；不靠夸张留白撑气质。
5. **Calm by default, explicit when needed.** 过渡 160ms、只做颜色/透明度；透明与模糊可配置；减少动效/透明度有兜底。

---

## 2. 设计方向：Quiet Glass（克制玻璃）

一句话：**把 macOS Vibrancy 从「半透明面板」升级为「浮动的桌面级窗口框架 + 数据优先的内容层」。**

```
┌─ 窗口（bg-base + 噪点/壁纸）────────────────────────────────┐
│  ┌─ 侧边栏（chrome + blur，12px 内缩，16px 圆角）─┐  ┌─ 顶栏（chrome，浮动）──────────────┐ │
│  │ 品牌 / 搜索 / 分组导航 / 模式                 │  │ 面包屑 · 状态指示 · 外观切换       │ │
│  └───────────────────────────────────────────────┘  └────────────────────────────────────┘ │
│     ┌─ 内容列（页头 + 卡片）──────────────────────────────────────────────┐               │
│     │ 状态 › 概览                                                         │               │
│     │ 概览                                            [刷新] [主操作]      │               │
│     │ ┌ KPI ──────────┐ ┌ 系统信息（卡片）─────────────────────────────┐ │               │
│     │ └───────────────┘ └───────────────────────────────────────────────┘ │               │
│     │ ┌ 数据表（卡片 + sticky 表头 + 状态点 + 数值右对齐）───────────────┐ │               │
│     │ └───────────────────────────────────────────────────────────────┘ │               │
│     └───────────────────────────────────────────────────────────────────┘               │
│     ┌─ 浮动操作条（sticky bottom 12px，chrome）─────────────────────────┐               │
│     └───────────────────────────────────────────────────────────────┘               │
└──────────────────────────────────────────────────────────────────────────────┘
```

**与 v1.8 的差异总览**

| 维度 | v1.8 | v2 草稿 | 影响 |
| :--- | :--- | :--- | :--- |
| Shell | 侧栏/顶栏贴边，48px 顶栏 | 侧栏/顶栏 12px 内缩、16px 圆角、统一玻璃框架、52px 顶栏 | 所有页面 |
| 侧边栏 | 248px，纯文字分组 | 232px，品牌区 + 页面过滤 + 分组 + 图标 + 收起入口 | 所有页面 |
| 顶栏 | 汉堡 + 状态 + 外观 | 汉堡 + 面包屑 + 状态指示 + 外观 | 所有页面 |
| 页头 | `#view > h2` 与说明分散 | 统一 `.qz-page-head`（上下文/标题/说明/主操作） | 所有页面（menu JS 注入） |
| 卡片 | 12px 圆角、16/18 内边距 | 12px 圆角；可选卡头栏（标题+说明+操作） | 所有 `.cbi-section` |
| 表格 | 普通表头、状态靠 label | sticky 表头、数值右对齐/tabular-nums、状态点、行内操作降级 | 所有表格 |
| 表单 | 左标签 + 控件 | 190px 标签列、36px 控件、帮助文字、错误行 | 配置页 |
| 页签 | 下划线 tabs | 分段控件（well 底 + 浮起 active） | 所有 tab 页 |
| 操作条 | 贴底通栏 | 浮动圆角操作条（inset 12px） | 有保存的页面 |
| 登录 | 居中玻璃卡 | 品牌 lockup + 材质卡 + 版本脚注 | 登录页 |
| 移动端 | 抽屉 + 三表卡片化 | 浮动抽屉 + 全表卡片化规则 + 44px 触控目标 + 浮动操作条 | ≤600px |
| Token | 三级灰 + 1px 描边 | 新增 depth 阶、shell 几何、动效曲线；色值微调 | 全站 |

---

## 3. Token v2（草稿值）

命名空间仍为 `--qz-*`；Dashboard 的 Tailwind 继续只引用这些变量。默认 `--qz-panel-alpha: 1`，`panel_opacity` 语义不变（20–100，chrome 跟随面板同步变透）。

### 3.1 背景、材质与描边

| Token | 暗色 | 浅色 | 用途 |
| :--- | :--- | :--- | :--- |
| `--qz-bg-base` | `#0e0e10` | `#ededf0` | 窗口底色（比 v1.8 更深/更中性，拉开与 chrome 的层级） |
| `--qz-bg-panel-rgb` | `34,34,36` | `255,255,255` | 内容卡片 |
| `--qz-bg-well-rgb` | `23,23,25` | `236,236,240` | 输入井、嵌套块、日志 |
| `--qz-bg-raised` | `#3a3a3d` | `#ffffff` | 按钮、浮起 active |
| `--qz-chrome-rgb` | `30,30,33` | `250,250,252` | 侧栏/顶栏/操作条/页脚/登录卡 |
| `--qz-chrome-base-alpha` | `.76` | `.78` | `α=1` 时的 chrome 基准 |
| `--qz-chrome-solid` | `#141416` | `#fafafc` | 减少透明度/无 backdrop-filter 回退 |
| `--qz-scrim` | `rgba(13,13,15,.58)` | `rgba(244,244,246,.58)` | 壁纸/抽屉遮罩 |
| `--qz-border` | `rgba(255,255,255,.085)` | `rgba(0,0,0,.075)` | 常态描边 |
| `--qz-border-strong` | `rgba(255,255,255,.14)` | `rgba(0,0,0,.13)` | 重点描边/按钮 |
| `--qz-glass-edge` | `rgba(255,255,255,.07)` | `rgba(255,255,255,.65)` | 玻璃上缘 1px 内高光（非渐变） |

### 3.2 文字与状态

| Token | 暗色 | 浅色 | 约束 |
| :--- | :--- | :--- | :--- |
| `--qz-text` | `rgba(255,255,255,.94)` | `rgba(0,0,0,.88)` | 标题/正文 |
| `--qz-text-2` | `rgba(255,255,255,.66)` | `rgba(0,0,0,.56)` | 次要信息，目标 ≥4.5:1 |
| `--qz-text-3` | `rgba(255,255,255,.38)` | `rgba(0,0,0,.34)` | 仅装饰/禁用/占位 |
| `--qz-accent` | `#0a84ff` | `#007aff` | 主按钮/焦点/选中 |
| `--qz-accent-text` | `#6cb4ff` | `#0062cc` | 小字号链接，目标 ≥4.5:1 |
| `--qz-ok` | `#32d74b` | `#248a3d` | 成功（浅色加深以保对比） |
| `--qz-warn` | `#ff9f0a` | `#b25000` | 警告 |
| `--qz-err` | `#ff453a` | `#d70015` | 错误/危险 |
| `--qz-focus` | `rgba(10,132,255,.35)` | `rgba(0,122,255,.30)` | `0 0 0 3px` 焦点环 |

### 3.3 形状、动效与布局

| Token | 值 | 说明 |
| :--- | :--- | :--- |
| `--qz-radius-lg` | `16px` | shell / 登录卡 / 模态（v1.8 上限 12px → 放开到 16，仅大容器） |
| `--qz-radius` | `12px` | 卡片 |
| `--qz-radius-sm` | `8px` | 控件/按钮 |
| `--qz-blur` | `24px` | chrome 模糊；配置范围 0–80 |
| `--qz-saturate` | `1.5` | 玻璃饱和度（仅 chrome） |
| `--qz-shell-gap` | `12px` | shell 与窗口边缘的间距 |
| `--qz-sidebar-w` | `232px` | 桌面侧栏宽度 |
| `--qz-topbar-h` | `52px` | 顶栏高度 |
| `--qz-content-pad-x` | `24px` | 内容列左右内边距（≤900px 为 16） |
| `--qz-ease` | `cubic-bezier(.2,0,0,1)` | 标准曲线 |
| `--qz-dur` | `160ms` | 标准时长 |
| `--qz-shadow-modal` | `0 24px 64px rgba(0,0,0,.45), 0 2px 8px rgba(0,0,0,.30)`（暗）/ 浅色降为 `.22/.10` | 阴影仍只用于模态 |

**字体**：沿用系统字体栈、零 webfont。字号按 6 个角色组织（允许 ±0.5px 的密度微调）：

| 角色 | 字号/字重 | 用途 |
| :--- | :--- | :--- |
| Display | 28/650 | 登录页品牌字（唯一） |
| H1 | 22/650 | 页头标题 |
| H2 | 17/600 | 大区块标题（少用） |
| Section | 14.5/600 | 卡片标题 |
| Body | 13.5/400 | 正文、表格、表单 |
| Caption | 11.5/500 | 表头、徽标、辅助信息 |

技术数值（IP/MAC/吞吐/端口/版本/日志）统一 `font-family: var(--qz-font-mono); font-variant-numeric: tabular-nums`。

---

## 4. 组件规范

### 4.1 Shell

- 侧栏：`position: fixed; inset: 12px auto 12px 12px; width: 232px; border-radius: 16px; border: 1px solid; background: chrome; backdrop-filter: blur(24px) saturate(1.5)`。
- 顶栏：`top: 12px; left: calc(12px + 232px + 12px); right: 12px; height: 52px;` 同材质、14px 圆角。
- 内容列：`margin-left: calc(12px + 232px + 12px); padding: calc(52px + 12px + 24px) 24px 24px`。
- 页脚：内容列内浮条（12px 圆角、chrome），与操作条相邻时合并；短页仍由 W2.12 视口链钉底。
- 收起：`html.qz-nav-collapsed` 时侧栏 `translateX(calc(-100% - 24px))`，顶栏 `left: 12px`，内容列/页脚 `margin-left: 12px`。
- 玻璃只挂在这四个 chrome 面 + 模态遮罩 + 登录卡；内容卡片默认不挂 `backdrop-filter`（半透明面板配置开启时沿用 v1.8 的 `data-qz-translucent` 行为）。

### 4.2 侧边栏

- 品牌区 52px：28px 切面宝石标记 + 主机名（13.5/600）+ `QuartzWrt` 小字（10.5/500，text-2）。
- 页面过滤框（新）：32px 高，放大镜图标 + 占位「搜索页面…」+ `⌘K` 提示；输入即过滤当前侧栏条目（纯客户端，不新增后端）。
- 分组标题：10.5px/600、大写、`letter-spacing:.8px`、`--qz-text-2`（可读文本不用 text-3）。
- 菜单项：32px 高、8px 圆角、15px 线性图标 + 13px 文本；hover 叠加；active = `--qz-active` 底 + 左侧 2px accent 内条 + 文本提亮。
- 图标策略：按菜单路径/类别映射 15px 线性图标；未知项回退 4px 圆点（不阻塞任何第三方菜单）。
- 底部：模式菜单（admin 等）保留；新增侧栏收起按钮（替代仅在顶栏的汉堡，二者并存）。

### 4.3 顶栏

- 左：汉堡 + 面包屑（`状态 / 概览`；来自 `L.env.dispatchpath` 与菜单树，未知路径回退页面标题）。
- 右：未保存更改/已应用指示（保留现有 `#indicators` 机制，改成「圆点 + 文案」的低噪音样式）、外观三态切换。
- 不加全局命令面板；页面过滤放在侧栏，避免与 LuCI 搜索/菜单行为冲突。

### 4.4 页头（`.qz-page-head`）

由 `menu-quartz.js` 在视图渲染后注入（不改 LuCI 核心）：

```
上下文（eyebrow，11px 大写）       ← 一级菜单标题（状态/网络/系统…）
H1（22/650）                        ← 菜单项标题（优先于 h2 文本）
说明（13.5，text-2，可选）          ← 原 .cbi-map-descr 或页面自带描述
右侧操作（可选）                    ← 刷新/添加等页面级动作
```

- 若页面已有 `#view > h2`，把文本迁移到页头并隐藏原 h2（保留 DOM 供 LuCI/第三方脚本读取）；没有 h2 的自绘页直接使用菜单标题。
- 页头下留 18px，再接页签/卡片。

### 4.5 卡片（`.cbi-section`）

- 12px 圆角、1px 描边、`--qz-bg-panel`、内边距 16/18；嵌套区段用 `--qz-bg-well` + 10px 圆角。
- 卡头（推荐结构，非强制）：标题（14.5/600）+ 可选说明（12.5，text-2）+ 右侧操作；卡头下 12px 分隔线。
- 表格型卡片：卡头 → 表头 → 行；表格自身不再重复外框。
- 空态：居中图标/文案 + 一个主操作（新 `.qz-empty`，页面按需使用）。

### 4.6 表格

- 表头：11px/600 大写、text-2、sticky（滚动容器内 `position: sticky; top: 0`，背景用卡片底色，避免透出）。
- 行：40px 高、1px 分隔、hover 叠加；最后一行去线。
- 数值列：右对齐 + tabular-nums + mono（沿用 LuCI 的 `td.right` 语义，不新造类）。
- 状态列：`.qz-status`（6px 圆点 + 12px 文案；ok/warn/err/idle 四态），不使用彩色底块。
- 长值：`overflow-wrap:anywhere`；端口/地址/版本保持 mono。
- 移动端：≤600px 高频表卡片化规则从「三张表」推广为「所有只读表 + 可编辑表」；每行一卡，字段标签用 `data-title`（LuCI 已输出）或首列作为卡标题。
- 表格工具栏：`.qz-toolbar`（搜索/筛选/新增），放在卡片上方或卡头右侧；移动端换行。

### 4.7 表单

- 标签列 `minmax(150px, 190px)`；标签 13/500、text-2；控件列纵向 6px 间距。
- 控件：36px 高（textarea 96px）、8px 圆角、`--qz-bg-well`；focus 边框 accent + 3px `--qz-focus` 环。
- 帮助文字 12.5/text-2；错误 12.5/err + 控件红边；必填星号用 err-text。
- 复选/单选：18px，触控目标 ≥44px（移动端）。
- 分区操作：右下对齐；页面级操作走浮动操作条。

### 4.8 页签

- 分段控件：外层 `--qz-bg-well` + 3px 内边距 + 10px 圆角；每项 30px 高、7px 圆角；active = `--qz-bg-raised` + 1px 描边 + 文本提亮。
- `.cbi-tabmenu`（页面内页签）同规则；嵌套页签用更小尺寸。
- 页签过多时横向滚动（不换行），保留两端渐隐遮罩（用遮罩层实现，不使用渐变背景）。

### 4.9 按钮与操作条

- 高度 32px（小号 26px）、8px 圆角、12.5px/500；普通按钮 = 透明底 + 1px 描边；hover = 叠加；active = opacity .8。
- 主按钮（apply/save/action）= accent 实心白字；危险 = err 实心或 err-text 描边（页面级确认才实心）。
- 表格行内操作降级为描边文字按钮（沿用 v1.8 规则）。
- 浮动操作条：`position: sticky; bottom: 12px; margin-top: 28px; padding: 10px 12px; border-radius: 14px; border: 1px solid; background: chrome; backdrop-filter: blur(24px)`；主按钮在右，次要按钮在左；移动端左右各留 16px。
- 短页钉底仍走 `body:has(#maincontent)` → `#maincontent` → `#view:has(> .cbi-page-actions)` 链；操作条 `margin-top:auto`，`bottom:12px` 只负责长页滚动贴底。

### 4.10 消息、状态、进度

- 通知/横幅：卡片底 + 左侧 2px 语义条 + 标题语义色（用 `-text` 变体保对比）；按钮在右。
- 徽标：6px 圆点 + 文案；`success/warning/danger/notice` 四态；禁止彩色底。
- 进度条：6px 高、3px 圆角、accent 填充；读数仍用 `::before{content:attr(title)}`（保留 v1.8 的 cbi 机制）。
- 空态/加载态：统一 `.qz-empty` / `.spinning` 文案与间距。

### 4.11 日志与代码

- `#syslog`：12px mono、行高 1.7、`--qz-bg-well`、12–14px 内边距、圆角 10px；高度 ≥320px。
- 日志级别着色只作用于文字（err/warn/info），不加底色。
- 日志工具栏：级别下拉 + 刷新 + 清空（右对齐）；移动端换行。
- 代码/命令块：与日志同源；`pre` 横向滚动，不撑破页面。

### 4.12 模态、浮层与提示

- 遮罩：`--qz-scrim` + blur(24px)；面板 16px 圆角、`--qz-bg-panel`、`--qz-shadow-modal`（阴影唯一使用点）。
- 模态标题 17/600，正文 13.5，操作右下。
- 下拉浮层：面板底 + 12px 圆角 + 描边 + 浮起阴影；选项 32px 高。
- Tooltip：12.5px、面板底、8px 圆角；保留 v1.8 的 `left:-10000px` 隐藏机制。

### 4.13 登录页

- 版式：居中 360px 宽材质卡（16px 圆角、chrome + blur），背景沿用噪点/壁纸 + scrim。
- 品牌区：56px 切面宝石标记 + `QuartzWrt` 衬线 wordmark + 主机名小字。
- 表单：用户名/密码 36px；主按钮全宽 accent。
- 页脚：LuCI/发行版版本行 11.5px text-2，放在卡片下方。
- 减少透明度时卡片退化为实底 `--qz-bg-panel`。

### 4.14 移动端

- ≤900px：侧栏变浮动抽屉（12px 内缩、16px 圆角、遮罩），顶栏 `left:12px`；内容 16px 内边距。
- ≤600px：页头标题 20px；所有表格按「一行一卡」；卡片内边距 14px；按钮/复选触控目标 ≥44px。
- 浮动操作条左右 16px、底部 12px；与页脚合并为一条 chrome 面。
- 不引入底部 tab bar（LuCI 菜单层级深，底部栏收益低且会和操作条冲突）。

---

## 5. 页面适配矩阵

**原型代号**：`S` 特殊页 · `O` 只读概览 · `T` 数据表 · `F` 配置表单 · `L` 日志/代码 · `C` 实时图表 · `X` 特殊动作 · `G` 第三方自绘 · `E` 错误页。

### 5.1 基线 60 页（`dev/vm-test/pages.json`）

| ID | 页面 | 原型 | v2 适配要点 |
| :--- | :--- | :--- | :--- |
| v01 | 登录页 | S | 4.13；品牌 lockup + 材质卡；减少透明度回退 |
| v02 | 状态-概览 | O | 页头 + 4 格 KPI（运行时间/负载/内存/存储）；系统信息两列 KV；网络接口表 sticky + 状态点；`td.right` 数值 mono |
| v03 | 状态-路由 | O/T | 页头 + 路由表卡片；目标/网关/跃迁 mono；来源列长值换行；空态 |
| v04 | 状态-路由（旧版） | O/T | 同 v03；保留旧版表格结构，不单独加特例 |
| v05 | 状态-防火墙 | O | 页头 + nft 规则表卡片；链/规则计数用 KPI 小条；`nft-table` 纯标题行保持无底色 |
| v06 | 状态-防火墙（nft 子页） | O/T | 同 v05；子页签用分段控件 |
| v07 | 状态-防火墙（iptables） | O/T | 同 v05；表格横向滚动兜底 |
| v08 | 状态-系统日志 | L | 4.11；日志工具栏 + 级别着色 + 自动换行 |
| v09 | 状态-内核日志 | L | 同 v08；`dmesg` 时间戳 mono |
| v10 | 状态-进程 | T | 进程表 sticky；CPU/内存数值右对齐；PID 不换行；行 hover |
| v11 | 状态-信道分析 | C | 页头 + 图表卡；图表边框柔化；扫描表单独滚动（保留 v1.8 处理） |
| v12 | 状态-实时-负载 | C | 图表卡 + 图例；上游白底图表用深色容器包一层（不强行反色） |
| v13 | 状态-实时-带宽 | C | 同上；RX/TX 图例用「点+文字」 |
| v14 | 状态-实时-无线 | C | 同上；信号/噪声图例 |
| v15 | 状态-实时-连接 | C/T | 图表卡 + 连接表；长地址换行 |
| v16 | 系统-系统 | F | 页头 + 常规设置/日志/时区卡片；表单 4.7；保存走浮动操作条 |
| v17 | 系统-软件包 | T/F | 4.6 工具栏（搜索/筛选）+ 包表卡片；状态点（已安装/可升级/未安装）；移动端一行一卡 |
| v18 | 系统-Quartz 主题 | F | 配置页卡片分组（外观/壁纸）；预览缩略图；滑杆值右对齐；危险操作确认 |
| v19 | 系统-管理权-密码 | F | 密码控件组；强度提示；保存条 |
| v20 | 系统-管理权-SSH | F | 开关/端口/接口表单；危险提示 |
| v21 | 系统-管理权-SSH 密钥 | F/T | 密钥表 + 添加表单；指纹 mono；空态 |
| v22 | 系统-管理权-HTTP | F | 端口/重定向/证书表单；错误行内联 |
| v23 | 系统-管理权-仓库公钥 | T | 公钥表；指纹/有效期 mono；空态 |
| v24 | 系统-启动项 | T | 启动脚本表；启用状态点；行内操作降级 |
| v25 | 系统-计划任务 | L/F | crontab 编辑器（mono textarea）+ 说明卡；保存条 |
| v26 | 系统-挂载点 | T/F | 挂载表 + 交换分区表；容量进度条；设备名 mono |
| v27 | 系统-LED | T/F | LED 表 + 编辑表单；颜色/触发用状态点 |
| v28 | 系统-备份/刷机 | F/X | 备份/恢复/刷机三卡分组；危险操作实心 err + 确认；文件选择 36px |
| v29 | 系统-重启 | X | 单卡 + 确认模态；主按钮 err 实心；页脚贴底 |
| v30 | 网络-接口 | T/F | 接口概览卡 + 接口表；状态点/协议/IPv4/IPv6 mono；移动端接口卡（保留 v1.8 结构，换 v2 间距） |
| v31 | 网络-路由 | T | 静态路由表 + 规则；目标/网关 mono；空态 |
| v32 | 网络-DHCP | F/T | 常规设置卡 + 静态租约表；租约表 sticky；MAC/IP mono |
| v33 | 网络-DNS | F | 转发/DNS 服务器/缓存表单；动态列表；帮助文字 |
| v34 | 网络-诊断 | F/L | 命令输入表卡 + 输出日志区；ping/traceroute 输出 mono |
| v35 | 防火墙-常规设置 | F | 常规/区域/转发三卡；区域表状态点；保存条 |
| v36 | 防火墙-端口转发 | T/F | 规则表 + 添加表单；端口/地址 mono；行内操作降级 |
| v37 | 防火墙-通信规则 | T/F | 同 v36；规则多时 sticky 表头；长备注换行 |
| v38 | 防火墙-NAT 规则 | T/F | 同 v36；SNAT/DNAT 标签用状态点 |
| v39 | 防火墙-IP 集 | T/F | 集合表 + 条目编辑；条目长值换行 |
| v40 | 防火墙-自定义规则 | L | nft 规则文本编辑器（mono）+ 校验提示 |
| v41 | 网络-无线 | F/T | 无线电卡（频段/信道/带宽/客户端数）+ 关联站点表；SSID/加密状态点 |
| v42 | 网络-交换机 | T/F | 端口表 + VLAN 表；端口状态点 |
| v43 | Dockerman-概览 | O/T | 概览 KV + 容器表；镜像/状态/端口 mono；长 JSON 换行 |
| v44 | Dockerman-配置 | F | 配置表单；路径/镜像源 mono |
| v45 | Dockerman-容器列表 | T | 容器表 sticky；状态点；行内操作降级 |
| v46 | Dockerman-新建容器 | F | 长表单分卡（基础/网络/挂载/环境）；帮助文字 |
| v47 | Dockerman-镜像 | T | 镜像表；大小右对齐；拉取操作 |
| v48 | Dockerman-网络 | T | 网络表；子网/网关 mono |
| v49 | Dockerman-新建网络 | F | 表单卡；驱动下拉；校验 |
| v50 | Dockerman-卷 | T | 卷表；挂载点 mono |
| v51 | Dockerman-事件 | L | 事件日志流；时间戳 mono；工具栏 |
| v52 | OpenClash-运行状态 | O/G | 第三方容器归一化：透明外层 + 主题卡片；状态/延迟用状态点 |
| v53 | OpenClash-插件设置 | F/G | 表单卡化；第三方 tab 用分段控件；不覆盖其组件类 |
| v54 | OpenClash-覆写设置 | F/G | 同上；长文本域 mono |
| v55 | OpenClash-订阅 | T/F/G | 订阅表 + 操作；URL 长值换行 |
| v56 | OpenClash-配置文件管理 | T/G | 文件表；路径 mono；行内操作降级 |
| v57 | OpenClash-运行日志 | L/G | 日志区；保留其自身日志组件，仅统一外框/间距 |
| v58 | 404 错误页 | E | 居中空态：大号 404 + 说明 + 返回按钮；保持 blank 布局 |
| v59 | 退出确认页 | S | 居中卡片 + 确认/取消；材质卡 |
| v60 | Dashboard | S/O | 只消费 v2 token（`--qz-*`），卡面不改；壳层页头隐藏/兼容；与 Dashboard 重设计草稿解耦 |

### 5.2 Quartz 自有扩展页

| 页面/路径 | 原型 | v2 适配要点 |
| :--- | :--- | :--- |
| `admin/dashboard`（luci-app-dashboard） | S/O | 不改卡面；新 token 向后兼容；Dashboard 自带 Tailwind 层序不变；页头由 dashboard 自己管理时跳过注入 |
| `admin/system/quartz-config`（Quartz Theme） | F | 外观卡（模式/不透明度/模糊）+ 壁纸卡（预览/上传/移除）；滑杆右侧数值；危险操作确认；上传进度用进度条 |
| `admin/system/quartz-screen`（Screen Display） | O/F | 状态页 KPI（屏幕/亮度/页面）+ 预览图卡；设置页表单卡；小屏预览用 `--qz-bg-well` 边框 |
| `admin/vpn/tailscale`（3 页） | O/T/F/L | 状态卡（backend state 点）+ peers 表 + 设置表单 + 日志；长 tailnet 名称换行 |
| `admin/network/usb-tether`（2 页） | O/F | 状态卡（已连接/备援 metric）+ 设置表单；设备名 mono |
| `admin/services/lucky`、`ttyd`、`easytier`、`ttl`、`mosdns`、`homebox`、`fancontrol`、`usb-tether` 等 | G/F/T | 统一第三方归一层：外层透明、内容卡片化、表格/表单/日志按 4.6–4.11 处理；不修改第三方自身组件类 |

### 5.3 第三方扩展页（当前镜像/预装）

| 应用/页面 | 原型 | v2 适配要点 |
| :--- | :--- | :--- |
| qmodem：Overview / Network Config / AT Debug / Advanced / SMS / SIM / Settings | G/O/F/L | 外层容器透明；信息区段卡片化；AT 输出/短信列表用日志/列表规范；信号/运营商/网络制式用状态点；自定义 tab 用分段控件；保留其内联样式优先级兜底 |
| bandix：Status / Connections / DNS / Settings | G/O/T/F | 继续用限定 `!important` 归零其内联底色；统计卡改 `--qz-bg-well`；连接/DNS 表 sticky；过滤输入用井面 |
| OpenClash（6 页） | G | 维持 v1.8 的 `revert-layer` 兜底；只统一外层卡片/页签/日志；其 `oc.css` 组件不动 |
| Dockerman（9 页） | T/F/L | 见 5.1 v43–v51 |
| fancontrol（曲线页） | G/F | 图表外框柔化；曲线表格 mono；表单卡 |
| HomeBox / Lucky / EasyTier / TTL | G | 通用第三方归一层；若页面完全自绘则只做外层卡片与排版，不强行重排 |

### 5.4 响应式验收矩阵

| 视口 | 必测页面 | 判定 |
| :--- | :--- | :--- |
| 390×844 | 概览/接口/防火墙规则/软件包/无线/qmodem/登录 | 无页面级横向溢出；表格一行一卡；操作条 16px 内缩；触控 ≥44px |
| 768×1024 | 防火墙规则/软件包/系统设置 | 页签可横滚；卡片不挤压；表格可横滚 |
| 1440×900 | 全部 60 页 | 内容列铺满；页头/卡片/表格对齐；短页操作条贴底 |
| 1920×1080 | 概览/接口/软件包/OpenClash | 无「页签宽、卡片窄」错位；长值不撑破 |
| 2560×1440 | 概览/Dashboard | 内容列铺满，不出现超宽空轨 |

---

## 6. 实现方案

### 6.1 文件级改动（生产实施时）

| 文件 | 改动 | 风险 |
| :--- | :--- | :--- |
| `root/www/luci-static/quartz/cascade.css` | token v2、shell 浮层、页头/卡片/表格/表单/页签/操作条/移动端规则；保留 v1.8 的 cbi 机制规则与第三方兜底 | 中：选择器多，需 60 页回归 |
| `htdocs/luci-static/resources/menu-quartz.js` | 注入 `.qz-page-head`；面包屑；侧栏过滤；图标映射；active 同步；ES5 写法 | 低：只读菜单树，不改 LuCI 核心 |
| `ucode/template/themes/quartz/header.ut` | shell 新结构（品牌/搜索/侧栏底部）；`meta theme-color` 更新；保留首绘脚本与 ucode 配置注入 | 低：保持 ucode 兼容（`Math` 为空、`/100.0`） |
| `ucode/template/themes/quartz/footer.ut` | 页脚改为内容列浮条；保留版本行与 `menu-quartz` 加载 | 低 |
| `root/www/luci-static/quartz/theme.js` | 侧栏过滤交互、收起按钮、减少透明度检测；保持 ES5/无依赖 | 低 |
| `luci-app-quartz-config` | v2.0 **不新增选项**；沿用 `panel_opacity`/`blur`/`default_mode`；文案按新几何更新（如「界面不透明度」不变） | 低 |
| `dev/preview.html` | 保留 v1.8 回归；新增 v2 预览入口（可并存） | 无 |

**不变量（必须继续遵守）**：

- `root/www/` 原样安装，绕开 csstidy；`htdocs/` JS 过 classic jsmin → **ES5**。
- 主题 CSS 入层顺序 `theme < base < qz-theme < components < utilities` 不变；第三方无层 reset 的 `revert-layer` 兜底保留。
- ucode：`Math` 为空；`panel_opacity / 100.0` 必须带 `.0`。
- cbi 四个机制缺口（tooltip/progressbar/data-tab 页签/`td.cbi-value-field`）规则原样保留。
- W2.12 视口链保留；浮动操作条只改视觉，不改「短页钉底」机制。
- 零 webfont；blur 只在 chrome/模态/半透明面板；阴影只在模态。
- token 单一来源：Dashboard 继续消费 `--qz-*`，不另起色板。

### 6.2 分阶段

| 阶段 | 内容 | 验收 |
| :--- | :--- | :--- |
| V2.0 | token v2 + shell 浮层 + 页脚/操作条 + 页头注入 | 预览页双模；登录页；短页贴底 |
| V2.1 | 卡片/表格/表单/页签/按钮/状态/日志组件 | 预览页组件样张；真实 cbi 页 10 页抽查 |
| V2.2 | 页面原型规则（O/T/F/L/C/X/E）+ 第三方归一层 | 60 页 VM 双模全量；390/768/1440/1920 溢出检查 |
| V2.3 | 自有扩展页（quartz-config/screen/tailscale/usb-tether） | 各页截图 + 交互冒烟 |
| V2.4 | 第三方页（qmodem/bandix/OpenClash/Dockerman/fancontrol） | VM 装机截图；无样式压制 |
| V2.5 | 移动端与无障碍收口 | 390 全页；焦点/对比度/reduced-transparency |
| V2.6 | 真机（H5000M/FNet3399/NL68K/Photonicat） | 实机巡检 + 热更复验 |

### 6.3 验收标准

1. **60 页 VM 全量**：暗/浅双模无 STUCK、无新增 console error、无页面级横向溢出（390/1440/1920）。
2. **组件机制**：tooltip/progressbar/页签/下拉/密码组/DynamicList/表格排序全部可用（v1.8 四个缺口不回归）。
3. **布局**：短页「操作条 + 页脚」贴窗口底；长页滚动贴底；登录页几何稳定；浮层不遮挡模态/下拉。
4. **对比度**：正文/次要文字 ≥4.5:1；`text-3` 仅装饰/禁用；状态非仅颜色；焦点环可见。
5. **透明度**：`panel_opacity` 50/100 双态；chrome 跟随；`prefers-reduced-transparency` 回退实底；无 backdrop-filter 回退。
6. **性能**：CSS raw ≤80KB、gzip ≤20KB；JS <12KB；零 webfont；无滚动掉帧（真机抽查）。
7. **第三方**：OpenClash/Dockerman/qmodem/bandix 页面不塌、不被全局 reset 压制、长值不撑破。

---

## 7. 风险与取舍

| 风险 | 影响 | 缓解 |
| :--- | :--- | :--- |
| 浮层 shell 吃掉 24px 横向空间 | 1366 笔记本内容略窄 | 侧栏 232（比 v1.8 少 16px）；≤1280 可自动收窄到 216；提供收起 |
| 图标映射不完整 | 未知菜单项无图标 | 统一回退圆点；映射表只覆盖已知路径，第三方新增不阻塞 |
| 浮动操作条与页脚/短页链冲突 | 贴底错位/遮挡 | 保留 W2.12 链；操作条只改视觉；VM 短页/长页双验收 |
| sticky 表头在卡片 overflow 容器内 | 表头不吸顶或错位 | 只在明确滚动容器内启用；Safari 用 `-webkit-sticky`；不支持时退化为普通表头 |
| 玻璃在弱机型上合成开销 | 滚动卡顿 | 只挂 chrome/模态；blur 可配 0；不透明时零 backdrop-filter |
| 第三方无层样式压制 | 页面塌/组件变形 | 保留 `revert-layer` 兜底；新增第三方先做限定 `!important` 归零 |
| 16px 大圆角与 LuCI 小控件不协调 | 观感不一致 | 大圆角只用于 shell/登录/模态；卡片 12、控件 8 |
| 页头注入与第三方自绘页冲突 | 双标题/布局错位 | 注入前检测已有 `h1/h2` 与 `#view` 结构；Dashboard 等显式跳过 |

---

## 8. 待拍板决策

| # | 决策 | 选项 | 推荐 |
| :--- | :--- | :--- | :--- |
| D1 | Shell 形态 | A 浮层（12px 内缩 + 16px 圆角） / B 保持贴边 | **A**（差异最大、最像桌面级管理界面） |
| D2 | 侧边栏图标 | A 类别/页面线性图标 + 未知回退点 / B 纯文字 | **A**（提升扫描效率） |
| D3 | 页面操作条 | A 浮动圆角条 / B 贴底通栏 | **A**（与 shell 语言一致） |
| D4 | 登录页 | A 居中材质卡 / B 左右分栏品牌页 | **A**（改动小、移动端稳） |
| D5 | 新配置项 | A v2.0 不新增（沿用透明度/模糊/默认模式） / B 增加密度/强调色 | **A**（先稳住，后续加法） |
| D6 | Dashboard | A 只消费 token、不改卡面 / B 同步换壳改卡 | **A**（与 WP-3 重设计解耦） |
| D7 | 第三方页头 | A 仅 menu JS 注入、不改第三方模板 / B 逐应用改模板 | **A**（可回退、不污染上游） |
| D8 | 大圆角 | A 仅 shell/登录/模态 16px / B 全站 16px | **A**（管理界面密度优先） |

---

## 9. 评审清单（草稿阶段）

- [ ] 对照 v1.8 基线截图（`dev/shots/vm-test-dark/v02_status-overview.png`、`dev/shots/vm-test-light/v02_status-overview.png`），确认 v2 的差异是否符合预期。
- [ ] 打开 `preview-v2.html?page=overview&theme=dark|light`，确认 shell/页头/KPI/表格方向。
- [ ] 切换 `page=form|table|logs|packages|wireless|thirdparty`，确认各原型的卡片/表单/表格/日志密度。
- [ ] 打开 `preview-v2-login.html?theme=dark|light`，确认品牌时刻。
- [ ] 390px 视口截图（`capture.py --mobile`），确认表格卡片化与操作条。
- [ ] 透明度 50% / 模糊 0 / 减少透明度三态，确认 chrome 跟随与回退。
- [ ] 对 D1–D8 给出取舍；再决定是否进入 V2.0 生产实现。

---

*草稿 v0.1 —— 2026-11-29。依据：DESIGN.md v1.8、TDD v2.1.0（三 Feed 架构）、`dev/vm-test/pages.json`（60 页）、公开设计资料（Apple HIG/Liquid Glass、NN/g、WCAG、LuCI 25.12 主题契约）。*
