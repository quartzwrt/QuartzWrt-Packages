# QuartzWrt-Packages (`quartz` feed)

<p align="center">
  <strong>QuartzWrt 的自有核心：界面、数据聚合与 App 接口</strong><br>
  Quiet Glass 主题 · Dashboard · quartz-daemon · app-api · QuartzModem
</p>

<p align="center">
  <a href="https://github.com/quartzwrt/QuartzWrt-Builder/releases/latest"><img src="https://img.shields.io/github/v/release/quartzwrt/QuartzWrt-Builder?label=firmware&color=007AFF" alt="最新固件"></a>
  <img src="https://img.shields.io/badge/license-GPL--2.0-6E6E73" alt="GPL-2.0">
  <img src="https://img.shields.io/badge/feed-quartz-3DDC84" alt="quartz feed">
</p>

本仓库是 QuartzWrt 的 `quartz` Feed，只放 QuartzWrt 专属研发的核心代码。第三方收集代码一律进 [QuartzWrt-ThirdParty](https://github.com/quartzwrt/QuartzWrt-ThirdParty)，第三方主题进 [QuartzWrt-Themes](https://github.com/quartzwrt/QuartzWrt-Themes)。

QuartzWrt 的 Web 界面、Android App 与蜂窝管理共用一套数据契约；本仓库承载该契约的核心实现。

<p align="center">
  <img src="docs/images/readme/ui-dashboard-zh-dark.webp" width="840" alt="QuartzWrt 仪表盘">
</p>
<p align="center"><sub>NLnet XiGuaPi V3 真机 · 数据已脱敏</sub></p>

## 包地图

| 包 / 目录 | 作用 |
| :--- | :--- |
| `luci/theme/luci-theme-quartz` | Quiet Glass 全局主题：双模、浮动 chrome、移动端卡片化、壁纸与材质配置 |
| `luci/applications/luci-app-dashboard` | 概览仪表盘（Vue SPA）：系统、网络、蜂窝、Docker、Bandix、服务与设备 |
| `luci/applications/luci-app-quartz-config` | 主题配置：不透明度、模糊、默认外观、壁纸上传 |
| `luci/applications/luci-app-quartzmodem` | QuartzModem：qmodem 的现代化界面，覆盖信号、小区、拨号、SIM / 短信、AT 与流量 |
| `luci/applications/luci-app-quartz-update` | 更新中心：GitHub Release 检测、签名 OTA 检查与升级（保留配置升级后自动重装用户安装的软件包，可取消；展示恢复结果） |
| `luci/applications/luci-app-quartz-screen-xgp` | 西瓜皮小屏（GC9307）的页面、亮度、方向与夜间调光 |
| `luci/applications/luci-app-tailscale-quartz` | Tailscale 控制台：Quartz UI + `quartz.tailscale` 契约，与 daemon / App 远程访问联动 |
| `luci/applications/luci-app-usb-tether` | USB 网络共享入口 |
| `utils/quartz-daemon` | 数据聚合守护进程：1 秒快照、蜂窝慢车道、探针与历史序列 |
| `utils/quartz-app-api` | App 专属 RPC：配对、令牌、快照与受控写面 |
| `utils/quartz-modem-api` | 蜂窝能力的后端适配层 |
| `utils/quartz-screen-xgp` | 小屏渲染与页面轮播守护进程 |
| `bridge/quartz-bandix-bridge` | Bandix 的 ubus Bridge 适配层 |
| `frontend-shared/` | Dashboard / QuartzModem / App 共用的数据口径、格式化与曲线数学 |
| `meta/quartz-defaults` | 跨 Feed 依赖聚合与发行版默认配置 |
| `meta/quartz-docker` | Docker 可选包（不再构建独立固件变体） |
| `meta/quartz-wifi-drivers` | 设备 WiFi 驱动聚合 |

## 数据链路

```text
系统 / ubus / qmodem / bandix
        │
        ▼
  quartz-daemon  ── snapshot ──►  Dashboard / App / QuartzModem
        │                              ▲
        └──────── quartz-app-api ──────┘
                     （配对 / 令牌 / 受控写面）
```

- **读**：daemon 聚合为快照；Dashboard 与 App 消费同一份数据，不直接解析第三方 HTML。
- **写**：App 的配置与动作走 `quartz-app-api` 白名单；危险操作有确认与 90 秒回滚。
- **共用口径**：`frontend-shared/` 收敛 RSRP 五档、速率 / 字节格式化、曲线平滑等原子，避免网页端与 App 各算一套。

## 范围与边界

- 本仓库只承载 QuartzWrt 自有核心；第三方插件、受控 Fork 与第三方主题分别在其他仓库，避免混合维护。
- `quartz` Feed 的包以 Releases 中实际构建结果为准；未列出的组合不承诺可用。
- 第三方组件与字体遵循各自许可证；MiSans © Xiaomi 仅随主题包分发。
- QuartzModem 当前为中文界面；产品 i18n 列入后续计划，英文站点截图会标注该限制。

## 使用

固件已预置 `quartz` Feed。手动安装单个包：

```sh
apk update
apk add luci-theme-quartz
apk add luci-app-dashboard
apk add luci-app-quartzmodem
```

软件源地址：

```text
https://sources.quartzwrt.org/quartz-feed/packages/<arch>/quartz
```

## 构建与验证

在 ImmortalWrt / QuartzWrt 构建树中：

```sh
# 单包编译
make package/luci-app-quartzmodem/compile V=s
make package/quartz-daemon/compile V=s

# 前端（Dashboard / QuartzModem）
cd luci/applications/luci-app-dashboard/frontend && npm ci && npm run build
```

daemon / app-api 的单元测试与契约校验：

```sh
cd utils/quartz-daemon && go test ./...
cd utils/quartz-app-api && go test ./...
```

设计与接口文档见：

- [主题设计规范](luci/theme/luci-theme-quartz/docs/DESIGN.md)
- [Dashboard 设计](luci/applications/luci-app-dashboard/docs/DESIGN.md)
- [QuartzModem 设计](luci/applications/luci-app-quartzmodem/docs/DESIGN.md)
- [聚合 API 契约](luci/applications/luci-app-dashboard/docs/AGGREGATE-API.md)
- [app-api 设计](utils/quartz-app-api/docs/DESIGN.md)

## 相关仓库

| 仓库 | 说明 |
| :--- | :--- |
| [QuartzWrt-Builder](https://github.com/quartzwrt/QuartzWrt-Builder) | 固件构建、设备适配与发布 |
| [QuartzWrt-Packages](https://github.com/quartzwrt/QuartzWrt-Packages) | 本仓库：核心包与 `quartz` Feed |
| [QuartzWrt-ThirdParty](https://github.com/quartzwrt/QuartzWrt-ThirdParty) | 社区插件与受控 Fork |
| [QuartzWrt-Themes](https://github.com/quartzwrt/QuartzWrt-Themes) | 第三方 LuCI 主题源 |
| [QuartzWrt-App](https://github.com/quartzwrt/QuartzWrt-App) | Flutter 移动端 |

官网：<https://quartzwrt.org>

## 许可证

本仓库以 GPL-2.0 发布，详见 [LICENSE](LICENSE)。第三方组件与字体遵循各自许可证。
