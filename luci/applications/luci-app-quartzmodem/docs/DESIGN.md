# WP-18 设计文档：luci-app-quartzmodem

**版本**: v0.10（M4c + 邻区扫描/小区锁定 0.2.2 + FM350-GL）
**日期**: 2026-12-07
**状态**: M1 只读页 + M2 连接/拨号/频段锁定 + M3 短信/SIM + M4a 诊断 + M4b 重启/IMEI + M4c SIM 槽位/模组管理 + 0.2.2 邻区扫描/小区锁定已实现；D1–D12 已确认（D5–D7 已落地，D8–D12 在 M5 收尾）
**依据**:
- `QuartzWrt-Builder/docs/TDD.md` §3.1/§3.2.1/§5（三 Feed、三层菜单、模式 A/B）
- `luci-theme-quartz/docs/DESIGN.md` v2.2.1（Quiet Glass token 与硬规则）
- `QuartzWrt-ThirdParty/qmodem/docs/qmodem-rpcd-interface.md`（qmodem ubus 方法面）
- `QuartzWrt-Packages/luci/applications/luci-app-dashboard/docs/AGGREGATE-API.md` §3.9（蜂窝快照契约）
- `QuartzWrt-App/docs/W6.12-CELLULAR-DESIGN.md`（App 蜂窝页的字段清单与交互结论）
- WORKPLAN §2 WP-18（本设计草稿）

**基线**: ImmortalWrt 25.12（apk）；qmodem `3.4.0_rc3`（受控 fork `quartz`）；主题 `luci-theme-quartz` v2.2.1；`quartz-daemon` r15；`quartz-app-api` r17。

---

## 0. 摘要

`luci-app-quartzmodem` 是 QuartzWrt 自有的 5G 模组管理前端，用来接替 `luci-app-qmodem-next` 在 LuCI 中的位置。

一句话方向：**把 qmodem 的“后端功能页”重组成用户的六个任务区，用一块状态甲板回答“现在能不能上网、信号怎么样”，其余配置按连接、信号、SIM、短信、系统分层展开。**

本轮只交付设计草稿与可交互 HTML 原型，不写生产代码。

**目标**
1. 首屏 3 秒内回答：是否注册、运营商、RAT、信号质量、当前速率、是否欠费/无 SIM、最近一次更新时间。
2. 六个一级任务区，旧 9 页全部有明确归宿，不再出现 `NetworkConfiguration` 这类后端命名。
3. 所有写操作有影响说明、校验和结果反馈；锁频、锁小区、切 SIM、重启、改 IMEI 不放在默认路径。
4. 完全使用 Quartz 主题 token，桌面/移动、亮/暗一致；不引入 UI 库或图表库。
5. 前端只依赖一个稳定的 `quartz-modem-api` 适配 API；qmodem 的厂商差异在适配层归一。

**非目标**
- 不重写 qmodem 的拨号、AT 传输、厂商适配、短信守护进程。
- 不在本轮实现 apk/镜像、不做 feed 发布。
- 不承诺 qmodem 没有的能力：PIN/PUK 管理、数据套餐配额、双卡双待并发、eSIM 下载。
- 不做主题门控；非 Quartz 主题下用 token 回退保证可用，但不追求同等视觉。

### 0.1 原型预览（本轮交付）

- 单文件原型：`dev/mockups/index.html`（无外部 CSS/JS/字体依赖，`file://` 直接打开）。
- 截图矩阵：`dev/mockups/shots/`（1440×900 / 2560×1440 / 390×844 × 亮/暗 × 6 页，加连接操作条、保存确认、写信、硬重启、演示面板、移动预览）。
- 复跑：`cd dev/mockups && python3 shoot.py`（Playwright Chromium；只用于设计评审，不进入固件）。
- 原型数据为模拟值，不代表任何真实网络；演示状态面板可切换正常/加载/无模组/无 SIM/过期/API 不可用。
- 真机页面证据：`dev/shots/real-nl68k/`（NL68K 临时测试页，概览/信号/SIM，1440；qmodem-next 未动）。

---

## 1. 现状与问题

### 1.1 现有页面

`luci-app-qmodem-next` 是纯客户端 LuCI JS，无 Lua/CBI，菜单注册在 `root/usr/share/luci/menu.d/luci-app-qmodem-next.json`：

| # | 菜单标题 | 路由 | 实际职责 |
|---|---|---|---|
| 1 | QModem / Overview | `admin/modem/qmodem/overview` | 模组、SIM、网络、小区四组信息表 + 进度条 |
| 2 | NetworkConfiguration | `.../network_config` | 全局拨号开关、每模组 APN/认证/PDP/DNS/metric/桥接/延时 |
| 3 | AT Debug | `.../debug` | AT 端口选择、自由命令、快捷命令、输出 |
| 4 | Advanced Modem Config | `.../config_advanced` | 内层页签：拨号模式、网络偏好、IMEI、邻区/锁小区、锁频、重启 |
| 5 | SMS Messages | `.../sms` | 会话列表、对话、写信、存储、模式 |
| 6 | SIM Card SMS | `.../sms_sim` | SIM 原始短信列表/删除 |
| 7 | SMS Forwarder | `.../sms_forward` | 转发实例（Telegram/Webhook/ServerChan 等） |
| 8 | SIM Switch | `.../sim_switch` | 双卡槽切换 |
| 9 | QModem Settings | `.../settings` | 探针、扫描、模组增删、槽位配置 |

另有一个隐藏路由 `sms/conversation/*` 和状态页 include `11_modem.js`。

### 1.2 主要问题

1. **按后端切页，不按任务切页**：APN 在“网络配置”，网络偏好/锁频/锁小区在“高级配置”，IMEI/重启也在“高级配置”，用户为了“让网更快”要在 3 个页面之间跳。
2. **概览信息层级弱**：四张可折叠/可拖拽的长表把 SIM、网络、小区混在一起；`warning_message` 被静默丢弃；信号只有进度条，没有原始值、单位和质量档位。
3. **缺少状态设计**：无模组、无 SIM、注册中、已注册无数据、数据过期、轮询失败没有统一空态/错误态；失败信息常以裸字符串出现。
4. **写操作缺少影响说明**：锁频/锁小区/SIM 切换/重启/IMEI 直接执行或仅标准确认；qmodem README 明确警告锁频/锁小区可能中断服务。
5. **交互不一致**：表单页用标准 Save/Apply，只读页把 `handleSave` 置空；内层页签、折叠、拖拽、localStorage 状态各自实现。
6. **已有缺陷**（设计要绕开，不在本包复制）：
   - AT Debug 发送 `use_ubus`，rpcd 读 `use_ubus_flag`，勾选框无效；
   - `bridge_port` 选项值从未加载；
   - 短信编码选择器只是显示，后端恒 UCS2；
   - database 模式下 SIM 短信删除把列表索引当 DB id；
   - 概览 `state !== 'disabled'` 与 `enabled !== '0'` 两套语义。

### 1.3 旧页 → 新六段映射

| 旧页面/区块 | 新位置 | 说明 |
|---|---|---|
| Overview 的模组/SIM/网络/小区表 | 概览 + 信号 + SIM + 系统 | 按“状态/射频/卡/设备”拆开 |
| NetworkConfiguration | 连接 | APN/认证/PDP/DNS/metric/拨号控制 |
| Advanced · DialMode / RatPrefer | 连接 | 网络偏好、USB 拨号模式 |
| Advanced · IMEI / Reboot | 系统 / 工具 | 高危区，输入确认 |
| Advanced · NeighborCell / LockBand | 信号 / 锁定 | 邻区表 + 锁小区 + 频段矩阵 |
| AT Debug | 系统 / 工具 | AT 控制台 + 快捷命令 |
| SMS Messages | 短信 / 会话 | 双栏会话与写信 |
| SIM Card SMS | 短信 / 存储 | SIM 存储用量与清理，不再做原始列表主界面 |
| SMS Forwarder | 短信 / 转发 | 转发实例与测试 |
| SIM Switch | SIM | 槽位切换 + 重拨确认 |
| QModem Settings | 系统 / 管理 | 探针、扫描、模组增删、槽位 |
| 状态页 Modem Info | 不保留 | 由概览/Dashboard 卡承担 |

---

## 2. 设计原则与外部依据

### 2.1 六条原则

1. **状态先行**：每页顶部都有同一块状态条；先回答“现在怎么样”，再给配置。
2. **任务分区**：一级导航只放用户目标（概览/连接/信号/SIM/短信/系统），配置项按目标归位。
3. **原始值优先**：信号永远同时给 5 格、原始数值、单位、质量档位和数据新鲜度；5 格只是摘要。
4. **渐进披露**：默认只显示高频项；锁频、锁小区、IMEI、AT、探针、槽位放进“高级/工具”并折叠。
5. **危险操作显式化**：说明影响、二次确认、最高危操作输入确认；不使用默认“确定”。
6. **克制材质**：Quiet Glass 硬规则优先于“看起来炫”；层级靠灰阶、描边、留白和等宽数字。

### 2.2 外部依据（检索记录）

