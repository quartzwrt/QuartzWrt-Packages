# v2.0 — WP-20 更名、Quartz 控制台与 App 联动（2026-12-12）

## 1. 变更摘要

- **包名**：`luci-app-tailscale` → `luci-app-tailscale-quartz`（v2.0.0-r1）。
  - 目录、menu/ACL 文件名、ACL 组、i18n basename/po 同步更名；
  - **运行时契约不变**：菜单路径 `admin/vpn/tailscale`、UCI `tailscale`、
    `tailscale_helper`/`tailscale_probe` 文件名、probe id `tailscale` 均保留，
    Dashboard 深链与 App 快照继续有效；
  - 旧包迁移：`apk del luci-app-tailscale` 后再安装；apk 后端不使用
    `PKG_CONFLICTS`，README 明确写步骤。
- **UI**：删除旧三页（setting/interface/log），改为单视图 `tailscale/overview`：
  - 常驻状态条（五态：运行中/待登录/未启用/异常/启动中）；
  - 页内 Tab：概览 / 设置 / 日志；
  - 概览：远程访问（六项自检 + App 四步接入）、接口与流量、节点与网络、最近活动；
  - 设置：两个 `form.Map` 组成左右两列（基础/路由与访问 + 服务器），
    右侧补配置状态与危险操作；保存后调用 `quartz.tailscale.apply`；
  - 日志：`logread -e tailscale`，浏览器内过滤/暂停/刷新。
  - 修复旧包 `form.Map.prototype.handleSave`/`handleSaveApply` 缺陷：不再覆盖
    Map 原型方法；自定义保存按钮直接遍历 `.cbi-map` 调 `dom.callClassMethod(map,'save')`。
- **路由器端契约**：新增 `quartz.tailscale`（rpcd ucode；`status/self_check/login/
  logout/apply/config_get/config_set`）。详见 `docs/API.md`。
- **App 联动**：`quartz-app-api` 新增 `tailscale.*` 转发项，App 仍走 `action`
  方法；`apply/login` 在转发层放宽超时（30s/25s）。App 侧本轮不改 Flutter 代码。
- **探针**：`probes.d/tailscale.json` 增加 `enabled`（uci），`ip/dns/backend/peers`
  缓存 300s→30s；Dashboard/App 快照更快反映登录/IP 变化。

## 2. 页面信息架构

```
VPN › Tailscale
状态条：● 运行中  router  100.x  router.tailnet.ts.net  3 节点  v1.104
[ 概览 ] [ 设置 ] [ 日志 ]
概览：远程访问（自检 + App 引导） | 接口与流量
      节点与网络 | 最近活动
设置：基础 | 路由与访问      服务器 | 配置状态 | 危险操作
日志：logread -e tailscale（过滤/暂停/刷新）
```

视觉：只使用 `luci-theme-quartz` 的 `--qz-*` token；不写页面级 `h1/h2`；
卡片走 `.cbi-section`/原生 CBI 表单；移动端隐藏 mesh 示意图、Tab 贴底。

## 3. 验收记录（2026-12-12，NL68K 192.168.1.1）

- 包编译：x86_64 热树单包 PASS（`luci-app-tailscale-quartz-2.0.0-r1.apk` +
  i18n）；APK 清单依赖 `ip, libc, luci-base, rpcd-mod-ucode, tailscale`。
- 设备：NL68K aarch64_generic，v0.2.7；安装 `tailscale` 1.104.1-r1 + 本包；
  `quartz.tailscale` 的 `status/self_check/config_get/config_set/apply/login`
  实测通过（登录 URL 真实生成，http://login.tailscale.com/a/...）。
- App API：交叉编译 r31 后经 `action` 调用 `tailscale.status/config_get/apply/
  config_set` 通过；`apply` 返回 `{success,code,output}`。
- Web：真实 LuCI 壳内页面加载（中文 locale）；设置表单 2 个 map/3 个 section；
  日志页 309 行；启用→NeedsLogin→登录弹窗（真实 AuthURL）→取消→停用→Disabled
  全流程通过；390 宽无横向溢出；页面加载后无 pageerror（登录前 Dashboard 的
  `uci/get` 403 非本页触发）。
- 设计草稿：`dev/mockup-quartz/`；审计 1440/1024/768/390 `must-fix 0`。
- 探针：daemon 重启后快照含 `services.tailscale.enabled=false`（v0.2.7，r19）。

