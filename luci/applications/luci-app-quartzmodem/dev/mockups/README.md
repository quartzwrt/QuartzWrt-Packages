# luci-app-quartzmodem · 可交互设计原型

这是 `docs/DESIGN.md` v0.1 的配套视觉稿，用来评审信息架构、页面布局与交互，不是生产代码。

## 打开

```bash
# 方式 1：直接双击 / 用浏览器打开
xdg-open index.html

# 方式 2：本地 HTTP（推荐，便于移动 iframe 预览）
python3 -m http.server 8080
# 然后访问 http://127.0.0.1:8080/
```

- 单文件：`index.html` 内含 CSS/JS/模拟数据，无外部 CDN、无 fetch、无后端。
- 直接 `file://` 打开即可；移动预览使用同文件 `?embed=1` 的 iframe。
- 字体优先 `"MiSans VF"`，未安装时回退 `PingFang SC` / `Microsoft YaHei` / `Noto Sans CJK`；生产主题自带 MiSans GB2312 子集。

## 可操作的内容

| 区域 | 操作 |
|---|---|
| 顶部页签 | 概览 / 连接 / 信号 / SIM / 短信 / 系统；URL hash 深链 |
| 页头 | 模组切换（主模组/备援模组）、刷新、更多（断开/重启/日志）、演示面板 |
| 概览 | 多模组健康卡、状态甲板、RSRP 曲线、KPI、服务小区/CA、流量、SIM、设备 |
| 连接 | 修改 APN 触发未保存态；保存并应用打开重拨确认；偏好/USB 模式/DNS 可操作 |
| 信号 | 锚点跳转、扫描邻区（1.8s 演示）、频段锁定、邻区行内锁小区、解除锁定 |
| SIM | 槽位切换确认、身份显示/掩码、短信存储设置 |
| 短信 | 会话切换、快速发送、新短信模态、标记已读、删除会话、转发测试、SIM 清理 |
| 系统 | AT 快捷命令/自由命令、IMEI 修改（需输入后四位）、USB 模式、软/硬重启（硬重启输入 `REBOOT`）、日志下载/清空、模组扫描/移除、探针折叠 |
| 演示 | 正常 / 加载骨架 / 无模组 / 无 SIM / 数据过期 / 适配 API 不可用 / 重置数据 |
| 外观 | 亮/暗切换；`prefers-color-scheme` 为初始值 |

所有数据均为模拟值；`IMEI/IMSI/ICCID` 默认掩码，日志为演示文本，不代表真实设备。

## 截图矩阵

`shots/` 已包含：

- 1440×900、2560×1440、390×844 × 亮/暗 × 6 个页签。
- 1440 亮色：连接页真实 sticky 操作条（`1440-light-connection-sticky.png`）、保存确认、写信、硬重启、演示面板、移动预览。
- 全页截图把 `.action-bar` 临时压平（`position:static`），避免 sticky 条在长图中间形成“覆盖表单”的截图假象；真实浏览器里它贴视口底部。

重新生成：

```bash
python3 shoot.py          # 全矩阵
python3 shoot.py --quick  # 1440 + 390 亮色
```

脚本会检查每页 `scrollWidth <= innerWidth`、收集 console error；当前结果：0 横向溢出、0 console error。

## 设计校验

- `design-system/quartz.md` 是给 design skill 的 token 文件，值镜像 `luci-theme-quartz` v2.2.1；额外记录 `--qz-primary-bg` / `--qz-danger-bg` 两个为白字 4.5:1 而派生的按钮填充色。
- `audit.mjs`（1440/390）must-fix 0；`design-lint.mjs` 颜色/字体 0 violation。
- `--spacing` 未作为硬门槛：主题本身大量使用 1/2/3/5/9/14/18px 的对齐值，强制并入 4/6/8/10/12/16/24/32 会破坏对齐；间距仍按主题的 4/6/8/10/12/16/24/32 主阶组织。
- Echo worklist 处置（4 项，均在设计稿中保留并说明理由）：
  1. “网络”面包屑 vs 侧栏“网络”：保留——面包屑给当前位置，侧栏给全局入口。
  2. “5G 模组”面包屑/h1 vs 侧栏“5G 模组”：保留——面包屑是导航上下文，h1 是页面标题。
  3. “中国联通”状态条 vs 状态甲板：保留——状态条是跨页签的全局上下文，甲板是概览页的主结论。
  4. “5G SA”状态条 vs 状态甲板：同上。
- 无占位图、无 emoji 图标；所有图标为内联 SVG 线性图标。

## 与生产实现的边界

- 原型是单文件、原生 JS，便于评审；生产前端按 `docs/DESIGN.md` §8 用 Vue 3 + Vite + `--qz-*` token，产物放 `root/www/`。
- 原型不调用 qmodem、不走 ubus、不写 UCI；生产的数据面是 `quartz-modem` 适配 API（文档 §7）。
- 原型里的“保存/重拨/扫描/重启/IMEI”只改变演示状态；生产必须走适配层校验、UCI 原子写、ACL 与真实重拨。
- 原型为了截图稳定，轮询只更新速率/曲线/时间戳；生产按 §6.3 的 5s/10s、页面隐藏暂停、30s/60s 过期阈值实现。