| 来源 | 关键结论 | 本设计的采用 |
|---|---|---|
| Apple HIG · Accessibility <https://developer.apple.com/design/human-interface-guidelines/accessibility> | 舒适触控目标 44×44 pt；正文 4.5:1、大字 3:1；不能只靠颜色 | 移动端 44px 目标；状态一律“点 + 文字”；正文最低 `--qz-text-2` |
| Apple HIG · Segmented Controls <https://developer.apple.com/design/human-interface-guidelines/segmented-controls> | 5–7 段以内，用于同一对象的相近选择 | 一级 6 段；二级只在信号/SMS/系统内用锚点或双栏，不再套多层页签 |
| Apple HIG · Sidebars <https://developer.apple.com/design/human-interface-guidelines/sidebars> | 侧栏最多两级；窄屏改 tab bar/抽屉 | 沿用主题侧栏；移动端抽屉 + 单行横向页签 |
| Material 3 · Window size classes <https://m3.material.io/foundations/layout/applying-layout/window-size-classes> | <600 compact；600–839 medium；840–1199 expanded；≥1200 large | 断点 600/840/1200；KPI 4→2 列（移动保持 2×2） |
| Material 3 · Navigation rail <https://m3.material.io/components/navigation-rail/overview> | 3–7 个目的地；rail 适合中大窗口 | 6 个一级目的地；桌面用分段导航，不额外加 rail |
| Material 3 · State layers <https://m3.material.io/foundations/interaction/states/state-layers> | hover/focus/press 用半透明叠加 | 复用主题 `--qz-hover/--qz-active`；焦点环 3px |
| WCAG 2.2 · Target Size <https://www.w3.org/WAI/WCAG22/Understanding/target-size-minimum.html> | 最小 24×24 CSS px | 桌面 32px、移动 44px，高于下限 |
| WCAG 2.2 · Contrast <https://www.w3.org/WAI/WCAG22/Understanding/contrast-minimum.html> | 正文 4.5:1；大字 3:1 | 不用 `--qz-text-3` 承载可读文本；状态文字用 `-text` 变体 |
| WCAG 2.2 · Non-text Contrast <https://www.w3.org/WAI/WCAG22/Understanding/non-text-contrast.html> | 控件边界/状态 3:1 | 输入框、选中态、焦点环按 3:1 校 |
| WCAG 2.2 · Focus Appearance <https://www.w3.org/WAI/WCAG22/Understanding/focus-appearance.html> | 焦点指示至少 2px 周长、3:1 | `0 0 0 3px var(--qz-focus)` |
| WCAG 2.2 · Animation from Interactions <https://www.w3.org/WAI/WCAG22/Understanding/animation-from-interactions.html> | 非必要动效可关闭 | 只做颜色/透明度 160ms；`prefers-reduced-motion` 全关 |
| NN/g · Progressive Disclosure <https://www.nngroup.com/articles/progressive-disclosure/> | 先高频后低频；超过两层披露伤害可用性 | 一级 6 段 + 页内锚点/折叠，不做三层页签 |
| NN/g · Dashboard Preattentive <https://www.nngroup.com/articles/dashboards-preattentive/> | 长度/位置编码数量；避免仪表盘；关键信息单屏 | 用 5 格、KPI 条、折线；不用 gauge/3D |
| NN/g · Empty States <https://www.nngroup.com/articles/empty-state-interface-design/> | 解释为什么空 + 下一步；加载中不能说“无记录” | 每种空态给原因与操作（扫描/插卡/重试） |
| NN/g · Confirmation Dialog <https://www.nngroup.com/articles/confirmation-dialog/> | 只用于严重/不可逆操作；说明后果；按钮写动作 | 锁频/锁小区/切 SIM/重启/IMEI 各自写清影响 |
| NN/g · Error Messages <https://www.nngroup.com/articles/error-message-guidelines/> | 就地、具体、可恢复、保留输入 | 字段级错误 + 卡片级错误 + 重试，不用全局红条代替 |
| NN/g · Skeleton Screens <https://www.nngroup.com/articles/skeleton-screens/> | <1s 不显示；2–10s 用骨架；>10s 进度/可中断 | 首屏 400ms 骨架；邻区扫描显示进度 |
| MikroTik LTE/5G <https://help.mikrotik.com/docs/spaces/ROS/pages/30146563/LTE+5G> | 注册/运营商/RSRP/RSRQ/SINR/主载波/CA/邻区 | 服务小区表 + CA 卡 + 邻区表 |
| Teltonika Mobile Signal <https://wiki.teltonika-networks.com/view/Mobile_Signal_Strength_Recommendations> | RSRP/RSRQ/SINR 质量档位；RSSI 单独会误导 | 档位参考 Teltonika，页面注明“原始值优先” |
| Huawei CPE 信号说明 <https://consumer.huawei.com/en/support/content/en-us16017504/> | 原始测量是信号格背后的真相 | 5 格旁始终显示 RSRP/SINR 数值 |
| Cradlepoint Cellular Health <https://docs.cradlepoint.com/r/NetCloud-Manager-Router-Dashboard/Overview-of-the-Cellular-Health-Page> | SINR/RSRP/RSRQ/RSSI 汇总对比 + 质量分区 | 信号页四指标并列；颜色只做状态标签 |
| QModem README <https://github.com/FUjr/QModem> | 锁频/锁小区/SIM 切换可能中断服务，需要恢复步骤 | 高危区独立、强确认、显示当前锁定状态 |

> 说明：三家厂商的 RSRP/SINR 档位并不一致；本设计只把档位当“参考标签”，不把某个厂商阈值写死为唯一真相。

### 2.3 Quartz 硬规则（不可违反）

来自 `luci-theme-quartz/docs/DESIGN.md` §1：
1. 禁止渐变、发光、装饰性动画（pulse/bounce/spin）。
2. 阴影 ≤2px 扩散，仅模态使用；深度用灰阶 + 1px 描边。
3. 边框 1px，.08/.12 两档。
4. 卡片 12px、shell/模态 16px、按钮/输入 8px；禁止胶囊化（ status 小圆点除外）。
5. 过渡只挂 color/background-color/border-color/opacity，160ms `cubic-bezier(.2,0,0,1)`；仅侧栏抽屉允许 transform。
6. 按压缩放禁止；彩色只用于文字高亮、状态色、主按钮和 KPI 细条，禁止彩色背景块。
7. `prefers-reduced-motion` 时移除全部过渡。

**结论**：不使用通用的玻璃拟态卡片、渐变 hero、整条染色的信号条、胶囊 chip、悬浮放大动效。现代感来自信息层级、留白、等宽数字、状态甲板和克制的分段控件。

---

## 3. 信息架构

### 3.1 六个一级任务区

| 段 | 回答的问题 | 核心内容 | 默认动作 |
|---|---|---|---|
| 概览 | 现在能不能上网、信号怎么样 | 状态甲板、KPI、RSRP 曲线、服务小区/CA、流量、SIM、设备摘要 | 重新拨号 / 查看信号 |
| 连接 | 怎么上网 | 拨号状态、APN/认证/PDP/PIN、DNS/metric、网络偏好、USB 拨号模式、高级拨号参数 | 保存并应用 |
| 信号 | 信号好不好、锁在哪 | 实时指标 + 曲线、服务小区、CA、邻区、频段锁定、小区锁定 | 扫描邻区 / 应用锁定 |
| SIM | 卡是什么状态 | SIM 状态、运营商、槽位切换、SMS 存储、PIN 说明 | 切换卡槽（需确认） |
| 短信 | 收发与转发 | 会话 + 对话、写信、发送状态、SIM 存储、转发实例 | 新短信 / 发送 |
| 系统 | 设备与诊断 | 设备/固件/USB/温度、IMEI、AT 控制台、拨号日志、重启、模组扫描/管理、探针设置 | 刷新 / 工具 |

### 3.2 全局壳

```
┌ 侧栏（主题 chrome，232px）─┐ ┌ 顶栏（面包屑 / 搜索 / 状态 / 外观）──────┐
│ QuartzWrt                  │ │ 网络 › 5G 模组                          │
│ 总览                       │ ├─────────────────────────────────────────┤
│  概览                      │ │ 5G 模组        [主模组 ▾] [刷新] [更多] │
│  5G 模组  ← active         │ │ 连接、信号与短信          更新于 3s 前  │
│  网络 / 无线               │ ├─────────────────────────────────────────┤
│ 服务                       │ │ ● 中国联通 5G·SA  ▮▮▮▮▯ -85 dBm n78     │
│  短信 / 软件包 / 防火墙     │ │ ↓86.4 Mbps ↑12.1 Mbps   [概览][连接]…   │
│ 系统                       │ ├─────────────────────────────────────────┤
│  系统 / 日志               │ │ 页面内容                                │
└────────────────────────────┘ └─────────────────────────────────────────┘
```

- **页头**：eyebrow `网络 / 调制解调器` → h1 `5G 模组` → 说明；右侧模组切换、刷新、更多（断开、重启）。
- **常驻状态条**（所有页签可见）：运营商 logo + 名称、RAT 徽标、注册状态点、dashboard 同款 5 段信号表 + RSRP、band chip、↓/↑ 速率、“更新于 Xs 前”。
- **主导航**：6 段分段控件；移动端单行横向滚动，不换行、不压缩标签。
- **模组切换**：单模组显示别名/型号；多模组用带状态点的弹出选择；选择存 `localStorage`（`quartzmodem.modem`）。
- **深链**：`#/overview`、`#/connection`、`#/signal`、`#/sim`、`#/sms`、`#/system`；路由保持 `admin/modem/qmodem`（延续现有书签），菜单标题改「5G 模组」。
- **页面标题**：菜单/面包屑用「5G 模组」，H1 也用「5G 模组」；不出现 `QModem`、`NetworkConfiguration`、`Advanced Modem Config` 等旧标题。

### 3.3 页面 × 状态矩阵

| 状态 | 概览 | 连接 | 信号 | SIM | 短信 | 系统 |
|---|---|---|---|---|---|---|
| 加载中 | 骨架屏 | 骨架 + 表单禁用 | 骨架 | 骨架 | 列表骨架 | 骨架 |
| 未检测到模组 | 空态 + 扫描 | 空态 + 去管理 | 空态 | 空态 | 空态 | 管理页可用 |
| 无 SIM | 甲板降级 + 插卡提示 | 表单禁用 + 提示 | 可看射频无服务 | 空态 + 检查卡 | 不可用 | 可用 |
| 正在搜索 | 状态点 warn + 文案 | 可配置 APN | 显示搜索中 | 正常 | 正常 | 正常 |
| 已注册无数据 | 甲板部分字段缺失 + 错误芯片 | 正常 | 指标缺失提示 | 正常 | 正常 | 正常 |
| 数据过期 | 时间戳 warn + 重试 | 同上 | 曲线断点 + warn | 同上 | 同上 | 同上 |
| 适配 API 不可用 | 全局错误卡 + 安装指引 | 同左 | 同左 | 同左 | 同左 | 同左 |
| 模组不支持某能力 | 隐藏/禁用对应卡并说明 | 隐藏对应字段 | 锁定区禁用 | 槽位切换禁用 | 转发仍可用 | 工具禁用 |

---

## 4. 页面设计

### 4.1 概览（状态甲板）

```
┌ 模组健康卡（多模组时）──────────────────────────────────────────────┐
│ [主模组 · FM150-AE  中国联通 5G·SA  -85 dBm  ● 已注册] [备援 · RM520N 4G] │
└──────────────────────────────────────────────────────────────────────┘
┌ 状态甲板（左右两区）─────────────────────────────────────────────────┐
│ [联通 logo] 中国联通  PLMN 46001            [5G SA] ● 已连接 [QMI]     │
│ ┌ 左区：主结论 ───────────────────────┐ ┌ 右区：近 10 分钟 ──────┐ │
│ │ RSRP  -76 dBm  ▬▬▬▬▬ 优秀   ↓/↑ 速率 │ │ -75                    │ │
│ │ SINR 18 · RSRQ -11 · RSSI — · CQI —  │ │  ╱╲╱╲  面积 + 平滑     │ │
│ │ [n78][100 MHz][PCI 161][ARFCN]       │ │ -83  10分钟前 / 现在    │ │
│ └─────────────────────────────────────┘ └────────────────────────┘ │
└──────────────────────────────────────────────────────────────────────┘
┌ KPI ──────────────┐ ┌ KPI ──────────────┐ ┌ KPI ──────────────┐ ┌ KPI ──────────────┐
│ 下行流量 866.2 MB│ │ 上行流量 352 MB   │ │ 信号 CQI —       │ │ 服务小区 n78     │
└───────────────────┘ └───────────────────┘ └───────────────────┘ └───────────────────┘
┌ 服务小区与载波聚合 ─────────────────┐ ┌ 流量 ──────────────┐ ┌ SIM ──────────────┐
│ 表：RAT/Band/ARFCN/PCI/BW/SCS/TAC   │ │ RX/TX/重置计划      │ │ 状态/槽位/存储     │
│ CA: PCC n78 + SCC n1                │ │                     │ │                    │
└─────────────────────────────────────┘ └─────────────────────┘ └────────────────────┘
┌ 设备 ────────────────────────────────────────────────────────────────┐
│ 型号 / 固件 / AT 端口 / USB / 温度 / 电压 / IMEI（掩码）              │
└──────────────────────────────────────────────────────────────────────┘
```

