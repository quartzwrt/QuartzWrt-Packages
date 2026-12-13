# `quartz.tailscale` 契约（WP-20）

面向 LuCI 页面与 QuartzWrt App 的 Tailscale 路由器端 API。实现：
`root/usr/share/rpcd/ucode/quartz-tailscale.uc`（rpcd ucode，ubus 对象 `quartz.tailscale`）。
App 不直接调用 ubus，而是通过 `quartz-app-api` 的 `action` 方法转发为
`tailscale.*` 动作（白名单注册在 `utils/quartz-app-api/src/internal/ubusfwd/ubusfwd.go`）。

## 方法

### `status()`

无参数。返回：

```json
{
  "installed": true,
  "running": true,
  "enabled": true,
  "backend_state": "Running | NeedsLogin | Starting | Stopped | Error: ...",
  "ip4": "100.x.y.z",
  "ip6": "fd7a:...",
  "dns_name": "router.tailnet.ts.net",
  "hostname": "quartz-router",
  "tailnet_name": "example-tailnet",
  "version": "1.104.1-1 (OpenWrt)",
  "peers_online": 3,
  "peers": [
    { "hostname": "phone", "os": "android", "online": true, "ip": "100.x.y.z",
      "dns_name": "phone.tailnet.ts.net", "relay": "derp-tok", "cur_addr": "..." }
  ],
  "exit_nodes": ["home-gateway"],
  "subnet_routes": ["10.0.0.0/24"],
  "auth_url": "",
  "health": ["..."]
}
```

- `running` 以 `/var/run/tailscale/tailscaled.sock` 存在为判据；**不要**用
  `pidof tailscaled`（tailscale CLI 与 daemon 同一二进制，会被误判）。
- `auth_url` 只在登录流程已生成 URL 时出现；触发新 URL 用 `login()`。

### `self_check()`

无参数。返回 `{ "items": [ { "id", "ok", "level", "detail" } ] }`，`id` 为
`daemon / login / tailnet_ip / app_api / firewall / magicdns / app_pin`，
`level` 为 `ok / warn / err / info`。`app_pin` 是信息项：证书固定由 App 首次连接
TOFU 完成，路由器无法代验。

### `login()`

无参数。若已 `Running` 返回 `{ "url": "", "state": "Running", "already": true }`；
若已有 `AuthURL` 直接返回；否则后台执行 `tailscale login`（有 `login_server` 时带
`--login-server`），最多轮询 15 秒返回 `{ "url": "...", "state": "NeedsLogin" }`。
失败返回 `{ "error": "..." }`。App 打开 URL 完成授权；页面轮询到 `Running` 后调用
`apply()` 一次。

### `logout()`

执行 `tailscale logout` + `tailscale_helper cleanup`。返回
`{ "success": true, "cleanup": true }`；失败返回 `{ "error": "...", "cleanup": bool }`。
`cleanup` 即使 logout 失败也会尝试。

### `apply()`

执行 `tailscale_helper apply`（幂等）。返回
`{ "success": true, "code": 0, "output": "" }`；失败时 `success=false`，`output` 为
helper 输出。调用方应在 `config_set` 后显式调用一次。

### `config_get()`

无参数。返回白名单设置（不返回 `authkey` / `_ts_*` 隐藏项）：

```json
{
  "enabled": true, "hostname": "", "port": "41641", "fw_mode": "nftables",
  "log_stdout": true, "log_stderr": true,
  "accept_routes": false, "accept_dns": true,
  "advertise_exit_node": false, "exit_node": "",
  "advertise_routes": [], "disable_snat_subnet_routes": false,
  "subnet_routes": [], "access": ["ts_ac_lan", "ts_ac_wan", "lan_ac_ts"],
  "ssh": false, "shields_up": false, "login_server": ""
}
```

### `config_set({ data: { ... } })`

参数为 `data` 对象；只接受白名单键，未知键直接报错。支持：

- 布尔：`enabled`、`log_stdout`、`log_stderr`、`accept_routes`、`accept_dns`、
  `advertise_exit_node`、`disable_snat_subnet_routes`、`ssh`、`shields_up`
  （`1/0`、`true/false`、`on/off`、`yes/no`）；
- `hostname`：空或主机名；`port`：1–65535；`fw_mode`：`nftables|iptables`；
- `exit_node`：空或主机名；`login_server`：空或 `http(s)://` URL；
- `advertise_routes` / `subnet_routes`：空格或逗号分隔的 IPv4/IPv6 CIDR；
- `access_ts_ac_lan`、`access_ts_ac_wan`、`access_lan_ac_ts`、`access_wan_ac_ts`：
  布尔，映射到 UCI `access` 列表；
- `authkey`：仅 ucode 直接调用（LuCI 表单）；**App 转发白名单不包含**。

返回 `{ "success": true, "changed": ["enabled", ...] }` 或 `{ "error": "..." }`。
本方法只写 UCI 并 commit，不自动 apply。

## 子网路由约定

- `advertise_routes` / `subnet_routes` 的 IPv4 项必须是**网络地址**：
  `192.168.1.0/24` 可以，`192.168.1.1/24` 会被 ucode 拒绝（Tailscale 本身也会
  报 `has non-address bits set`）。
- 宣告本机 LAN 后，还要在 Tailscale 管理台
  `Machines → 本机 → Edit route settings` 批准该路由，tailnet 其他设备才会使用；
  LuCI/API 无法代替管理员批准。
- 接受对端子网用 `accept_routes`；要把对端子网装进主路由表/让 LAN 客户端使用，
  用 `subnet_routes` + `disable_snat_subnet_routes`（无 SNAT 时对端也需接受本机宣告）。

## App 动作 ID

`quartz-app-api` 的 `action` 方法按下列 ID 转发（参数放在 `args`）：

| 动作 | 说明 |
| :--- | :--- |
| `tailscale.status` | 状态 |
| `tailscale.self_check` | 自检 |
| `tailscale.login` | 登录 URL（最长 15s；转发超时 25s） |
| `tailscale.logout` | 登出 + cleanup |
| `tailscale.apply` | helper apply（转发超时 30s） |
| `tailscale.config_get` | 读配置 |
| `tailscale.config_set` | 写配置（`args` 平铺，如 `{"enabled":1}`；转发层包装为 `data`） |

示例：

```sh
ubus call quartz-app-api action '{
  "access_token": "<jwt>",
  "action": "tailscale.status",
  "args": {}
}'
```

## 安全与边界

- 只允许固定方法；没有任意命令/任意 flag 透传。
- `config_set` 逐键校验；`authkey` 只写不回显，且不开放给 App 转发。
- 写动作（login/logout/apply/config_set）在 LuCI ACL 中归 `write` 组；
  App 侧仍由 JWT 认证与 `action` 白名单保护。
- `apply`/`login` 在 app-api 转发层使用更长超时（30s/25s），避免 helper 未完成
  就被 5s 默认超时截断。
- 旧包迁移：`apk del luci-app-tailscale` 后再安装本包；apk 不使用
  `PKG_CONFLICTS`，README 已写明步骤。