## 3.1 本轮新增坑位（保存链路）

- `form.Map.save()` 在本基座只把改动写入当前 rpcd 会话的 UCI staging，
  **不会落盘**；自定义保存按钮必须在 `map.save()` 之后调用 `uci.apply(10)`，
  再调用 `quartz.tailscale.apply`（helper）。已在 NL68K 实测：输入设备名→保存
  → `uci show tailscale` 可见；不调用 `uci.apply` 时页面内 `uci.get` 能看到新值，
  但 shell/helper 看不到。
- 旧包的 `form.Map.prototype.handleSave` 不存在（坑位 #88）与本条是两件事：
  前者是方法查找错误，后者是缺少 apply 提交。两处均已在新视图中规避。

### 3.2 登录态与子网路由复测（2026-12-12）

- 真机登录后：`Running`、`100.x.y.z`、`quartz-router.tailnet.ts.net`、3 节点在线；
  自检 6/6 通过。
- 发现并修正 `advertise_routes='192.168.1.1/24'`（非网络地址）→ `192.168.1.0/24`；
  修正后 `tailscale debug prefs` 的 `AdvertiseRoutes` 生效、`RouteAll=true`、
  `NoSNAT=false`；`ip route show table 52` 含对端 `10.0.0.0/24`，路由器
  `ping 10.0.0.1` 通。
- 站点到站点复测（2026-12-12 晚）：`disable_snat_subnet_routes=1`、
  `subnet_routes='10.0.0.0/24'`；`NoSNAT=true`，`network.ts_subnet1` 主路由
  `10.0.0.0/24 via 100.x.y.z dev tailscale0` 已安装；路由器正常 `ping
  10.0.0.1` 通。`Self.AllowedIPs` 已包含 `192.168.1.0/24`。
- **回程仍缺一环**：对端 `peer-gateway` 的 `AllowedIPs` 仍只有 `100.x/32 + 10.0.0.0/24`，
  没有本机宣告的 `192.168.1.0/24`；因此 `ping -I br-lan 10.0.0.1`（源 192.168.1.1）
  100% 丢包。需在对端开启 `accept-routes`（并确保其 LAN 网关有回程），才能真正
  无 SNAT 双向互通。
- UI：恢复 LAN/WAN 接口子网建议（LAN 显示 `192.168.1.0/24`；WAN 动态地址不保证
  出现，可自定义），DynamicList 保存前校验 IPv4 网络地址；ucode `config_set`
  同样拒绝 host-bits CIDR。站点到站点描述补充「对端也须接受本机宣告子网」。
- helper 修复：`--snat-subnet-routes`、`--ssh`、`--shields-up` 之前只在 true 时
  下发，关闭后不会复位；已改为 true/false 双向下发。
- 站点到站点：当前 `disable_snat_subnet_routes=0`（SNAT 开），要真正无 SNAT 两端
  互通需开启「站点到站点」并在「接受子网」加入 `10.0.0.0/24`，同时保证对端接受
  本机宣告的 `192.168.1.0/24`（管理台批准 + 对端 accept-routes）。

### 3.3 状态闪烁修复（2026-12-12）

- 根因：`tailscale status --json` 偶发非零/空输出，ucode `status` 仍以 socket
  判定 daemon 在跑，于是返回 `running=true, backend_state=""`；UI 的 `stateOf()`
  将其解释为「正在启动」，IP/DNS/节点数瞬间清空，下一次轮询恢复。
- 修复（三层）：
  1. ucode `status` 在 daemon socket 存在时对 `tailscale status --json` 重试 3 次
     （间隔 100ms）；
  2. UI `updateView()` 在「running + 无 IP + 上次为 Running」时保留上次完整状态，
     最多连续 6 次（30s），避免单次空响应闪烁；
  3. 轮询降频：状态 5s、接口 10s、自检 15s（动作/手动刷新强制自检）；列表按
     数据签名去重，数据未变不重建 DOM；接口读取失败保留上次有效接口。
- 验证：登录态 30s DOM 采样，`—` / `未加入` 闪烁 0 次；页面标签改为「每 5 秒刷新」。

## 4. 已知边界