**内容与规则**
- 甲板是所有页签的“第一结论”；所有值来自 `snapshot`，不单独散调 qmodem。**左区主结论 + 右区曲线**，不再使用三列指标横排。
- 信号：运营商 logo（PLMN 映射）+ 5 段横向信号表 + RSRP 大字 + 质量标签；左区微指标条放 SINR/RSRQ/RSSI/CQI·AMBR；颜色只落在信号表激活段/质量标签/状态点，不做整条染色。
- 速率：`↓/↑` + 数值 + 单位；0 时显示 `—`，不显示 `0 Mbps` 噪音。
- 时间戳：`更新于 3s 前`；30s 变 warn，60s 变 err 并提供重试。
- 多模组：甲板上方健康卡；点击切换选中模组；当前卡用 `border-strong` + “当前”标签。
- 空态：未检测到模组 → “扫描模组” + “打开系统/管理”；无 SIM → 甲板保留射频值但标注“SIM 未就绪”。
- 主操作：M1 只读；M2 在左区底部放 `重新拨号/连接`（primary）+ `断开`（更多菜单，danger text）。
- 所有卡片标题右侧可放一个低权重“详情”链接，跳到对应页签/锚点。

### 4.2 连接

```
┌ 拨号状态 ────────────────────────────────────────────────────────────┐
│ ● 已连接   10.42.0.23 / 64:ff9b::...   QMI   APN 3gnet   3 天 14 小时 │
│                                            [重新拨号] [断开]          │
└──────────────────────────────────────────────────────────────────────┘
┌ 接入配置 ────────────────────────────────────────────────────────────┐
│ 自动拨号 [开]     APN [3gnet________]     认证 [PAP ▾]                │
│ 用户名 [________] 密码 [********]         PDP [IPv4v6 ▾]  索引 [1]    │
│ SIM PIN [****]    强制 APN [关]                                       │
└──────────────────────────────────────────────────────────────────────┘
┌ 网络偏好 ────────────────────────────────────────────────────────────┐
│ RAT: [5G SA+NSA] [5G NSA] [LTE] [WCDMA] [自动]                        │
│ USB 拨号模式: [QMI] [ECM] [MBIM] [RNDIS] [NCM]  ⚠ 切换后需重启模组   │
└──────────────────────────────────────────────────────────────────────┘
┌ 路由与 DNS ──────────────────────────────────────────────────────────┐
│ metric [10]  DNS [223.5.5.5 ×] [119.29.29.29 ×] [+ 添加]              │
│ [x] 使用对端 DNS   [x] 启用 IPv6 前缀   [ ] 桥接模式（高级）           │
└──────────────────────────────────────────────────────────────────────┘
▸ 高级拨号参数（pre-dial delay / post-init delay / AT 预置 / do-not-add-DNS / NAT）
┌ 浮动操作条 ─────────────────────────────────────────────────────────┐
│ 有未保存修改                                  [还原] [保存并应用]      │
└──────────────────────────────────────────────────────────────────────┘
```

**规则**
- 表单按“接入 → 偏好 → 路由 → 高级”分组；默认只开前两组，路由/高级折叠。
- 保存前做字段级校验：APN 1–100 字符、PDP 枚举、metric 0–65535、PIN 4–8 位数字、DNS IPv4/IPv6。
- 保存走 `config_set`，适配层负责 UCI 白名单校验 + 单次 batch commit；是否重新拨号由用户确认，前端只显示 pending/成功/失败。
- 需要重拨的变更先弹确认：“应用后模组将重新拨号，网络会短暂中断（约 10–30 秒）。”按钮写“保存并重拨”，不写“确定”。
- 无 SIM / 模组未注册时表单只读，顶部说明原因。
- USB 拨号模式切换是独立动作，提示需重启模组；不混在保存里。

### 4.3 信号

页内锚点：`实时信号 / 服务小区 / 邻区 / 锁定`（吸顶芯片行，不用第二层页签）。

**实时信号**
- 与概览同构的左右两区：左区 RSRP + 5 段信号表 + 质量标签 + RAT/Band/PCI chips + SINR/RSRQ/RSSI/CQI 微指标条 + DL/UL/SCS/TAC chips；右区 RSRP 曲线（60 槽，近 10 分钟，面积 + 平滑 + Y 轴刻度）；
- 质量刻度卡：优秀/良好/一般/较弱/差 + 各指标范围，注明“档位为参考值，原始值优先”。

**服务小区**
- 表：RAT / Band / ARFCN / PCI / UL-DL 带宽 / SCS / TAC / Cell ID / MCC-MNC；
- 载波聚合：PCC/SCC 卡片，显示 band、带宽、PCI、ARFCN；无 CA 时空态“当前无载波聚合”。

**邻区**
- 表：RAT / PCI / ARFCN / Band / RSRP / RSRQ / SINR / 类型（本区/同频/异频/异系统）；
- “扫描邻区”按钮 → 进度条/禁用 → 更新时间；扫描是显式只读动作，不随 5s 快照轮询自动执行（Quectel QENG 扫描可达数十秒）；
- 行内“锁定此小区”把 RAT/PCI/ARFCN/Band/SCS 填入锁定表单（不直接写入）；
- 适配层归一厂商差异：dBm/dB、band 数字 + `n78/B3` 标签、缺失值为 `—`；Fibocom 旧版脚本列偏移的数值标记 `legacy` 并提示近似换算。

**锁定**
- 频段矩阵：NR 与 LTE 分组，band chip 多选；“全选/清空/应用”；
- 小区锁定表单：RAT、PCI（可选）、ARFCN（必填）、Band（NR 必填）、SCS、开机自动锁定（qmodem `lockcell_boot_hook`）；Fibocom 锁定/解除写 EFS，成功后提示重启模组（手册 V3.6.7 Note 3）；
- 当前锁定状态 + “解除锁定”；状态来自 `get_neighborcell` 的 `lockcell_status`（Fibocom/Quectel），未扫描时显示“未读取”；
- 顶部警告：“锁频/锁小区可能使模组无法注册；应用后会自动重新搜网。请确认你知道恢复方式。”；
- 模组不支持锁定时整区禁用并说明（如 Air724UG/OpenLuAT），不隐藏，避免用户以为功能丢失；
- 不自动回滚：qmodem 无统一回滚接口，恢复方式固定为“解除锁定”或重启模组；开机自动锁定在解除时一并清除。

### 4.4 SIM

- 状态卡：就绪/未就绪/缺失、运营商、PLMN、槽位 1/2、可切换能力；
- 槽位切换：按钮 + 确认（“切换后模组将重新拨号，当前连接会中断”）；
- 身份卡：IMSI/ICCID 默认掩码，点“显示”才展开；不做复制按钮（避免误分享）；
- SMS 存储：已用/总量、存储选择（ME/SM）、应用；
- PIN 说明：v1 只支持“拨号时使用 PIN”（连接页字段），不做启用/关闭/修改 PIN、不做 PUK 解锁；
- 能力卡：SMS / SIM 切换 / 流量统计 / 温度等 capability chips；
- 空态：未检测到 SIM → “检查卡槽/清洁触点/重启模组”，并给“重新扫描”动作。

### 4.5 短信

桌面双栏：会话列表 320px + 对话；移动单栏：列表 → 对话（返回按钮）。

**会话列表**
- 搜索、全部/未读筛选、未读数；
- 每项：联系人首字母块（非 emoji）、名称/号码、最后一条摘要、时间、未读 badge；
- 空态：“暂无短信” + “新建短信”。

**对话**
- 收到的消息左对齐、`--qz-bg-well`；发出的右对齐、`--qz-bg-raised` + 1px 边框；不用彩色气泡。
- 元信息：时间、发送中/已发送/失败；失败行内“重试”。
- 顶部：联系人、号码、标记已读、删除会话（确认）。
- 写信：收件人（国家码 + 号码）、正文、字数/编码自动提示（UCS-2 70 字/条，超出分段）、发送。
- 编码不提供假选择器；后端恒 UCS2，界面只显示“UCS-2 · 2 条”。

**存储与转发**
- SIM 存储：已用/总量、清理（确认）；
- 转发：实例列表（启用、目标类型、目标摘要、测试）；新建/编辑用模态；API JSON 放折叠“高级”；
- 转发测试结果就地显示成功/失败，不弹全局通知。

### 4.6 系统

页内锚点：`设备 / 工具 / 日志 / 管理`。

**设备**
- KV 网格：型号、厂商、固件、AT 端口、USB 模式/速率、电压、温度、在线时长、IMEI（掩码）、连接状态、能力 chips。

**工具**
- AT 控制台：端口选择（白名单）、快捷命令 chips（ATI / AT+CSQ / AT+COPS? / AT+CGATT?）、输入、发送、输出 `<pre>`、历史/清空；首次使用显示警告“直接操作模组，错误命令可能导致断网”。
- IMEI：当前掩码、输入 15 位、确认需输入当前 IMEI 后四位；说明合规与风险。
- USB 模式：当前模式 + 切换（需重启）；与连接页的偏好区分：这里是“模组 USB 复合模式”，连接页是“拨号协议偏好”。
- 重启：软重启（AT）普通确认；硬重启（GPIO）需输入 `REBOOT`，显示预计断网时间。
- 流量：保存/清零统计、重置计划（每月 1 日 00:00）。

**日志**
- 拨号日志：自动刷新开关、下载、清空（确认）、行数、等宽 `<pre>`；空态“暂无日志”。

**管理**
- 扫描：USB / PCIe / 全部；进度与结果；扫描中禁用重复点击。
- 模组表：别名、路径、型号、状态、AT 端口、操作（编辑/移除）；移除需确认。
- 探针设置：start delay、scan flags、timeouts、workers 折叠在“高级”里；默认收起。
- 槽位配置：type/slot/alias/metric/LED/GPIO 折叠在“高级”里。

---

## 5. 视觉规范

### 5.1 Token（来自主题 v2.2.1）

| 用途 | 亮色 | 暗色 |
|---|---|---|
| 窗口底 `--qz-bg-base` | `#ededf0` | `#0e0e10` |
| 面板 `--qz-bg-panel-rgb` | `255,255,255` | `34,34,36` |
| 下沉面 `--qz-bg-well-rgb` | `236,236,240` | `23,23,25` |
| 抬升面 `--qz-bg-raised` | `#ffffff` | `#3a3a3d` |
| chrome `--qz-chrome-rgb` | `250,250,252` | `30,30,33` |
| 描边 `--qz-border` | `rgba(0,0,0,.075)` | `rgba(255,255,255,.085)` |
| 强描边 `--qz-border-strong` | `rgba(0,0,0,.13)` | `rgba(255,255,255,.14)` |
| 正文 `--qz-text` | `rgba(0,0,0,.88)` | `rgba(255,255,255,.94)` |
| 次要 `--qz-text-2` | `rgba(0,0,0,.56)` | `rgba(255,255,255,.66)` |
| 装饰/禁用 `--qz-text-3` | `rgba(0,0,0,.34)` | `rgba(255,255,255,.38)` |
| 主色 `--qz-accent` | `#007aff` | `#0a84ff` |
| 主色文字 `--qz-accent-text` | `#0062cc` | `#6cb4ff` |
| 成功 `--qz-ok` | `#248a3d` | `#32d74b` |
| 警告 `--qz-warn` | `#b25000` | `#ff9f0a` |
| 错误 `--qz-err` | `#d70015` | `#ff453a` |
| 焦点 `--qz-focus` | `rgba(0,122,255,.30)` | `rgba(10,132,255,.35)` |

