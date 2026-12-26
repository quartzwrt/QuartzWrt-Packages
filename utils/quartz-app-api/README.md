# quartz-app-api

QuartzWrt 专属 App API（WP-5）：rpcd exec 插件 + uhttpd 443/TLS 专用实例；
JWT + refresh 认证；数据面代理 `quartz-daemon` 快照；控制面白名单动作；软件包管理面
（apk 查询/升级/卸载 + 操作记录）；umdns 发现宣告。

**设计规范**: [`docs/DESIGN.md`](docs/DESIGN.md) v1.1（定案）。

## 形态速查

```
App ──HTTPS 443──▶ uhttpd 'app' 实例 ──/ubus──▶ rpcd(ACL) ──▶ /usr/libexec/rpcd/quartz-app-api
                                                              ├─ 数据: GET 127.0.0.1:8899/api/v1/status
                                                              ├─ 动作: /etc/init.d/<白名单> | ubus | docker
                                                              └─ 软件包: apk query / apk update|upgrade|del
```

- ubus 对象名 = 文件名 `quartz-app-api`（rpcd 机制）；App 可达面仅此一对象（方法见下）（acl.d `unauthenticated` 组）。
- 错误一律 in-band：`{"ok":false,"api":1,"error":{"code":…}}`（rpcd exec 插件 stdout 即结果）。
- 认证：`access_token`=JWT(HS256, 15min)；`refresh_token`=随机不透明（设备端仅存 SHA-256，旋转 + 复用检测→吊销）。
- 状态：`/etc/quartz-app-api/{secret,state.json,history.json}`（0600）；限速：`/var/run/quartz-app-api/ratelimit.json`（tmpfs）。
- 发现：`/etc/umdns/quartz-app.json` → `_quartz-app._tcp`（TXT：`v/path/name/fp/rel`，**fp=sha256(DER 证书)**）。

## 接口

| 方法 | 认证 | 说明 |
| :--- | :--- | :--- |
| `info` | 无 | 路由器身份（配对前展示；`features` 含 `packages`） |
| `login` | 管理员密码 | `{username,password,device_name,client_ip?}` → 双令牌 |
| `refresh` | refresh | 旋转换发（旧令牌复用 → 吊销设备） |
| `logout` | refresh | 删除设备记录 |
| `status` | access | 快照（= daemon `/api/v1/status` 同数据模型） |
| `config.status` | access | 配置会话可用性（`valid` / `expires_in`） |
| `config.reauth` | access + 管理员密码 | `{password}`；换新配置会话（不重发令牌、不删配对，与登录共用限速） |
| `action` | access | 见下（含 `packages.refresh/upgrade/remove/install`） |
| `devices` | access | 已配对设备清单 |
| `revoke` | access | 吊销设备（含自身） |
| `packages` | access | 软件包读（scope=installed/upgradable/available/history，分页） |
| `device.caps` | access | Phase 2 设备能力：screen/fan/cpufreq 是否 supported |
| `device.screen.get` | access | 屏幕 UCI：enabled/brightness/theme/rotate/pages/night |
| `device.fan.get` | access | 风扇配置 + 运行态（`running/status/pwm_pct/rpm/temp_c/temp_sources/driving_source/sensors/fault`）+ 既有 UCI/sysfs 字段；优先读 `/var/run/fancontrol.status.json`，缺失时回退旧读取 |
| `device.cpufreq.get` | access | CPU governor/min/max/cur/available |
| `device.fan.set` | access | 风扇 enabled/曲线/转速；可选 `temp_sources` 字符串数组（省略则保留原选择）；失败 PWM=255 兜底 |
| `device.cpufreq.set` | access | governor/min/max；UCI + sysfs，失败回滚 |
| `diagnostics.ping` | access | `{host,count?,timeout?}`；仅 IP/DNS 名，15s/64KiB 上限 |
| `diagnostics.traceroute` | access | `{host,max_hops?}`；`-n` 不反解 |
| `diagnostics.nslookup` | access | `{host,server?}`；server 仅 IP |
| `diagnostics.bufferbloat` | access | 无参；本地下载/上传负载延迟增量与 A+–F 评级（45s 预算） |
| `wifi.scan` | access | `{device?}`；iwinfo 扫描，触发一次射频扫描，最多 100 条 |
| `wifi.status` | access | iwinfo info/assoclist 只读运行态（频段/信道/质量/客户端数） |
| `system.processes` | access | 只读进程表（ps w，最多 500 行；无 kill） |
| `firmware.status` | access | 固件描述/发行版/版本/target/OTA 源（只读，不含刷机） |
| `firmware.ota_check` | access | 调 `/usr/sbin/quartz-ota-update --check`，解析 current / available / error 三态 |
| `device.screen.set` | access | 屏幕亮度 10–100 / theme(auto,light,dark) / rotate(0/90/180/270) / pages(overview,network,cellular,system)；UCI set/commit + reload |