- 路由器无法验证 App 的证书固定；自检项 `app_pin` 为 info。
- 未预装、未自动发 feed；需要发布窗口单独处理。
- 旧子页 URL（`/setting`、`/interface`、`/log`）不再存在；父路径
  `admin/vpn/tailscale` 保持，Dashboard 深链不受影响。
- App 侧尚需按 `docs/API.md` 接入登录 URL/一键启用；本轮只交付路由器端。

---

# luci-app-tailscale（QuartzWrt 适配版）设计规范

**版本**: v0.1（定案——用户按推荐拍板五点，2026-10-13）
**上游基线**: `asvow/luci-app-tailscale` v1.2.6（`534eb3f`，GPL-3.0-only，最后提交 2025-05-09）
**依据**: WORKPLAN §3 WP-10；TDD（本文说明"为何 vendoring 停更上游而非薄 Makefile 收录"的偏离记录）

---

## 1. 背景与立项理由

- 上游已停更；基座 luci feed **无** `luci-app-tailscale`（无遮蔽问题）；基座 `tailscale` 包（feeds/packages，1.98.3）持续维护但只有最简 daemon 壳，无 LuCI 界面。
- 用户指令：以该停更项目为起点做 QuartzWrt 专门适配版。此属**我方再开发**（quartz feed 自有组件），非 thirdparty 收录，不触 TDD"不可变上游"（该约束面向第三方收集）。
- 偏离记录：vendoring（而非薄 Makefile + 补丁）的理由——上游停更且我们要做结构性改造（架构切分/安全收紧），补丁集将迅速超越原代码体量，vendoring + 明确 provenance 更可维护。

## 2. 架构（定案）：daemon 层吃基座、功能层归本包

```
基座 tailscale 包                         本包 luci-app-tailscale
├─ /usr/sbin/tailscaled                  ├─ 三个 LuCI 视图（setting/interface/log）
├─ /etc/init.d/tailscale（最简 daemon）    ├─ /usr/sbin/tailscale_helper（幂等配置器）
├─ /etc/config/tailscale（基础选项）       ├─ /etc/init.d/tailscale-quartz（boot 钩子，新文件名）
└─ /usr/sbin/tailscale（CLI）             ├─ hotplug（WAN up → apply）
                                          ├─ menu.d / acl.d（exec 白名单）/ po
                                          └─ probes.d/tailscale.json（daemon 联动）
```

**关键约束：零文件重叠。** 上游包自带 `/etc/init.d/tailscale` 与 `/etc/config/tailscale`，
与基座包同名——apk 时代同路径双属主不可行（冲突/覆盖不确定）。故：
- 本包不携带上述两个文件；
- 上游 init 的全部功能（`tailscale up` 偏好旗标、MagicDNS dnsmasq 条目、`network.tailscale`、
  子网路由、防火墙 `tszone`+forwarding、exit-node 桥接、enabled 语义）由 `tailscale_helper` 承接；
- daemon 生命周期：`helper` 需要时调 `/etc/init.d/tailscale start`（基座 init，可重复调用）；
  `enabled=0` 时由 helper `stop` 收口（基座 init 开机无条件拉起，`tailscale-quartz` START=95 在其后运行）。

## 3. 相对上游的改动清单