形状：卡片 12px、shell/模态 16px、按钮/输入 8px、chip 8px、KPI 条 2px。阴影只用于模态（`0 24px 64px rgba(0,0,0,.35)`）。

### 5.2 字体与数字

- 正文/标题：`"MiSans VF", -apple-system, "PingFang SC", "Microsoft YaHei", ...`；生产主题自带 MiSans 子集。
- 技术值：`--qz-font-mono`；`font-variant-numeric: tabular-nums`。
- 字号角色：
  - 页标题 22px/600；区段标题 15px/600；正文 13px/400；标签 12px/600（大写、字距 .5px）；
  - 甲板 RSRP 34px/600；KPI 21px/600；卡片内大值 28px/600；单位 12px/500 `--qz-text-2`。
- 数值与单位用不换行空格；负号统一用 `-`，便于等宽对齐。
- 速率单位：`Mbps`；带宽 `MHz`；RSRP `dBm`；RSRQ/SINR `dB`；不把 `dBm` 加到 SINR/RSRQ。

### 5.3 信号与图表

- **信号表**：dashboard 同款 5 段横向条（ribbon 14×7、甲板 18×9，2px 圆角，gap 3/4px）；激活段按质量着色（ok `--qz-ok` / warn `--qz-warn` / err `--qz-err`），未激活段 `--qz-text-2` 22%；质量文字单独用状态色；不再使用纯黑竖条。
- **运营商标识**：PLMN → 中国移动/中国联通/中国电信，使用 dashboard 同款 trimmed SVG（甲板 20px、状态条 16px）；无匹配 PLMN 时只显示名称。商标归各运营商，资源与许可说明见 `frontend-shared/operators/README.md`。
- **质量档位**（参考，页面注明）：
  - RSRP：≥-80 优秀；-80~-90 良好；-90~-100 一般；-100~-110 较弱；<-110 差。
  - SINR：≥20 优秀；13~20 良好；0~13 一般；<0 差。
  - RSRQ：≥-10 优秀；-10~-15 良好；-15~-20 一般；<-20 差。
- **Sparkline**：固定 **60 槽 = 近 10 分钟（10s/点）**；按实际点数**右对齐**（1 点只画端点、2 点只画右侧一小段，左侧留空），**不把稀疏点拉满整宽**；点数 <60 时标签显示“采集中 n/60”，避免出现一条横贯全图的“长尾”。1.8px `--qz-accent-text` 折线 + **8% 面积填充**；EMA(0.3) + Catmull-Rom 平滑（无尖角）；端点用 **HTML 6px 圆点**（SVG `<circle>` 在 `preserveAspectRatio=none` 下会变成椭圆/大头）；Y 轴 max/mid/min 在独立 HTML 列，X 轴「10 分钟前 / 现在」；底部 1px 基线；无网格。
- **KPI 条**：4px 高、`--qz-bg-well` 底、`--qz-accent` 填充；只用于有明确分母的指标（流量下行占比、CQI 的 5 格档位），不伪造套餐配额。

### 5.4 布局与响应式

| 宽度 | 布局 |
|---|---|
| ≥1200 | 主题侧栏 232px；内容 12 列；KPI 4 列；概览/信号甲板左区 1.1fr + 右区 .9fr（曲线高 160px）；概览卡 6/3/3；信号主图 8/4 |
| 840–1199 | 侧栏 218px；KPI 2×2；甲板两区上下堆叠（曲线高 140px）；概览卡 6/6；信号主图全宽 |
| 600–839 | 侧栏抽屉；KPI 2×2；卡片单列；分段页签可横向滚动 |
| <600 | 单列；页头动作换行；状态条两行；KPI 2×2；甲板两区堆叠（曲线高 120px，微指标 2×2）；表格卡片化；SMS 列表/对话切换；操作条 sticky bottom；主操作 ≥40px，表格行内 ≥34px |

- 内容最大宽度不设上限，与主题一致（`#maincontent` 全宽）。
- 卡片间距 12/18px；页面左右 padding 24px（移动 16px）。
- 所有可点击目标桌面 ≥32px，移动 ≥44px。

### 5.5 动效与双模

- 过渡只挂 color/background-color/border-color/opacity，160ms；不用 transform（侧栏抽屉除外）。
- 骨架屏静态灰块，不做 shimmer；`prefers-reduced-motion` 全关。
- 暗色不是简单反相：使用主题暗色 token；正文/状态对比按暗色值单独校。
- 状态不只靠颜色：每个状态点旁边都有文字；图表不只靠颜色区分系列（本设计只用单系列）。

---

## 6. 组件与交互

### 6.1 组件清单

| 组件 | 结构 | 用途 | 状态 |
|---|---|---|---|
| `StatusRibbon` | 运营商 logo + 名称 + RAT + 状态点 + 5 段信号表 + band + 速率 + 时间 | 全局状态 | ok/warn/err/stale |
| `ModemSwitcher` | 按钮 + 弹出列表（状态点/别名/型号/信号） | 多模组切换 | 1 个时只显示标签 |
| `StatusDeck` | 运营商 logo 块 + 大 RSRP + 5 段信号表 + SINR/RSRQ + 速率 + chips + 操作 | 概览首屏 | connected/searching/no-sim |
| `KpiTile` | 标签 + 大值 + 单位 + meta + 可选条 | KPI 条 | normal/warn |
| `SignalBars` | 5 段横向表（tone 着色）+ 质量文字 | 信号摘要 | 0–5 段 |
| `Sparkline` | SVG 折线 + 端点 + min/max | 趋势 | data/empty/stale |
| `DataTable` | 表头 + 行 + 数值右对齐；<600 卡片化 | 服务小区/邻区/模组 | loading/empty/error |
| `FormRow` | 标签 + 控件 + 帮助/错误 | 连接/系统表单 | normal/error/disabled |
| `Switch` | 36×20 轨道 + 16 thumb | 布尔项 | on/off/disabled |
| `Segmented` | well + 3px padding + 浮起 active | 一级导航/偏好 | active/disabled |
| `AnchorChips` | 单行锚点 chip | 长页内跳转 | active |
| `ConfirmDialog` | 标题 + 影响说明 + 取消/危险按钮 + 可选输入 | 高危动作 | idle/confirm/typed |
| `Toast` | 左侧 2px 状态条 + 文案 | 操作结果 | ok/err/info |
| `EmptyState` | 线性图标 + 标题 + 说明 + 动作 | 空态 | — |
| `ErrorChip` | 状态点 + 文案 + 重试 | 卡片级错误 | err/warn |
| `Skeleton` | 静态灰块 | 首屏加载 | 400ms |

### 6.2 高危操作

| 操作 | 默认路径 | 确认方式 | 影响说明 |
|---|---|---|---|
| 重新拨号 | 概览/连接 | 普通确认（可关闭） | 连接会短暂中断 |
| 断开 | 更多菜单 | 普通确认 | 当前连接断开，自动拨号仍可能重连 |
| 锁频 | 信号/锁定 | 勾选“我了解可能无法注册” + 应用 | 模组重新搜网；恢复方式：解除锁定 |
| 锁小区 | 信号/邻区/锁定 | 同上 | 可能无服务；恢复方式：解除锁定/重启 |
| 切换 SIM 槽 | SIM | 普通确认，按钮写“切换并重拨” | 当前连接中断 |
| 修改 IMEI | 系统/工具 | 输入当前 IMEI 后四位 | 合规风险；错误值可能使模组异常 |
| 软重启 | 系统/工具 | 普通确认 | 断网 30–60 秒 |
| 硬重启 | 系统/工具 | 输入 `REBOOT` | 断网 1–2 分钟；GPIO 依赖设备支持 |
| 清空日志/统计 | 系统 | 普通确认 | 数据不可恢复 |
| 移除模组 | 系统/管理 | 普通确认 + 显示别名/路径 | 配置节删除；需重新扫描 |

### 6.3 轮询与数据新鲜度

- 活跃页签：5s 轮询；概览 10s；系统/日志 10s；页面隐藏（`document.visibilityState`）暂停，回到前台立即刷新。
- 首次加载：骨架 400ms；超过 1s 显示“正在读取模组…”；超过 10s 显示错误 + 重试。
- 新鲜度：`0–10s` 正常；`11–30s` 文案变 `--qz-text-2`；`>30s` warn + “数据可能已过期”；`>60s` err + “连接已断开，点此重试”。
- 所有写操作：按钮进入 pending（禁用 + “正在应用…”），成功后刷新相关数据；失败保留输入并就地显示错误。
- 不做乐观更新；不做自动重试风暴（最多 2 次，退避 2s/5s）。

### 6.4 加载 / 空 / 错误态

- **加载**：静态骨架，不用 spinner 覆盖整页；单卡片可用一个小 spinner（主题 `.spinning`）。
- **空**：说明原因 + 下一步；区分“首次使用”“无结果”“已完成但无数据”。
- **错误**：卡片级 `ErrorChip` + 重试；全局错误只在适配 API 不可用/会话失效时出现。
- **字段错误**：就地显示，红色文字 + `aria-invalid`，保留输入。
- **扫描/重拨**：显示进度或状态文案，允许离开页面；回来后继续轮询。

### 6.5 无障碍

- 语义：`<main>`、`<nav aria-label>`、`role=tablist/tab/tabpanel`、`role=dialog aria-modal`。
- 键盘：Tab 顺序自然；焦点环 3px；Esc 关闭模态；模态焦点陷阱与返回。
- 状态：`aria-live=polite` 用于时间戳/Toast；`aria-live=assertive` 只用于错误。
- 图形：Sparkline 提供 `aria-label` 文本摘要（“近 10 分钟 RSRP 从 -88 到 -83 dBm”）；5 格有 `aria-label`（“信号 4/5，良好”）。
- 对比：正文 ≥4.5:1；禁用/装饰 ≥3:1；不把 `--qz-text-3` 用于可读文本。
- 触控：移动 44px；表格行内操作 32px 但有足够间距。
- 动效：`prefers-reduced-motion` 移除过渡。

---

## 7. 数据与适配 API

### 7.1 为什么需要适配层

qmodem 的 ubus 面是“厂商脚本直出”的形态：字段名、单位、成功/失败结构随厂商和型号变化；前端直接散调 56 个方法会把厂商差异带进 UI，并且每次新增页面都要重新授权 ACL。新增 `quartz-modem-api` 适配 API 的目的：

1. 稳定契约：前端只认一套字段和错误模型；
2. 归一化：Fibocom 带宽（MHz）、Quectel 流量方向、`get_mode` 对象、缺失 RSRP 等；
3. 校验与安全：section/端口白名单、配置 schema、危险动作集中；
4. 复用：App/Dashboard 以后可以走同一契约；
5. 可替换：将来若替换 qmodem 后端，前端不动。

### 7.2 包与进程模型

