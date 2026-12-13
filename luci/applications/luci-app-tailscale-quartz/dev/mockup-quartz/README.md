# Tailscale 控制台 UI 设计草稿（阶段 0）

独立 HTML 原型，用于确认 `luci-app-tailscale-quartz` 的页面结构、文案与状态覆盖。**不是生产代码**；确认后再落地到 LuCI 视图。

## 打开方式

直接用浏览器打开 `index.html`（单文件，内联 CSS/JS，无外部字体、脚本或图片）。

- 右上角「滑块」按钮打开草稿控制：切换 `运行中 / 待登录 / 未启用 / 异常 / 启动中` 五态，以及浅色/深色。
- 页内 Tab：`概览 / 设置 / 日志`。
- 可交互：登录/登出确认、保存并应用提示、日志过滤/暂停/刷新、复制地址、移动端导航。
- 页面内所有数值均为**示例数据**，页头有「设计示例数据」标记。

## 结构

- **状态条**：状态、节点名、tailnet IPv4/MagicDNS、在线节点数、tailnet、版本；主按钮随状态切换（打开管理台 / 完成登录 / 启用 / 重新应用 / 正在连接）。
- **概览**：
  - 远程访问（Quartz App）：地址复制、六项自检（服务/登录/App API 443/防火墙/MagicDNS/证书固定）、四步接入引导。
  - 接口与流量：tailscale0 的 IPv4/IPv6、MTU、累计收发、已安装路由。
  - 节点与网络：节点列表、tailnet、控制平面、出口节点、最近握手。
  - 最近活动：6 条关键日志预览，跳转日志 Tab。
- **设置**：基础、路由与访问、服务器、配置状态、危险操作；贴底保存条（截图用 `flat-actions` 平铺）。
- **日志**：`logread -e tailscale` 只读日志，关键字过滤、暂停、刷新、头部/尾部。
- **响应式**：≥1200 两列，≤1000 单列，≤720 贴底 Tab，≤560 隐藏 mesh 示意图、表单堆叠。

## 证据

- `shots/desktop-running-light.png` / `-dark.png`：运行态明暗。
- `shots/desktop-needslogin-light.png`、`desktop-disabled-light.png`、`desktop-error-light.png`、`desktop-starting-light.png`：五态。
- `shots/desktop-settings-light.png`、`desktop-log-light.png`：设置/日志。
- `shots/tablet-overview-light.png`：1024 宽。
- `shots/mobile-overview-light.png`、`mobile-settings-light.png`、`mobile-log-light.png`：390 宽。

## 校验

- 设计审计（`design/scripts/audit.mjs`）在 1440/1024/768/390：**must-fix 0**。
- 四个宽度均无横向溢出（scrollWidth = clientWidth），无 console error / pageerror。
- 用真实指针输入操作核心控件（Tab、保存、更多菜单、登出/登录、日志过滤、暂停、主题、移动端导航），`designProbe.changes()` 无 hints。
- 保留的 advisory：`leftEdge`（状态条文字与卡片内容 1px 级差）、`repeatedText`（品牌/当前节点、状态条/复制目标各司其职）、390 宽 `noSectionNav`（已用贴底 Tab 缓解）。

## 后续落地

生产实现将把示例数据替换为 `quartz.tailscale` 契约：

- `status()` / `self_check()` / `login()` / `logout()` / `apply()` / `config_get()` / `config_set()`。
- 状态条 3s 轮询（页面隐藏时暂停）。
- 设置保存走 CBI `form.Map` + `tailscale_helper apply`，修复现有 `form.Map.prototype.handleSave` 缺陷。