| 项 | 上游 v1.2.6 | 本包 | 理由 |
| :-- | :--- | :--- | :--- |
| init/config 载体 | 自带（与基座冲突） | 不带；boot 钩子新文件名 | 零文件重叠（§2） |
| 配置应用时机 | procd 实例 `tailscale up --reset "$@"`（每次重启全量重放） | `tailscale_helper apply`：`Running` → `tailscale set`（增量、不擦其他偏好）；`NeedsLogin` → `up --authkey`（或等交互登录） | `--reset` 会清掉未在 uci 中的偏好；set 更稳 |
| 幂等性 | 只增不减（如子网路由改短后残留） | 全部 reconcile（先清我方命名段再重建；比较后写） | 重复 apply 无漂移；缩配置可正确回退 |
| 回退 | stop 里 grep/索引推断要删的段 | 隐藏状态记录（`_ts_dns_suffix`/`_ts_lanwan_fwd`）驱动 cleanup | 离线（daemon 已停）也能清干净 |
| `enabled=0` | init 不启动（但**删 state/unbind**） | 停 daemon + 清胶水，**保留 state/身份**（unbind 走登出按钮） | 禁用≠解绑；下次启用免重登 |
| 自由 `flags` 直通 | UI 提供，原样拼进命令 | **移除**（改显式白名单项 `ssh`/`shields_up`） | 注入面/任意旗标 |
| `authkey` | UI 写 `authKey`、init 读 `authkey` → **实际断链** | 统一 `authkey`；密码掩码 + 明文警示 | 修 bug + 安全提示 |
| 值校验 | 无 | hostname/token/CIDR 字符集校验；非法值拒用并记 logd | 参数安全 |
| `config_path` 选项 | UI 可改（驱动 state 位置） | 移除（state 位置归基座 `state_file`） | 与基座 config 单一来源 |
| ACL | ip/logread/tailscale 三命令 exec + uci | 同款 + `tailscale_helper apply/cleanup` 白名单 | 最小新增面 |
| 联动 | 无 | `probes.d/tailscale.json` 投放（procd: tailscale；extras：`ip`=`tailscale ip -4`、`version`、`dns_name`/`backend_state`/`peers_online` 经 `tailscale_probe` 从 `tailscale status --json` 提取） | daemon 零重编可见（WP-4 §13 机制）；Dashboard Tailscale 卡消费 |

## 4. 与 QuartzWrt 的集成

- **主题**：三视图在 `luci-theme-quartz` 下逐页测试（复用 WP-2 `dev/vm-test/` 工具链）。
- **App 联动**：App 远程引导（W6.5）指到本页；App 应用页经快照 `services.tailscale` 显示状态。
- **Dashboard 联动（2026-10-19，IA v2）**：`TailscaleCard.vue` 读 `services.tailscale`；extras 由 `/usr/sbin/tailscale_probe` 提取（`dns_name`/`backend_state`/`peers_online`；无 jq 依赖，busybox sed/awk），`version` 取 `tailscale version` 首行。探针仍是声明式 `exec` + 固定参数，daemon 零改动。
- **默认集**：**不预装**（用户拍板）；经 App 引导或 `apk add`。

## 5. 验收（VM；真 tailnet 归真机阶段）

1. VM `apk add tailscale luci-app-tailscale`（VM 有外网；kmod-tun 依赖自动）；
2. 三视图逐页截图（`NeedsLogin` 态渲染；zh/en i18n）；
3. `tailscale login` 真实产生 auth URL（展示流验，不完成授权）；
4. `helper apply` 幂等核对：连续 apply×2（uci 无漂移、无重复监听）；改 `access`/`subnet_routes`/`accept_routes` 后核对防火墙/network/dnsmasq 变化；`enabled=0` → daemon 停 + 胶水净；
5. **authkey 链路**（可选，需用户提供一次性 key 或自建 headscale）：`up --authkey` 自动登录；
6. 联动：快照 `services.tailscale` 出现（daemon 侧零改动）。

## 6. 实施期发现（VM 实测，已修）

1. **busybox `flock` 不支持 `-w`**（usage: `flock [-sxun] FD`）——helper 初稿 `flock -w 30 9` 每次静默失败；
   改**阻塞式 `flock 9`**（默认独占+阻塞，锁随进程退出自动释放）。
2. **LuCI `fs.exec`（cgi-exec）的 ACL 判定基于 realpath**：`/sbin/logread` 是符号链接
   （→ `/usr/libexec/logread-ubox`），只授文本路径的 acl.d 会被 403 "Access to command denied by ACL"
   ——与 rpcd `file.read` 的 realpath 二次校验（WORKPLAN 坑位 #25）同族；acl.d 需同时含解析后路径。
   （`tailscale status --json` 本身是真实路径，故未踩。）
3. **uci 对不存在的节 set 选项 → `Invalid argument`（不会自建节）**：`network` 胶水改写自上游时
   漏了 `uci set network.tailscale=interface` 建节动作，5 条 set 全部静默失败（仅 stderr 有
   "uci: Invalid argument"，主流程照走）——VM Running 态实测抓到；修复=先建命名节再写选项。
   （与坑位 #27 的 `uci add` 类型陷阱同族，均为"uci 静默失败"家族。）
4. **exit-node 桥接回退改进**：上游仅在退出时清理 `.enabled`，`firewall.@defaults[0].forward=REJECT`
   遗留不恢复；本包用隐藏状态记录原值并在退出/cleanup 时恢复（§3 表已含）。