- 包：`QuartzWrt-Packages/utils/quartz-modem-api/`
- 形态：Go 编写的 **rpcd exec 插件**（与 `quartz-app-api` 同族），安装到 `/usr/libexec/rpcd/quartz-modem-api`；无独立常驻进程，由 rpcd 按请求拉起。
- ubus 对象：`quartz-modem-api`（rpcd 以二进制文件名注册）。
- 依赖：`+ubus +uci +qmodem +qmodem-smsd`（运行期）；Go 标准库 + 项目内 JSON 工具，不引 jq。
- 缓存：qmodem 自身 10s 缓存直接用；适配层不维护常驻内存；曲线优先从 `/var/run/quartz/status.json` 的 `cellular` 快照取种子，前端再补实时点。
- 失败：单方法失败返回局部 `errors[]`，不拖垮整页；适配层不可用时前端显示安装/启动指引。

### 7.3 方法表（M2/M3 已落地 + 后续）

| 方法 | 参数 | 返回 | 映射/说明 |
|---|---|---|---|
| `info` | — | `{api_version, qmodem_version, modems[]}` | `uci qmodem`；summary 含 `model`（UCI `name`） |
| `snapshot` | `{modem}` | 规范化完整状态 | `base_info/network_info/cell_info/sim_info/dial_status/get_stats/get_current_band` |
| `signal` | `{modem}` | `{metrics, series, serving_cells}` | `cell_info/get_current_band`；邻区走显式 `neighbor_get` |
| `neighbor_get` | `{modem}` | `{vendor, supported, neighbors[], lock, boot_hook, errors[]}` | `base_info` + `get_neighborcell`；邻近扫描为显式长耗时操作 |
| `cell_lock_set` | `{modem, rat, pci, arfcn, band, scs, boot_hook}` | `{rat, pci, arfcn, band, scs_khz, boot_hook, reboot_required?, raw}` | `set_neighborcell`；ARFCN 必填，PCI 可空（仅锁频点）；SCS 接受 kHz 或索引；Fibocom 返回 `reboot_required` |
| `cell_unlock` | `{modem}` | `{unlocked, boot_hook, reboot_required?, raw}` | `set_neighborcell` 空 PCI/ARFCN + 清 `lockcell_boot_hook`；Fibocom 返回 `reboot_required` |
| `config_get` | `{modem}` | `{dial, network_prefer, prefer_options, errors[]}` | `uci show qmodem` + `get_network_prefer`；密码/PIN 只回 `*_set` |
| `config_set` | `{modem, config}` | `{changed[], needs_redial}` | schema 白名单 + 单次 `uci batch`（flock）；不自动断网 |
| `dial` | `{modem, action}` | qmodem 原始 result | `modem_dial` / `modem_hang` / `modem_redial` |
| `network_set` | `{modem, prefer[]}` | `{prefer[]}` | `set_network_prefer`（3G/4G/5G 子集） |
| `lockband_get` | `{modem}` | `{classes[{name, available[], locked[], unrestricted}]}` | `get_lockband` 嵌套/扁平两种形态归一 |
| `lockband_set` | `{modem, class, bands[]}` | `{class, bands[]}` | `set_lockband`；空数组=解限（UI 默认全选） |
| `at.send` | `{modem, port, command, timeout}` | `{ok, output, error?}` | `qmodem.send_at`；端口白名单（M4） |
| `log.dial` | `{modem, lines}` | `{lines[], updated_at}` | `get_dial_log`（M4） |
| `sms_list` | `{modem, limit, offset}` | `{mode, messages[], total}` | `qmodem.sms list`；消息字段归一，前端分组会话 |
| `sms_sync` | `{modem}` | qmodem 原始 result | `qmodem.sms sync`（database_poll 时拉 SIM 到 DB） |
| `sms_send` | `{modem, recipient, content, conversation_contact}` | qmodem 原始 result | 号码/内容校验；不猜测国家码；UI 二次确认 |
| `sms_delete` | `{modem, ids[]}` | `{deleted, errors[]}` | 用 DB id，不用列表索引 |
| `sms_mark_read` | `{modem, ids[]}` | `{marked, errors[]}` | `mark_read` |
| `sms_storage_get` | `{modem}` | `{configured, mem1/2/3, slots}` | `storage_get` + `AT+CPMS` 解析 |
| `sms_config_get` | `{modem}` | `{mode, use_ubus, auto_delete, forwarding, poll_interval}` | `config_get` |
| `sms_modems` | — | `{modems[]}` | `modem_list` |
| `diag_get` | `{modem}` | `{imei_masked, reboot_caps, disabled_features[], dns}` | `get_imei`（服务端掩码）+ `get_reboot_caps/get_disabled_features/get_dns` |
| `dial_log` | `{modem, lines}` | `{lines[], total}` | `get_dial_log`，默认最后 100 行 |
| `dial_log_clear` | `{modem}` | qmodem result | `clear_dial_log`；不影响连接 |
| `at_cfg` | `{modem}` | `{ports[], valid_ports[], using_port, commands[]}` | `get_at_cfg`；预置命令作为建议，UI 可输入任意 AT |
| `at_send` | `{modem, port, command}` | `{status, command, output}` | `send_at`；端口白名单 + 高危确认；允许写入 AT |
| `reboot` | `{modem, method}` | qmodem result | `do_reboot`；soft/hard 能力门控；UI 二次确认/硬重启输入 `REBOOT` |
| `imei_set` | `{modem, imei, confirm}` | `{imei_masked, reboot_required}` | `set_imei`；15 位数字 + 当前 IMEI 末 4 位确认 |
| `network_restart` | `{modem}` | `{restarted, running}` | 重启 qmodem_init/qmodem_network，等 wwan 默认路由 |
| `sim_slots` | `{modem}` | `{supported, slots[], current}` | `get_sim_switch_capabilities/get_sim_slot`；0-based |
| `sim_set_slot` | `{modem, slot}` | `{slot, previous, redial}` | `set_sim_slot`；切换后 qmodem 自动重拨 |
| `modems_available` | — | `{devices[]}` | `get_available_devices` |
| `modems_scan` | `{type}` | `{code, message, output?}` | `scan_all/usb/pcie`；异步扫描，可能新增/移除实例 |
| `modem_remove` | `{modem}` | `{removed, updated}` | `remove_modem`；删除 UCI 并停实例 |
| `sms.forward_get/set` | `{...}` | `{instances[]}` | `uci sms_forwarder`（M3 后续） |
| `modems.scan` | `{type}` | `{devices[]}` | `scan_usb/scan_pcie/scan_all`（M4） |
| `modems.add/remove` | `{...}` | `{ok}` | `get_available_devices/remove_modem`（M4） |
| `settings.get/set` | `{...}` | `{ok, config}` | `uci qmodem main` + modem-slot（M4） |

> rpcd exec 方法名统一用下划线（`config_get`、`lockband_set`），避免点号在 JSON-RPC/LuCI 方法映射中的兼容风险；ACL 按方法逐条列。

### 7.4 归一化规则

- **带宽**：Fibocom NR `100` 即 100MHz，只做 `0→5` 映射；LTE 仍按 RB 换算。统一输出 `dl_bandwidth_mhz` / `ul_bandwidth_mhz` 数字。
- **流量方向**：Quectel 的 rx/tx 按宿主视角交换；统一 `traffic.rx_bytes` 为宿主下行。
- **`get_mode`**：可能是对象，统一取模式字符串。
- **缺失字段**：用 `null` + `errors[]` 说明，不伪造 0；前端显示 `—`。
- **速率**：qmodem 的 `"18.2 MB/s"` / `"1.0 mbps"` 统一解析为**字节/秒**，字段名沿用 `rx_bps/tx_bps`（历史命名）；前端乘 8 显示 bit/s（Kbps/Mbps），`UiB/s` 与 `Mbps` 不混。
- **信号质量**：适配层给 `quality_pct` 与 `quality_key`（excellent/good/fair/weak/poor），同时保留原始值；前端不重复算阈值。
- **IMEI/IMSI/ICCID**：适配层原样返回，前端默认掩码；不做日志打印。
- **成功/失败**：qmodem 的 `{status:"success"}`、裸对象、`{"error":"..."}` 三种形态统一成 `{ok, data, errors[]}`。

### 7.5 配置写入安全

- `config_set` 只接受 schema 白名单键；未知键由 `json.Unmarshal` 丢弃，非法值明确拒绝。
- 校验后把 `set/delete/add_list/commit` 合成一次 `uci batch`，外层 `flock /var/lock/qmodem-config.lock`；错误信息不包含密码/PIN。
- 不自动重启网络：返回 `needs_redial`，前端保存后提示用户点「重新拨号」，避免远程管理时无条件断网。
- 密码/PIN 只写不读：`config_get` 只返回 `password_set` / `pin_set`，前端留空=不修改，勾选清除才写空值。
- `lockband_set` / `network_set` 先做类别/频段/网络类型白名单与数值校验，再调 qmodem；UI 二次确认。
- 失败保留旧配置；错误码：`bad_request`（缺参）、`invalid`（校验失败）、`upstream`（uci/qmodem 失败）、`not_found`（section 不存在）。

### 7.6 ACL

`/usr/share/rpcd/acl.d/luci-app-quartzmodem.json`：
- read：`quartz-modem-api` 的 `info/snapshot/signal/neighbor_get/config_get/lockband_get/sms_list/sms_storage_get/sms_config_get/sms_modems/diag_get/dial_log/at_cfg/sim_slots/modems_available`；
- write：`config_set/dial/network_set/lockband_set/cell_lock_set/cell_unlock/sms_sync/sms_send/sms_delete/sms_mark_read/dial_log_clear/at_send/reboot/imei_set/network_restart/sim_set_slot/modems_scan/modem_remove`；
- 不直接给前端 `qmodem`/`qmodem.sms` 通配授权；AT/IMEI 等后续写方法仍只在适配层白名单里出现。
- 文件读（如 `/var/run/quartz/status.json`）由适配层内部完成，前端不需要 file ACL；如果前端要直接读快照，再按 dashboard 先例同时授权 `/var/run` 与 `/tmp/run` 两个路径。

### 7.7 与现有数据面的关系

- `quartz-daemon` 继续服务 Dashboard/App；`quartz-modem-api` 不替代它，只在前端需要曲线种子时读它的快照文件（可选，缺失则空曲线）。
- `quartz-app-api` 的 `qmodem.*` 转发条目保持不变；未来可把 App 也迁到 `quartz-modem-api`，但不在本设计范围。
- 不在 LuCI 前端直接调用 `quartz-app-api`（JWT 模型不适合浏览器会话）。

---

## 8. 包结构与工程

### 8.1 目录

```
QuartzWrt-Packages/
  luci/applications/luci-app-quartzmodem/
    Makefile
    docs/DESIGN.md                 # 本文
    dev/mockups/                   # 可交互原型（本轮，单文件、file:// 可开）
      index.html
      README.md
      shoot.py                     # Playwright 截图矩阵
      design-system/quartz.md      # 供 design skill 的 token 校验
      shots/
    frontend/                      # Vue 3 + Vite 源码
      src/{App.vue,views,components,api,styles}
      package.json
      vite.config.js
    po/zh_Hans/quartzmodem.po
    root/
      usr/share/luci/menu.d/luci-app-quartzmodem.json
      usr/share/rpcd/acl.d/luci-app-quartzmodem.json
      www/luci-static/resources/view/quartzmodem/app.js     # 挂载 + RPC host
      www/luci-static/resources/quartzmodem/{app.js,app.css} # 构建产物
  utils/quartz-modem-api/
    Makefile
    src/...
    docs/DESIGN.md
```

