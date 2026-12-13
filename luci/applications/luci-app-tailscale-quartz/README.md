# luci-app-tailscale-quartz

QuartzWrt 的 Tailscale 控制台：单页状态条 + 「概览 / 设置 / 日志」，并通过
`quartz.tailscale` 契约与 QuartzWrt App 的远程访问联动。

- **上游基线**：`asvow/luci-app-tailscale` v1.2.6（commit `534eb3f`，GPL-3.0-only；上游已停更）
- **包名**：`luci-app-tailscale-quartz`（v2.0.0 起；旧名 `luci-app-tailscale` 不再提供）
- **架构（WP-10 / WP-20）**：**daemon 层吃基座、功能层归本包**
  - daemon 由基座 `tailscale` 包提供；本包**不带** `/etc/init.d/tailscale` 与
    `/etc/config/tailscale`（零文件重叠）；
  - `tailscale_helper` 幂等配置器：`apply` 应用偏好并 reconcile MagicDNS /
    `network.tailscale` / 子网路由 / 防火墙 `tszone` / exit-node 桥接；`cleanup` 回退；
  - boot 钩子 `/etc/init.d/tailscale-quartz` 与 WAN up hotplug 均调用 helper；
  - MagicDNS 使用 dnsmasq `server='/<后缀>/100.100.100.100'` +
    `rebind_domain='/<后缀>/'`（CGNAT 应答豁免），并清理旧版 `address=` 残留。
- **UI**：`view/tailscale/overview.js`。主题注入页头；页面不写 `h1/h2`。
  - 常驻状态条：`运行中 / 待登录 / 未启用 / 异常 / 启动中`，主按钮随状态切换；
  - 概览：远程访问（含六项自检与 App 四步接入）、接口与流量、节点与网络、最近活动；
  - 设置：基础 / 路由与访问 / 服务器 / 配置状态 / 危险操作，保存后直接
    `tailscale_helper apply`（修复旧包 `form.Map.prototype.handleSave` 缺陷）；
  - 日志：`logread -e tailscale`，浏览器内过滤、暂停、刷新。
- **App 联动**：路由器端 `quartz.tailscale` 由 rpcd ucode 提供；App 经
  `quartz-app-api` 的 `action` 调用 `tailscale.status / self_check / login / logout /
  apply / config_get / config_set`。契约见 `docs/API.md`。

## 使用

1. 安装：`apk add luci-app-tailscale-quartz`（默认不预装；从旧包迁移时先
   `apk del luci-app-tailscale`，两者不可并存）；
2. LuCI → VPN → Tailscale：
   - 未启用时点「Enable Tailscale」；
   - 待登录时点「Sign in」，在浏览器完成授权；登录成功后页面自动 apply；
3. 在 QuartzWrt App「远程访问」中添加本机 tailnet IPv4 或 MagicDNS 名称（端口 443）；
4. 自检卡会检查 daemon、登录、tailnet IP、App API 443、防火墙与 MagicDNS。

## 子网路由

- **宣告子网 → tailnet**：`Advertise subnets`（UCI `advertise_routes`）填本机 LAN 的
  **网络地址**，如 `192.168.1.0/24`（不能写 `192.168.1.1/24`）。保存并 apply 后，
  `tailscale debug prefs` 的 `AdvertiseRoutes` 应出现该网段；还需到
  [Tailscale 管理台](https://login.tailscale.com/admin/machines) 的
  `Machines → 本机 → Edit route settings` **批准该路由**，tailnet 其他设备才会使用。
- **tailnet / 其他子网 → 本机 LAN**：保持 `Access control` 的 `ts_ac_lan`
  （以及按需 `ts_ac_wan`），helper 会创建 `firewall.tszone` 和转发。
- **本机/本机 LAN → 其他节点的子网**：开启 `Accept routes`（`--accept-routes`）。
  若要让 LAN 客户端也走该路由，按需在 `Accept subnets` 填对端子网并开启
  `Site to site`（关闭 SNAT）；helper 会创建 `network.ts_subnetN` 主路由。
  真正的无 SNAT 两端互通还要求对端接受本机宣告的 `192.168.1.0/24`（即上面的
  管理台批准 + 对端 `accept-routes`）。
- `Access control` 默认 `ts_ac_lan ts_ac_wan lan_ac_ts`；`wan_ac_ts` 默认关闭。
- UI 会从 LAN/WAN 接口给出子网建议；DynamicList 也允许手工输入，保存前校验
  网络地址。

## 开发

- 单包编译（热树示例）：
  `make package/feeds/quartz/luci-app-tailscale-quartz/compile V=s`
- 设计草稿与截图：`dev/mockup-quartz/`（不安装）；
- 真机验收截图含设备网络标识，未入库（本地留存）；
- ucode 语法检查可用构建树里的 target `ucode -c`；`po/zh_Hans/tailscale-quartz.po`
  用 `po2lmo` 验证。

## 许可

GPL-3.0-only。上游版权归 asvow 及贡献者；QuartzWrt 改动部分归 QuartzWrt 项目。