5. **MagicDNS 胶水修正（#36，2026-10-14，三件套）**：原实现写 dnsmasq `address='/<suffix>/100.100.100.100'`
   ——`address=` 语义是**直接应答**该 IP：LAN 客户端解析 `*.ts.net` 得到 100.100.100.100（解析器地址
   本身、不可达；WP-6 实测发现）。修正（VM A/B 对照实测，28/28，证据
   `dev/shots/vm/fix36-magicdns-e2e-20261014.log`，脚本 `dev/fix36-magicdns-test.sh`）：
   - `server='/<suffix>/100.100.100.100'`（**转发**到 tailscale 解析器）；
   - **`rebind_domain='/<suffix>/'` 豁免**：tailnet 应答属 CGNAT 段（100.64/10），基座 dnsmasq 默认
     `rebind_protection=1`（`--stop-dns-rebind`）会**静默丢弃**转发所得应答（客户端收不到任何应答；
     未开 log-queries 时连告警都不打）——仅加 `server=` 时 LAN 端解析失败；旧 `address=` 因是本机应答
     不走上游、恰好掩盖此坑；
   - 迁移/清理：reconcile 清除旧版 `address=` 残留；cleanup 对 `server=`/`address=`/`rebind_domain`
     三形态全清（零残留不变量；`del_list` 一次清全部重复值）。
   另修一处 uci 脚本陷阱：**`uci -q get` 对多值列表输出为单行空格连接**，原 `grep -qxF` 整行匹配在
   多值时失配（会导致漏迁移/漏清理/重复添加）→ 新增 `uci_list_has()`（按空格拆行后整行匹配）统一
   列表成员判定（网络胶水的 ip6addr/ports 同受益）。发行 `1.3.0-r2`（apk 同版本不可升级，须 bump）。

## 7. 变更记录

*v0.1 2026-10-13 —— 定案：架构切分（daemon 吃基座/功能归 helper）、安全收紧清单、验收路径；用户按推荐拍板（版本 1.3.0 血缘 / 保留 enabled / 保留 authkey 掩码 / 不预装 / WP-10 立项）。*
*v0.1.1 2026-10-13 —— 实施与 VM 验收：见 §6 两项修复；验收结果（三页渲染/菜单/日志 17KB 真日志/接口真数据/enabled 语义/幂等/真实 auth URL/probe 联动）见 WORKPLAN WP-10 行。*
*v0.1.2 2026-10-13 —— **Running 态胶水验收（用户提供一次性 auth key）**：登录成功（节点 `quartzwrt-vm`，真 IP 100.118.170.8）；network/防火墙 zone+forwarding/MagicDNS dnsmasq 条目全部 reconcile 正确；cleanup↔apply 往返干净（daemon/登录保持）；probe 取到真实 tailnet IP（`services.tailscale.ip`）；子网路由分支实测（peer 宣告 10.0.0.0/24：创建 `network.ts_subnet1` + 真路由安装；**缩配置 reconcile 清除**——上游只增不减的缺陷点）；追加 §6 两项（uci 静默失败家族 #3；exit-node 回退改进 #4）。exit-node 桥接因 tailnet 内无 exit-node peer 未做端到端（回退逻辑已按 #4 实现）。authkey 用后即从 uci 清除。*
*v0.1.3 2026-10-14 —— **#36 修复（address=→server= + rebind_domain 豁免 + uci_list_has）**：VM A/B/迁移/幂等/零残留全验证（28/28 PASS，证据 `dev/shots/vm/fix36-magicdns-e2e-20261014.log`）；`PKG_RELEASE=2`（同版本 apk 不可升级）。*
*v0.1.4 2026-10-19 —— **Dashboard Tailscale 卡探针 extras（IA v2 R8）**：新增 `/usr/sbin/tailscale_probe`（`dns_name`/`backend_state`/`peers_online`，从 `tailscale status --json` 定向提取，无 jq）；`probes.d/tailscale.json` 增 `version`/`dns_name`/`backend_state`/`peers_online` 四项（exec + 固定参数 + cache）；daemon 零改动。本机以假 JSON fixture 验证三个提取值（dns 去尾点 / Running / peer 计数），真 tailnet 字段待真机复核。*