> M0 只创建了 `docs/` 与 `dev/mockups/`；M1 已落地 `Makefile`、`frontend/`、`po/`、`root/` 与 `utils/quartz-modem-api/`；M2 已落地连接/拨号/网络偏好/频段锁定写入面；M3 已落地短信/SIM 存储；M4–M5 在其上增量实现系统工具与预装迁移。

### 8.2 前端栈

- Vue 3 + Vite，产物提交到 `root/www/`（绕开 `htdocs/` 的 csstidy；主题已有先例）。
- 原生 CSS + `--qz-*` token；不引 Tailwind/UI 库/图表库；图标用内联 SVG（1.5px 线）。
- `view/quartzmodem/app.js` 只做：加载 i18n、声明 RPC、挂载 Vue、传 host 适配器、处理 hash 路由、清理轮询。
- Vue 不直接依赖 LuCI 全局；host 接口：`rpc(method, args)`、`t(key)`、`notify()`、`openModal()`、`navigate()`。
- 图表：手写 SVG sparkline；复用 Dashboard 的 EMA/降采样/圆滑插值思路，但不共享代码（避免跨包耦合）。
- 构建预算：首屏 JS ≤150KB gzip、CSS ≤30KB gzip；超出则拆页懒加载。

### 8.3 菜单、i18n、缓存

- 菜单：`admin/modem` 父节点（order 25）+ `admin/modem/qmodem`（order 10，标题「5G 模组」）；替代 qmodem-next 的同路径，安装互斥。
- 构建菜单：`LUCI_CATEGORY:=QuartzWrt`、`LUCI_SUBMENU_FORCED:=2. Advanced`（与 qmodem 一致；运行期侧栏仍是 `admin/modem`）。
- `LUCI_BASENAME:=quartzmodem`，`po/zh_Hans/quartzmodem.po`，避免与 `luci-i18n-qmodem-next` 撞名。
- `CONFLICTS:=luci-app-qmodem-next`、`PROVIDES:=qmodem-luci-ui`；qmodem core 不动。
- 缓存破坏：`?v=<build-hash>` 或版本化文件名；主题 `menu-quartz-v27.js` 的先例说明 LuCI 的 `?v=` 只带核心版本，必须自己带版本。
- 依赖：`+luci-base +qmodem +qmodem-smsd +sms-forwarder-next +quartz-modem-api`。

### 8.4 预装与迁移

- qmodem-next 目前在四个设备层 `preinstall.config` 中 `=y`；新包落地后改为 `luci-app-quartzmodem=y` + `quartz-modem-api=y`。
- `config/common.config` 的 `luci-app-qmodem-next=m` 改为 `luci-app-quartzmodem=m`；`config/feed-only.list` 同步。
- qmodem-next 仍留在 thirdparty feed 作为回退；新包 `CONFLICTS` 保证二者不同装。
- 迁移顺序：先发 feed（两个包都可装）→ 设备层切预装 → 下一版镜像替换；不强制用户立即切换。
- 菜单路径保持 `admin/modem/qmodem`，旧书签仍可用；若旧包被移除，新包接管。
- 升级保留：SMS 数据库 `/etc/qmodem/sms.sqlite3` 与现有 keep.d 不变；新包不新增用户数据目录。

---

## 9. 分期与验收

| 阶段 | 交付 | 验收 |
|---|---|---|
| M0（本轮） | 本文 + `dev/mockups` 可交互原型 + 截图 | 6 页可点、双模、桌面/移动；0 横向溢出；决策表齐全 |
| M1 | `quartz-modem-api` 骨架（info/snapshot/signal）+ 全局壳 + 概览只读 + 移动端 | VM/真机读到真实模组；骨架/空态/过期态；Playwright 概览双模 |
| M2 | 连接配置/拨号 + 信号页 + 频段锁定 | M2 已实现连接/拨号/网络偏好/频段锁定与危险确认；小区锁定因厂商参数差异延后；NL68K 写入面未实测 |
| M3 | SIM + 短信（会话/写信/存储/转发） | 短信只读/写信/发送确认/存储与 SIM 页已实现；转发与槽位切换后续；真实发送未验证 |
| M4 | 系统/工具/日志/模组管理 + 多模组 | M4a 诊断/日志/AT + M4b 重启/IMEI + M4c SIM 槽位/模组管理已实现；多模组健康卡后续 |
| M5 | 打磨、全矩阵、feed 构建、预装迁移 | 矩阵/镜像/安装回滚已完成；公开 feed 多架构发布/OTA 待收口 |

**M0 已完成（2026-11-30）**：`dev/mockups/index.html` 单文件原型 + `shots/` 42 张截图（1440×900 / 2560×1440 / 390×844 × 亮/暗 × 6 页 + 关键弹窗）；Playwright 走查 6 页签、模组切换、保存重拨、邻区扫描、锁频/锁小区、卡槽切换、短信收发/写信、AT、IMEI、软/硬重启、6 种演示状态、移动抽屉与 iframe 预览；0 横向溢出、0 console error；`audit.mjs` must-fix 0；`design-lint.mjs` 颜色/字体 0 violation。Echo 项 4 条均保留并登记理由（见 `dev/mockups/README.md`）。

**M1 已实现（2026-11-30/12-01）**：
- 适配层 `utils/quartz-modem-api/`：Go rpcd exec 插件（`info/snapshot/signal`），单测覆盖 Quectel 与 FM150-AE 真实形状；**NL68K 真机只读验证**（FM150-AE / 中国联通 / 5G SA / n78 / RSRP -76 / IPv4 10.x.x.x / SIM 1/2 / USB 5000Mbps）；IPv4 由 netifd `network.interface.8_1` 回退补齐。
- 前端 `luci/applications/luci-app-quartzmodem/`：Vue 3 + Vite 产物（M1 时 36.7KiB gzip / 3.4KiB gzip）、壳层 RPC host、menu/ACL、概览/信号只读页、连接/SIM/系统只读摘要、短信 M3 占位；生产预览 `dev/preview.html` 使用真实主题 token。
- 单包编译通过（H5000M `aarch64_cortex-a53` 树）：`quartz-modem-api-0.2.0-r1.apk`、`luci-app-quartzmodem-0.2.0-r1.apk`、`luci-i18n-quartzmodem-zh-cn-0.2.0.apk`。
- **甲板视觉修订（2026-12-01）**：丢弃三列指标横排 + 窄曲线，改为左右两区（左主结论/右曲线）；曲线固定 60 槽右对齐、8% 面积、EMA+Catmull-Rom、HTML 端点、Y 轴三档；概览/信号同构。证据 `dev/shots/deck-v2-*.png`。
- **信号表/运营商图标（2026-12-01 第二轮）**：纯黑竖条改为 dashboard 同款 5 段横向表（tone 着色）；运营商块按 PLMN 显示中国移动/联通/电信 logo（与 dashboard 同源 SVG）；截图已重截。
- **真机页面验收（2026-12-01）**：NL68K 以临时测试菜单 `admin/modem/quartzmodem-test` + 临时 adapter 二进制验收通过（FM150-AE / 中国联通 / 5G SA / RSRP -75 / 实时速率 / n78 / SIM 1/2 / 流量 / 设备），qmodem-next 未动；验收后临时文件与 adapter 已清理。证据 `dev/shots/real-nl68k/`。
- **模组选择器（2026-12-01）**：`info.modems[]` 增补 `model`（UCI `name`），当前选中模组优先用 snapshot 的精确型号（FM150-AE）；下拉不再显示 UCI section id（8_1）。
- 已知：NL68K 为 `aarch64_generic`，cortex-a53 树产出的 adapter apk 会被 apk 拒绝（Go 二进制本身可运行）；发 NL68K 需在 rockchip/armv8 树构建。新 app 与 qmodem-next 通过 `qmodem-luci-ui` 提供关系互斥，安装前需移除 qmodem-next。

**M2 已实现（2026-12-01）**：
- 适配层新增 `config_get/config_set/dial/network_set/lockband_get/lockband_set`：
  - `config_get` 读 `uci show qmodem`（UCI `name/alias/enable_dial/use_ubus/force_set_apn/apn/pdp_*/auth/username/dns_list/metric`）+ `get_network_prefer`；密码/PIN 只回 `password_set/pin_set`。
  - `config_set` 白名单校验后单次 `uci batch`（`flock /var/lock/qmodem-config.lock`），只写 UCI 不自动断网，返回 `needs_redial`。
  - `dial` 映射 `modem_dial/modem_hang/modem_redial`；`network_set` 映射 `set_network_prefer`（3G/4G/5G 数组）。
  - `lockband_get` 归一嵌套/扁平 `get_lockband`；`lockband_set` 校验 class/频段后调 `set_lockband`。
  - 单测覆盖 UCI 解析、默认继承、密码只写、DNS/PIN/PDP 校验、网络偏好、频段嵌套/扁平与非法输入；`go test ./...` 绿。
- NL68K **真机只读验证**：把新 adapter 临时复制到 `/tmp` 运行 `config_get/info/lockband_get`，返回真实 `fm150-ae`、`3G/4G/5G`、UMTS/LTE/NR 频段与当前全选状态；未执行任何写入，测试后删除临时二进制。
- 前端：连接页替换 M1 只读摘要——拨号状态 + 连接/断开/重新拨号（确认弹窗）、接入配置表单（APN/PDP/认证/用户名/密码/PIN/DNS/metric/强制 APN/ubus）、网络偏好复选；信号页新增频段锁定面板（按 UMTS/LTE/NR 分组、全选/应用、二次确认）。
- 交互验证：Playwright 走通保存/网络偏好/重新拨号/频段应用四条弹窗流程，0 console error；1440/390 无横向溢出；证据 `dev/shots/m2-*.png`。
- 尚未做：小区锁定（依赖厂商 `set_neighborcell` 参数差异，放到后续轮次）、SMS/系统写面（M3/M4）、真机写入验证（避免无确认改设备配置）。

**M3 已实现（2026-12-01）**：
- 适配层新增 `sms_list/sms_sync/sms_send/sms_delete/sms_mark_read/sms_storage_get/sms_config_get/sms_modems`：
  - `sms_list` 归一 qmodem.sms 的 `messages/msg/received` 三种形态，消息字段保留 `id/type/sender/recipient/conversation_contact/content/timestamp/is_read/success/complete`；布尔值兼容 `true/"1"/1` 等形态。
  - `sms_storage_get` 解析 `AT+CPMS` 的 mem1/2/3 与 used/total；`sms_config_get` 返回 mode/轮询/forwarding；`sms_modems` 返回可短信模组。
  - `sms_send` 校验号码（不猜测国家码）与内容长度；`sms_delete/mark_read` 用 DB id 批量操作；全部走 `qmodem.sms` ubus，不直接写数据库。
  - 单测覆盖号码规范化（保留无 `+` 的本地号）、内容/ID 校验、CPMS 解析、错误状态；`go test ./...` 绿。