### 动作（`action` 方法）

`service.{start,stop,restart}`（白名单，含 `bandix`）/ `system.reboot` / `docker.container.*` /
**`packages.refresh`**（`apk update`）/ **`packages.upgrade`**（`{name?}`，空=全部）/
**`packages.remove`**（`{name}`，危险动作，App 侧确认层）/ **`packages.install`**（`{name}`，`apk add`，字符集校验 + 确认层）/
**bandix 写面转发项**（DESIGN §5.1；**无任意透传**，条目逐条显式注册）：

```
bandix.limit_default_set  {wan_rx_rate_limit, wan_tx_rate_limit}   # Byte/s
bandix.whitelist_add      {mac}          bandix.whitelist_delete  {mac}
bandix.whitelist_enabled  {enabled}      # 0/1
bandix.hostname_set       {mac, hostname}  # hostname 空串 = 清除绑定
```

`bandix.limits`  # 读：限速/白名单/配额聚合（无参；设置类对话框取当前值）

bandix **状态/流量读面**不经本 API 转发——App 读 `status` 快照的 `snapshot.bandix` 节
（AGGREGATE-API §3.7，与 Dashboard 同字节）；`bandix.limits` 是唯一读条目（配置状态
不在快照内）。

### 软件包读（`packages` 方法）

```
{"scope":"installed|upgradable|available|history", "query":"<子串>", "page":1, "per_page":24}
→ {ok, api, scope, page, per_page, total, pages, items:[{name,version,installed_version?,target_version?,
    description,arch,license,origin,installed_size,file_size,installed,upgradable}]}
```

- 数据源 = 路由器 apk 体系（`apk query --format json`，与 LuCI 软件包页同源）；
  升级检测 = `--upgradable`；搜索 = 按名子串（服务端包裹为 apk 模式，用户输入不直通）。
- `history` = 升级/卸载/刷新操作记录（成功与失败），近 30 条最新在前
  （`/etc/quartz-app-api/history.json`），供 App「操作记录」页。
- 超时预算：读 20s；`refresh` 45s；`upgrade/remove` 50s（uhttpd app 实例单次
  `/ubus` 调用窗口 60s 内——DESIGN §4.4）。

调用示例（对路由器 443）：

```sh
curl -sk https://192.168.1.1/ubus -d '{"jsonrpc":"2.0","id":1,"method":"call",
  "params":["00000000000000000000000000000000","quartz-app-api","login",
            {"username":"root","password":"…","device_name":"iPhone"}]}'
```

## 构建与测试

```sh
# 单测（宿主 Go）
cd src && go test ./...

# 单包编译（构建树）
make package/feeds/quartz/quartz-app-api/compile

# VM 验收（软件包管理面；测试源=dev/testrepo/serve.py，脚本自动拉起）
dev/vm-accept-packages.sh
```

## 配置（`/etc/config/quartz-app-api`）

`access_ttl` / `refresh_ttl` / `refresh_abs_ttl` / `login_fails` / `lockout` /
`daemon_url` / `mdns` / `port`；`list service_whitelist` 追加动作白名单项。

## 排障

- 改了插件二进制/新装包后：`/etc/init.d/rpcd reload`（SIGHUP 重扫；会话不丢）。
- `Access denied`：核对该方法的 acl.d 授权与 rpcd 版本（≥2026.10.04 行为）。
- 证书/pin：`sha256sum /etc/uhttpd.crt`；重刷固件会重新生成 → App 应提示重配对。
- mDNS 不可见：`ubus call umdns reload`（`update` 只刷主机缓存，不重读服务文件）；
  确认 `/etc/umdns/quartz-app.json` 已生成（本包 init），且 `/etc/umdns` 在 umdns
  启动前已存在（本包包内目录；手工创建目录后需 `/etc/init.d/umdns restart` 让 jail 挂载）。