- NL68K **真机只读验证**：临时 adapter 运行 `sms_list`（仅统计条数/字段名，不打印内容/号码）、`sms_storage_get`（SM 0/50）、`sms_config_get`（database_poll/300s）、`sms_modems`；未发送/删除/标已读，测试后删除临时二进制。
- 前端：短信页替换 M3 占位——会话列表 + 对话气泡、未读标记、打开会话标已读、写信弹窗 + 发送二次确认（收件人/内容/计费提示）、同步按钮、存储用量/模式；移动端单栏 + 返回。SIM 页显示短信存储容量/模式，槽位切换仍不开放（避免断网）。
- 交互验证：Playwright 走通会话切换、写信、发送确认、取消返回编辑；0 console error、1440/390 无横向溢出；证据 `dev/shots/m3-*.png`。
- 尚未做：短信转发（Telegram/Webhook）、SIM 槽位切换、长短信分段提示与真实发送验证。

**M4a 已实现（2026-12-01）**：
- 适配层新增 `diag_get/dial_log/dial_log_clear/at_cfg/at_send`：
  - `diag_get` 汇总掩码 IMEI（服务端只保留末 4 位）、软/硬重启能力、禁用功能、运营商 IPv4/IPv6 DNS；单项失败进 `errors[]`。
  - `dial_log` 返回最后 N 行（默认 100，最多 500）；`dial_log_clear` 只删日志不碰连接。
  - `at_cfg` 归一端口/当前端口/预置命令；`at_send` 校验端口白名单与 AT 前缀/长度/控制字符，允许包括 CFUN/CGDCONT/锁频/改 IMEI 在内的写入命令，但要求 UI 强警告 + 二次确认。
  - 单测覆盖 IMEI 掩码、AT 命令校验（放行查询/写入，拒绝非 AT/控制字符/超长）、DNS 归一；`go test ./...` 绿。
- NL68K 真机只读验证：`diag_get` 返回掩码 IMEI + DNS + soft=true/hard=false；`dial_log` 100 行/取 20 行；`at_cfg` 2 个有效端口/7 条预置命令；`at_send AT+CGMM` 返回 `FM150-AE`；查询后 `dial_status` 仍为 running=true。**未清空日志、未执行写入 AT**。
- 前端：系统页替换 M1 摘要——设备信息（含掩码 IMEI）、DNS/禁用功能/重启能力、AT 控制台（端口/任意命令/输出/高危确认）、拨号日志（刷新/复制/清空确认）；重启/IMEI 修改/模组管理留到 M4b。
- 交互验证：Playwright 走通 AT 查询确认与输出、清空日志确认；0 console error、1440/390 无横向溢出；证据 `dev/shots/m4-*.png`。
- 尚未做：软/硬重启、IMEI 修改、模组扫描/添加/移除、短信删除 UI/转发。

**M4b 已实现（2026-12-01）**：
- 适配层新增 `reboot` / `imei_set`：
  - `reboot` 先读 `get_reboot_caps` 做 soft/hard 能力门控，再调 `do_reboot`；不支持的方法直接拒绝。
  - `imei_set` 要求 15 位数字，并校验当前 IMEI 末 4 位确认；返回掩码 IMEI + `reboot_required`，不返回完整 IMEI。
  - 0.2.1 新增 `network_restart`：重启 qmodem_init/qmodem_network 并等待 wwan 默认路由，软重启后 UI 45s 自动恢复。
  - `go test ./...` 绿。
- 前端系统页新增「模组操作」：软/硬重启按钮（按能力禁用）、IMEI 修改表单；硬重启需输入 `REBOOT`，IMEI 修改需输入当前末 4 位，均为红色危险确认。
- NL68K 已实测软重启/IMEI 写入并恢复；软重启响应丢失时需恢复网络服务（0.2.1 起 `network_restart` 自动等待 wwan 默认路由）。
**M4c 已实现（2026-12-01）**：
- 适配层新增 `sim_slots/sim_set_slot/modems_available/modems_scan/modem_remove`：
  - `sim_slots` 归一 `supportSwitch`、0-based slots、当前槽位；`sim_set_slot` 校验槽位后调 `set_sim_slot`（qmodem 自行重拨）。
  - `modems_available` 归一 `get_available_devices` 的对象/数组形态；`modems_scan` 调 `scan_all/usb/pcie` 并检查 code；`modem_remove` 调 `remove_modem`。
  - 单测覆盖 SIM cap/slot 解析、设备列表解析、非法扫描类型；`go test ./...` 绿。
- 前端：SIM 页增加槽位切换卡（当前槽位、切换按钮、断网警告、二次确认）；系统页增加模组管理卡（扫描 USB/PCIe/全量、可用设备列表、移除当前模组需输入型号确认）。
- **真机测试（NL68K，WAN 口在线）**：
  - SIM `0→1→0` 实测成功；恢复后 `dial_status` running、`ping -I wwan0`/HTTP 通过。
  - `modems_scan usb/pcie/all` 均 queued；等待后 modem 8_1 仍在、dial running、wwan 可达。
  - `modem_remove` 实测成功删除 8_1；恢复 qmodem/network 配置并重启 `qmodem_init`/`qmodem_network` 后 modem/dial/wwan 全部恢复。
  - `config_set` 实测 APN/DNS/metric 写入与清除；修复单条 `dns_list` 被解析为标量的问题。
  - `dial` hang/dial/redial、`dial_log_clear`、软重启、IMEI 测试值写入并恢复原值均实测；软重启会丢失 qmodem ubus 响应，需重新 redial。
  - `network_set` 修复数组被 shell 拆分导致静默回落全模；单 5G/全模可用，**4G+5G 在 FM150 上仍返回 AT+GTACT ERROR（qmodem 上游限制）**。
  - `lockband_set` 实测 FM150 返回 AT+GTACT ERROR；适配层现在明确报错，不再误报成功。
  - `sms_sync/send/mark_read/delete` 实测（10010 测试短信）；修复空 `conversation_contact` 导致 qmodem.sms send 失败。
  - 临时测试菜单 + adapter 在真实 LuCI 壳内加载概览/SIM/系统；验收后临时文件/菜单/ACL 已清理；备份在 `/root/qz-wp18-backup/`。
- 尚未做：多模组健康卡、短信转发、M5 正式 feed 多架构构建/发布。
- **安装/回滚（2026-12-01）**：quartz feed pin `9963ed3` 编译 0.2.0 通过；NL68K 移除 qmodem-next 后安装新包，页面/网络正常；恢复 qmodem-next 文件备份验证回滚，再装回 0.2.0。适配层正式 NL68K apk 仍需 rockchip/armv8 树构建。
- **测试镜像（2026-12-01）**：`test-wp18-20261201`（rockchip/armv8）已刷 NL68K；6 页签/配置/网络偏好/SIM 切换/SMS/扫描/只读 AT 通过，manifest 无 qmodem-next。软重启后 qmodem ubus 响应丢失且需 `qmodem_network restart` 恢复 wwan 路由；AT 在模组忙时可能瞬时失败。

**0.2.2 已实现（2026-12-07）：邻区扫描 + 小区锁定**
- 适配层新增 `neighbor_get/cell_lock_set/cell_unlock`：`get_neighborcell` 归一 NR/LTE/WCDMA/GSM 邻区（dBm/dB、band 数字 + n78/B3 标签、缺失值省略），解析 `lockcell_status`（Fibocom 7 字段 / Quectel NR/LTE 键）与 `lockcell_boot_hook`；`cell_lock_set` 校验 RAT/PCI/ARFCN/Band/SCS，ARFCN 必填、PCI 可空（仅锁频点），`set_neighborcell` 的 AT ERROR/unsupported 明确报错；`cell_unlock` 空 PCI/ARFCN + 清 boot hook。单测覆盖 Fibocom 新旧字段、Quectel、OpenLuAT 不支持、参数校验与 AT 错误。
- 修复 Fibocom `get_neighborcell` 的 GTCCINFO 列偏移（NR 10–14 / LTE 9–14 与 `cell_info` 对齐；此前把带宽当 SINR、把 SINR 当 rxlev、LTE 无 band）；修复已同步 `QuartzWrt-ThirdParty/qmodem`、`QModem` fork 与 Builder NL68K 设备层 overlay。
- 前端信号页新增「邻区测量」卡（显式扫描、进度、本区/同频/异频/异系统、行内填入锁定表单）与「小区锁定」卡（RAT/PCI/ARFCN/Band/SCS/开机自动锁定、当前状态、解除锁定）；锁小区与解除均二次确认；不支持模组整区禁用。
- 验证：`go test ./...` 绿；Playwright 预览 1440/390 扫描→填入→锁定→解除全流程 0 console error/0 溢出；NL68K 真机热装 adapter 0.2.2 + 修复脚本 + bundle，真实 LuCI 扫描返回 FM150-AE n78 -75 dBm / RSRQ -11 / SINR 29 / 本区，填入 161/627264/78 正常。
- 真机写入闭环（2026-12-07）：LTE PCI 锁（1650/162）经适配层应用成功并回读 `lockcell_status=1,0,0,1650,162`；解除后回到 NR n78，wwan 路由与 ping 正常。NR PCI 锁在 FM150 固件 `89602.1000.00.03.07.17` 上返回 OK 但 `+GTCELLLOCK?` 仍为 0、实际不生效；适配层对 Fibocom 增加写入后校验，未生效时回滚并明确报错（不再误报成功）。
- **频段锁定修复（2026-12-07）**：FM150 的 `AT+GTACT` 拒绝混合 UMTS+LTE+NR 的 band 列表（旧脚本返回 `ERROR`）。按手册 §9.1.13 Note 6，`fibocom_gtact_lock_params` 对 FM150 改为只发送所选 RAT 的 band codes（空选择 = `0` 自动）；真机 UI 实测 NR 全选→10/10 未限制、仅 n78→1/10 已限制，无 `modem rejected`，解除/全选走 `AT+GTACT=20,6,3,0`。
- **GTCCINFO 邻区列修复**：手册 §9.1.14 的 service cell 与 neighbor cell 列布局不同（neighbor 无 band/bandwidth）；解析按 `<IsServiceCell>` 分支，避免把邻区 SINR 当 band。
- 修复 Fibocom `lockcell_all` 的 GTCELLLOCK 语法：按 FM150 AT 手册 §9.1.19 使用 `AT+GTCELLLOCK=<mode>,<rat>,<type>,<earfcn>[,<PCI>]`（旧 7 参数 SCS/band 形式被固件拒绝）。
- **V3.6.7 手册对照（2021-04）**：GTCELLLOCK 增加可选 `<scs>/<nrband>`，Note 3 要求写入后重启 UE 使 EFS 生效；GTCCINFO 明确“当前不支持获取 SA 邻区”。真机 FM150-AE `89602.1000.00.03.07.17`：NR 5 参数 OK 但状态始终 0（重启后仍不生效），7 参数 ERROR；仅 LTE 参数化锁与 `AT+GTCELLLOCK=1`（锁上次 LTE 小区）有效。SA 下只显示服务小区与手册注一致。Fibocom 锁定/解除成功后适配层返回 `reboot_required`，UI 提示重启模组。
- 已知：FM150-AE 的 NR 小区锁定被固件忽略（仅 LTE 生效）；SA 网络 `AT+GTCCINFO?` 只上报服务小区（0 个邻区 + 1 个本区），不伪造邻区；`AT+GTCCINFO=?`/`=1` 返回 ERROR，无法触发主动邻区测量。Quectel 锁小区状态依赖上游 QNWLOCK 解析，未在本轮硬件复验。

**FM350-GL（MediaTek）适配（2026-12-09，0.2.2 同轮）**
- 真机：H29K（RK3528）+ Fibocom FM350-GL `81600.0000.00.29.24.02`，中国联通 5G SA n78，RNDIS。
- qmodem fork：`fibocom_hex_to_dec` 纯数字改十进制（修复 ARFCN 620640→6424128、PCI 900→2304）；MTK `ss_sinr` 直读 dB；`<bandwidth>` 0.2MHz÷5；NR band 空时按 ARFCN 回退（Go/shell 同表）；`AT+EMMCHLCK` 锁/查/解（NR `1,11,0/1,<arfcn>[,<pci>],3`、LTE `1,7,...`）；`AT+GTACT=14,6,3,<list>`。
- 适配层：`modemPlatform()`；MTK 隐藏 UMTS 类与 3G 偏好（写面拒绝）；`BandFromNRARFCN()` 用于服务/邻区/锁定表单；FM350 解锁 `reboot_required=false`；`sim.plmn` 由 IMSI 推导（SIM 归属网络），`OperatorName()` 解码 FM350 的 UTF-16BE hex 运营商名。
- 前端：FM350 空 APN 警示（`+CME ERROR 5848`）；**APN 推荐**按 SIM 归属运营商给出候选/默认值（移动 cmnet、联通 3gnet、电信 ctnet、广电 cbnet），FM350 空 APN 自动预填并提示，其他模组只显示推荐/填入按钮；不使用服务小区 MCC/MNC（共享 RAN 下可能不同）。小区锁定 Band 可留空（ARFCN 推导）；FM350 锁定说明（EMMCHLCK，重启生效）。
- 真机验收：snapshot/signal、UI 邻区扫描 9 个、NR PCI+仅 ARFCN 锁定/解除、LTE 1650/162 锁定/解除、n78 频段锁定/解除、`network_set 5G`、`config_set apn=3gnet`、SMS 列表/存储、重新拨号恢复 eth1 IP；1440/390 六页签 0 横向溢出。

**每阶段共同验收**
- Playwright：0 console error、0 横向溢出、焦点可见、所有交互可达。
- 视觉：亮/暗、1440/2560/390；卡片/表格/表单/空态/错误态。
- 真机：至少 NL68K（FM150-AE）与一台 4G 模组；不支持的模组显示能力门控。
- 性能：首屏 ≤2s（本地）、轮询不叠加、页面隐藏暂停。
- 安全：ACL 最小化；AT/IMEI/锁频写方法不在只读角色；日志不含 IMEI/ICCID 明文。

---

## 10. 决策记录

| # | 事项 | 状态 | 结论 |
|---|---|---|---|
| D1 | 后端边界 | ✅ 用户确认（2026-11-30） | 前端 + 独立适配 API；qmodem core 保留 |
| D2 | 信息架构 | ✅ 用户确认（2026-11-30） | 6 段式：概览/连接/信号/SIM/短信/系统 |
| D3 | 首屏布局 | ✅ 用户确认（2026-11-30） | 状态甲板 |
| D4 | 草稿交付 | ✅ 用户确认（2026-11-30） | 文档 + 可交互 HTML 原型 |
| D5 | 适配 API 形态 | ✅ 已确认 + M1 落地 | Go rpcd exec 插件 `quartz-modem-api`，ubus `quartz-modem-api`；不做常驻 daemon |
| D6 | 前端栈 | ✅ 已确认 + M1 落地 | Vue 3 + Vite + 原生 CSS token；不引 UI/图表库 |
| D7 | 路由与菜单 | ✅ 已确认 + M1 落地 | `admin/modem/qmodem`，标题「5G 模组」，构建菜单 `2. Advanced` |
| D8 | 预装迁移 | ✅ 已落地（Builder 57b77d2/600c722） | 只改设备层/构建配置；qmodem core 不动；qmodem-next 留 feed 回退 |
| D9 | 高危操作 | ✅ 已落地并真机验证（硬重启受能力门控） | 锁频/锁小区/切 SIM 强确认；IMEI 输后四位；硬重启输 `REBOOT` |
| D10 | 信号档位 | ✅ 已确认 + M1 落地 | 参考 Teltonika；页面注明“参考值，原始值优先” |
| D11 | 曲线数据 | ✅ 已确认 + M1 落地 | daemon 快照种子 + 前端实时点；不新增常驻采集 |
| D12 | 主题门控 | ✅ 已确认，待 M5 | 不做门控；token 回退保证非 Quartz 主题可用 |

---

## 11. 风险与开放问题

1. **qmodem 厂商差异**：12 个 vendor 脚本、字段形态不一；适配层需要 fixture 测试（Quectel/Fibocom/Foxconn/通用桩），否则 UI 会在某型号上出现空字段。
2. **锁频/锁小区的恢复**：qmodem 提供 `set_lockband`/`set_neighborcell`，但没有统一回滚；已落地“强确认 + 显示当前锁定 + 解锁入口 + 可选开机自动锁定”，不做 60s 自动回滚（无统一回滚接口）。解除锁定会同时清 `lockcell_boot_hook`。FM150 固件当前只实际执行 LTE 小区锁定；NR 参数化锁返回 OK 但状态始终 0（重启后也不生效），7 参数（V3.6.7 的 scs/nrband）直接 ERROR；适配层写入后校验并回滚报错。SA 邻区不受支持（V3.6.7 手册注）。频段锁定（GTACT）已按手册改为单 RAT band 列表，NR n78 可用；混合 RAT 列表仍会被固件拒绝。
3. **多模组**：`qmodem` 最多 4 个模组；健康卡/切换/轮询需要避免同时打满 AT；适配层应串行化读。
4. **短信删除语义**：现有 qmodem-next 在 database 模式用列表索引当 DB id；新实现必须用 `id`，并在适配层测试。
5. **SIM PIN/PUK**：v1 只做拨号用 PIN；若用户需要 PIN 管理，需要 qmodem 后端新增方法，另立 WP。
6. **配置写入的锁**：`uci` 与 qmodem 的 `modem_util.sh` 都可能写 `/etc/config/qmodem`；适配层必须用同一把锁（`/var/lock/qmodem-config.lock`）避免竞争。
7. **主题依赖**：非 Quartz 主题下 token 回退只能保证“能用”；是否需要在 Vantage/Aurora 下也好看，取决于用户是否切换主题。
8. **i18n 维护**：Vue 模板字符串需要手动维护 po；是否引入提取脚本，M1 再定。
9. **AT 控制台安全**：自由 AT 是强大工具也是风险；当前策略是端口白名单 + 写操作强警告 + 二次确认，不拒绝写入 AT（用户明确要求保留完整能力）；不做命令黑名单，避免误伤厂商私有命令。
10. **数据新鲜度与性能**：5s 轮询 + 60 点曲线对低端模组是否过重；必要时把活跃页轮询调到 10s。

**开放问题（需要用户/真机确认）**
- 是否接受 `quartz-modem-api` 作为新包（增加一个 Go 构建产物）？
- 是否要求 v1 就支持多模组健康卡，还是先单模组？
- 非 Quartz 主题（Vantage/Aurora）是否需要专门适配？
- 短信是否作为 v1 必做，还是 M3 可延后？

---

## 12. 变更记录

- **v0.10（2026-12-07）** 0.2.2：邻区扫描 + 小区锁定（`neighbor_get/cell_lock_set/cell_unlock`）；Fibocom GTCCINFO 列偏移与 GTCELLLOCK 语法修复；**FM150 频段锁定 GTACT 单 RAT 修复（NR n78 实测）**；信号页邻区表 + 小区锁定卡 + 开机自动锁定；NL68K 真机只读扫描/表单回填 + LTE 锁定→解除写入闭环验收，NR 锁在 FM150 固件不生效时明确报错并回滚。
- **v0.9（2026-12-05）** 抽 `frontend-shared/`（WP-3/WP-18 共享 operators/curve/format）+ 0.2.1；新增 `network_restart`（qmodem_init + qmodem_network，等待 wwan 默认路由），系统页软重启 45s 自动恢复/手动按钮；NL68K 实测自动恢复后 wwan 路由与 ping 正常。
- **v0.8（2026-12-01）** M4c：SIM 槽位切换（0→1→0 真机实测并恢复网络）+ 模组扫描/可用设备/移除；系统页模组管理卡；未执行移除当前唯一模组。
- **v0.7.1（2026-12-01）** 短信单条/整会话删除（DB id 批量 + 确认）+ 生产矩阵 30 张（1440/390 亮/暗 + 2560，0 溢出/0 error）。
- **v0.7（2026-12-01）** M4b：`reboot`（soft/hard 能力门控）+ `imei_set`（15 位 + 当前末 4 位确认）；系统页模组操作卡，硬重启输入 `REBOOT`、IMEI 改红色确认。
- **v0.6（2026-12-01）** M4a：`diag_get/dial_log/dial_log_clear/at_cfg/at_send` + AT 校验/IMEI 掩码/单测；系统页设备信息/DNS/能力/拨号日志/AT 控制台（允许写入、强警告+确认）；NL68K 只读验证 AT+CGMM。
- **v0.5（2026-12-01）** M3：短信 `sms_list/sync/send/delete/mark_read/storage_get/config_get/modems` + 单测；短信会话/对话/写信/未读/发送确认；SIM 页短信存储；NL68K 只读验证短信方法。
- **v0.4（2026-12-01）** M2：适配层 `config_get/config_set/dial/network_set/lockband_get/lockband_set` + 校验/单测；连接页拨号/接入配置/网络偏好；信号页频段锁定；模组选择器显示实际型号；NL68K 只读验证新方法。
- **v0.3.1（2026-12-01）** 信号摘要改为 dashboard 同款 5 段横向信号表（ok/warn/err tone），运营商块接入 PLMN→中国移动/联通/电信 logo（与 dashboard 同源 SVG）；同步组件表、视觉规范、证据截图与 bundle 体积。
- **v0.3（2026-12-01）** 甲板结构重做（用户两轮反馈“丑”后丢弃旧三列布局）：左右两区、曲线 60 槽右对齐、面积/EMA/Catmull-Rom/HTML 端点、Y 轴三档；概览/信号同构；新增 `dev/shots/deck-v2-*.png` 证据。
- **v0.2（2026-11-30）** M1：适配层 + Vue 壳/概览/信号只读 + 单包编译 + NL68K 只读验证；D5–D12 确认，D8–D12 待后续阶段。
- **v0.1（2026-11-30）** 首稿：现状/旧页映射、6 段 IA、状态甲板、逐页设计、视觉规范、组件与交互、`quartz-modem-api` 适配 API 草案、包结构与迁移、M1–M5 分期、D1–D12 决策、风险清单；配套 `dev/mockups` 可交互原型与截图。
  - 同日 M0 收尾：单文件原型（`index.html`）+ `shoot.py` 截图矩阵 42 张 + `design-system/quartz.md`；Playwright 全交互走查、0 横向溢出/0 console error；`audit.mjs` must-fix 0；`design-lint.mjs` 颜色/字体 0 violation；README 记录 echo 处置与生产边界。视觉细节按评审轮更新：KPI 改为 CQI、流量条改为下行占比（不伪造配额）、2K 曲线独占一行、移动端 6 页签单行可容纳、演示入口移入页头。
