# quartz-daemon 聚合 API 契约（冻结版 v1）

**状态**: **冻结**（2026-10-12，用户拍板）——本文是 WP-3 与 WP-4 之间的唯一接口依据
**维护**: WP-3（`luci-app-dashboard`）　**实现**: WP-4（`quartz-daemon`）　**消费方**: WP-3 Dashboard、WP-5/App（HTTP 通道）
**设计依据**: `docs/DESIGN.md` §3 / §6.2（增长规则）／WORKPLAN §3 WP-3/WP-4
**变更流程**: **加法优先**——新增可选字段或新节**不升版**；字段语义/类型变更、删除、必备性变化**升 `v`**；任何改动两侧（WP-3/WP-4）同步改版号并在 WORKPLAN 记录。

---

## 1. 通道与交付方式

| 通道 | 位置 | 机制 | 消费方 |
| :--- | :--- | :--- | :--- |
| 文件（Dashboard 主通路） | `/var/run/quartz/status.json` | daemon **原子写**（临时文件 + `rename`），权限 0644；浏览器经 rpcd `file.read`（LuCI `fs.read`）读取，注册会话鉴权 + 路径级 ACL | WP-3 |
| HTTP | `GET /api/v1/status`（同一 payload） | 监听与认证由 WP-5 定义（当前计划 127.0.0.1） | WP-5 / App |

- **采集周期**：默认 1s（2026-12-05 用户指令统一 1 秒；uci 归 WP-4 定义，范围 1–300）；`interval` 字段必须与实际周期一致。
- **上限（硬约束）**：整文件 **≤32KB**；`clients.items` **≤32** 条；`net.series` 每数组 **≤120** 点（1s × 120 = 2 分钟窗口）。
- **新鲜度预期**：文件内容滞后 ≤ `interval` + 写耗时；Dashboard 轮询 **1s**（2026-12-05 起，见 §5）。

## 2. 顶层结构

| 字段 | 类型 | 可空 | 说明 |
| :--- | :--- | :--- | :--- |
| `v` | int | 否 | 契约版本。当前 `1` |
| `ts` | int | 否 | 采样时刻（epoch 秒） |
| `interval` | int | 否 | 采集周期（秒）；`net.series.step` 应等于它 |
| `collect_ms` | int | 是 | 本次采集耗时（毫秒，自诊断用） |
| `host` | object | **否** | §3.1（必备节） |
| `system` | object | **否** | §3.2（必备节） |
| `net` | object | **否** | §3.3（必备节） |
| `docker` | object | 是 | §3.4；整节 `null` = 不可用；`available=false` = 未安装（卡片隐藏） |
| `clients` | object | 是 | §3.5 |
| `services` | object | 是 | §3.6（**开放映射**，键 = 服务/包 id） |
| `bandix` | object | 是 | §3.7（WP-8 bridge 链路，慢刷 10s）；整节缺失 = 上游不可用（errors 记一条）；`available=false` = 未装/未开（卡片隐藏） |
| `cellular` | object | 是 | §3.9（W6.12 蜂窝轮，慢刷 10s）；整节缺失 = 采集异常；`available=false` = 未装 qmodem/无模组（tab 与卡片一起隐藏） |
| `battery` | object | 是 | §3.10（2026-11-09 加法，Photonicat 电池轮）；`available=false` = 无电池/pcat-mgr 未运行 → 电池卡隐藏 |
| `fan` | object | 是 | §3.11（2026-12-26 加法，风扇控制 2.3+）；整节缺失 = 未安装 fancontrol → 卡片隐藏；`available=false` 语义保留给未来 |
| `errors` | array\<string\> | 否（可为空数组） | 采集失败项，机器可读短串，如 `"docker: socket unavailable"` |

## 3. 各节字段

### 3.1 `host`（必备）

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `hostname` | string | 主机名 |
| `model` | string | 型号/设备描述（如 `FriendlyElec NanoPi R4S`） |
| `release` | string | 发行版标识（如 `QuartzWrt 1.0.0 (ImmortalWrt 25.12)`） |
| `kernel` | string | 内核版本 |
| `uptime` | int | 运行时长（秒） |

### 3.2 `system`（必备）

| 字段 | 类型 | 单位 | 说明 |
| :--- | :--- | :--- | :--- |
| `load` | array[3] of number | — | 1/5/15 分钟负载 |
| `cpu_pct` | number | % | 上次采样以来的 CPU 占用（0–100，一位小数） |
| `mem` / `swap` / `rootfs` | object | 字节 | `{ total, used, pct }`；`pct` 0–100 一位小数；`total=0` 表示未启用（如 swap） |
| `temp_c` | number\|null | °C | 无温度传感器时 `null` |
| `cpu_model` | string（可选） | — | `/proc/cpuinfo` 型号串；缺失时省略 |
| `cores` | int（可选） | — | 逻辑核数（`runtime.NumCPU()`） |
| `cpu_mhz` / `cpu_max_mhz` | int（可选） | MHz | 各核当前频率均值 / 最大频率；无 cpufreq 的平台省略 |
| `procs` | int（可选） | — | 进程总数（`/proc/loadavg` 第 4 段斜杠后的值） |

> 2026-10-19 加法：系统卡补充 CPU 摘要与进程数，全部可选，旧消费方忽略即可。

### 3.3 `net`（必备）

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `wan.up` | bool | 在线状态 |
| `wan.ifname` / `wan.proto` / `wan.ipv4` | string | 接口名 / 协议 / IPv4（无地址时可为空串）；`proto` 优先取默认路由接口（`l3_device` 匹配），其次名为 `wan` 的接口 |
| `wan.cellular` | bool\|省略 | 默认路由由蜂窝模组数据面承载（`wwan*` 或与 `cellular.modems[].network` 一致，FM350 为 `eth2`）；2026-12-11 加法，前端据此标"蜂窝"而非有线 WAN |
| `wan.ipv6` | string\|省略 | 首个**公网 GUA**（跳过 fe80/ULA/temporary/deprecated；2026-10-19 加法，IA v2 D9′）；无 GUA 时省略 |
| `wan.rx_bps` / `wan.tx_bps` | int | 瞬时速率（字节/秒，按 `interval` 窗口计） |
| `series` | object | 可空。`{ step, rx[], tx[] }`：环形缓冲，各 ≤120 点，`step` 秒/点；缺失时前端自累积（§5） |

### 3.4 `docker`（可空；2026-10-19 增补信息字段）

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `available` | bool | `false` = 未安装 dockerd → Dashboard 隐藏整卡 |
| `running` / `total` / `images` | int | 运行容器 / 容器总数 / 镜像数 |
| `unhealthy` | array\<string\> | 非健康容器名（≤8 个，超出截断） |
| `version` / `driver` / `root_dir` | string（可选） | Engine ServerVersion / 存储驱动 / Docker Root Dir |
| `cpus` / `mem_total` | int / int64（可选） | 节点 CPU 数 / 内存（字节） |
| `networks` / `volumes` | int（可选） | 网络数 / 卷数 |
| `containers` | array（可选） | 容器摘要 **≤8**：`{name,image,state,status}`；运行中优先、其次按 name 排序 |

> 2026-10-19 加法：新增字段全部可选，旧消费方忽略即可；数据来自 Docker HTTP API `/info`、`/networks`、`/volumes` 与 `/containers/json`，卡片仍不自行取数。

### 3.5 `clients`（可空）

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `total` | int | 在线设备总数（可大于 `items` 长度） |
| `items` | array | **≤32 条**，按 `last_seen` 降序；每条 `{ mac, ip, host, iface, last_seen }`（`host` 可为空串，`last_seen` 为 epoch 秒） |

### 3.6 `services`（可空，开放映射）

- 键 = 服务/包 id（如 `openclash`、`passwall`、`dockerd`、`ddns`、`bandix`、`tailscale`）；值为 `{ "running": bool, "enabled"?: bool, ... }`，其余字段由该服务自定义（如 `openclash.core`、`openclash.core_update`）。
- `enabled`（可选，2026-12-05 加法）：服务是否"应当运行"（描述文件 `enabled` 探针：uci 开关或 rc.d 自启）。`false` + `running:false` = 用户手动停用，**不是异常**；缺失 = 无法判定（消费方按"应运行"处理）。
- 新增服务状态 = **新增键**，不改契约版本（§6.2 加法优先）。
- 消费者义务：未知键/未知字段忽略；值为 `null` 视为不可用。

### 3.7 `bandix`（可空；慢刷 10s；2026-10-17 加法，WP-8 bridge 链路）

数据面经 Bridge 契约 `quartz.bandix`（daemon 不直连核心 8686）。字段语义与网页逐字段同源。

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `available` | bool | `false` = 未装 bridge/bandix、未开 traffic 模块、或上游返回空设备表（核心不可达被 `luci.bandix` 伪造成 `{d:[]}`——正常态至少路由器自身在列）→ Dashboard 隐藏整卡（其余字段省略） |
| `devices` / `online` | int | bandix 设备表总数 / 在线数（`last` 在 `bandix.traffic.offline_timeout` 内，判据同上游状态页） |
| `wan` | object | `{ rx_bps, tx_bps }`：设备侧 WAN 速率合计（Byte/s，= Σ `w_rx_r`/`w_tx_r`）。**内置卡片与 App 不再展示**（与网络卡的接口级吞吐重复，2026-10-17 用户指令）；字段保留供消费方自定义展示/诊断 |
| `limits` | object\|省略 | **总体限速策略摘要**：`{ default_rx_bps, default_tx_bps, whitelist_enabled, whitelist_count?, schedule_count?, quota_count? }`（来源 `quartz.bandix limits` 聚合；拉取失败时省略） |
| `top` | array | **≤8 条**，按累计 `t_rx_b+t_tx_b` 降序；每条 `{ mac, host, ip, rx_b, tx_b, pct, rx_r, tx_r, wl?, sch?, q? }`——`pct`=占全部设备累计流量比（1 位小数）；`rx_r/tx_r`=该设备 WAN 速率（Byte/s，与网页设备表 WAN 列同源）；`wl`=白名单（豁免限速）、`sch`=时段限速规则条数、`q`=有配额（三者叠加，展示按 白名单>限速>配额 优先级取首个） |
| `conn` | object\|省略 | `{ total, tcp, udp }`；connections 模块未启用/上游不可用时省略 |
| `dns` | object\|省略 | `{ queries }`；dns 模块未启用/上游不可用时省略 |

- 整节缺失（`null`）= 上游暂不可用，`errors` 记 `"bandix: …"`；下轮自动重试。
- 消费方义务：`available !== true` 或整节缺失 → 不渲染卡片。
- *2026-12-05 注（不升版）*：`top`/`devices`/`online` **包含路由器自身**（上游设备表 `conn=router`，daemon 不转发该字段）。需要「仅客户端」口径的消费方在界面侧识别（Dashboard 按「LuCI 访问地址 = 行 IP」或「host 首段 = host.hostname」判定并从表格/计数中剔除）。

### 3.9 `cellular`（可空；慢刷 10s；2026-10-18 加法，W6.12 蜂窝轮）

数据面 = ubus 对象 `qmodem`（第三方插件 qmodem 的 rpcd 接口，**与网页端同一数据源**）；本节 10s 采集周期与上游 `try_cache`（10s）同拍，命中缓存不放大 AT 压力。**敏感值（IMEI/IMSI/ICCID/短信内容）不进本节**——属页面级读（app-api 转发读条目）。

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `available` | bool | `false` = 未装 qmodem / 无 `modem-device` section / 全部模组读取失败 → **蜂窝 tab 与三处卡片一起隐藏**（与 bandix 条件卡同款语义，无 errors） |
| `updated` | int | 本节采样时刻（epoch 秒） |
| `capabilities` | object | 端级能力：`{at, sms, sim_switch, stats, temp}`（任一模组具备即为真，用于 tab 内入口显隐） |
| `modems` | array | **≤4 条**；元素见下 |
| `errors` | array\<string\> | 节内**必需**方法失败串（`cellular: <section>.<method> failed`）与关键字段缺失提示（`… .signal missing (upstream key drift?)`）；**尽力方法**（设置回显/能力声明）失败与模组整体无数据（已拔出）**不算错误** |

`modems[]` 元素：

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` / `model` / `vendor` / `firmware` | string | uci section（`qmodem.<id>`）与上游 `base_info` 条目（型号/厂商/固件） |
| `temp_c` | number\|省略 | 模组温度（`base_info.temperature`，去单位） |
| `registered` / `operator` / `network_mode` | bool / string / string | 注册态（`get_current_band.status=="ok"`，无该能力时回退"拨号在跑"）/ 运营商（`ISP`，优先 `network_info`，缺失时回退 `sim_info.ISP`，如 `46001`）/ 归一化模式（`EN-DC → 5G NSA`） |
| `at_port` / `voltage_mv` / `connect_status` | string / int / string（可选） | qmodem 首页 Base Information：AT 端口、电压（mV）、连接状态（2026-10-19 加法） |
| `network` | string（可选） | qmodem 数据接口（`uci qmodem.<section>.network`，如 `eth2`）；用于判定默认路由是否为蜂窝上行（2026-12-11 加法） |
| `network_type` / `cqi_ul` / `cqi_dl` / `ambr_ul` / `ambr_dl` | string / int×4（可选） | qmodem 首页 Network Information：网络类型（如 `TDD NR5G`）、CQI 上行/下行、AMBR 上行/下行（2026-10-19 加法） |
| `cell_info` | object（可选） | qmodem 首页 Cell Information（单服务小区）：`{network_mode,duplex,mcc,mnc,tac,cell_id,pci,arfcn,band,ul_bandwidth,dl_bandwidth,scs}`；PCI/ARFCN/带宽优先取 `get_current_band` 补齐（2026-10-19 加法） |
| `signal` | object\|省略 | `{rsrp, rsrq, sinr, rssi, quality_pct, series}`——四指标取上游 `progress_bar` 条目的值；`quality_pct` 用**同一条目的 min/max** 归一并 clamp 0–100（无标尺时回退 RSRP -140…-44）；`series{step,rsrp[]}` = **daemon 侧累积**的 RSRP 环形（≤60 点，10s/点 → 10 分钟窗口，三端同源曲线） |
| `serving_cells` | array\|省略 | **≤4 条**，源自 `get_current_band.cells`：`{role, rat, band, channel, channel_type, pci, dl_bandwidth, ul_bandwidth, scs}` |
| `dial` | object\|省略 | `{running, ipv4?, rx_bps?, tx_bps?}`；`running` 由上游**字符串布尔** `"true"/"false"` 归一；速率字符串（`"18.2 MB/s"`/`"150 Mbps"`）解析为 Byte/s（bit/byte 按大小写区分）。**2026-12-05 起**：`net.wan.cellular` 为 true（`wwan*` 或 qmodem 数据接口，如 FM350 的 `eth2`）且仅单模组时，`rx_bps/tx_bps` 由快车道（1s）用接口计数器覆盖、`ipv4` 缺失时回填 WAN IPv4——不含 AT；其余 AT 字段仍 10s |
| `traffic` | object\|省略 | `{available, updated_at, rx_bytes, tx_bytes, reset{enabled,type,hour,day}}`；**宿主视角**：`rx_bytes`=下行、`tx_bytes`=上行。`available=false` = 本模组不支持统计（上游 generic 桩恒 `0`）→ 消费方**不得展示 0 值**。Quectel/QGDNRCNT 上游为模组视角（`total_rx≈宿主上行`），daemon 已交换归一 |
| `sim` | object\|省略 | `{status, slot, switchable, isp?}`；`switchable` 来自 `get_sim_switch_capabilities.supportSwitch`（字符串 `"0"/"1"`）；`isp` = `sim_info.ISP`（如 `46001`；2026-10-19 加法）。存储容量、未读数、IMEI/IMSI/ICCID **不在本节**（页面级读/敏感值） |
| `settings` | object\|省略 | `{usb_mode?, prefer?, lockband[]?}` 当前设置回显（尽力取，取不到即省略）。**语义**（读上游源码核实）：`usb_mode` = `get_mode` 的 **USB 拨号模式**（qmi/ecm/mbim/rndis/ncm，AT+QCFG="usbnet"）——**不是** 5G/4G 网络模式；`get_mode` 的对象形态（`{"mode":{"qmi":"1",...}}`）已解析为字符串；网络偏好在 `prefer`（`get_network_prefer` 的 3G/4G/5G 标志位归一，如 `"4G+5G"`）；`lockband` 为条目串（如 `"NR:41,78,79"`） |
| `usb_speed_mbps` / `usb_version` | int / string（可选） | USB 链路速率（Mbps）与版本（如 `5000` / `"3.20"`），来自 `qmodem.<id>.path` 的 sysfs `speed`/`version`；PCIe 模组或无 sysfs 时省略（2026-10-21 加法） |
| `capabilities` | object | 单模组能力：`{at, sms, sim_switch, stats, current_band, temp}`——不支持项由消费方**灰显并注明原因** |

- 整节缺失（`null`）= 慢刷异常（errors 记一条）；`available=false` 时除 `available` 外字段省略。
- 消费方义务：`available !== true` 或整节缺失 → 不渲染卡片/不显示 tab；`traffic.available !== true` → 不显示流量数值。

### 3.8 `errors`

- 机器可读短串数组，建议格式 `"<组件>: <原因>"`。消费方以弱化提示展示，不做解析。

### 3.10 `battery`（可空；2026-11-09 加法，Photonicat 电池轮）

数据源：Photonicat 一代的 `pcat-mgr` 通过 FUSE 暴露的
`/sys/class/power_supply/pcat-battery` 与 `/sys/class/power_supply/pcat-charger`
（与 `luci-mod-battstatus` 的 rpcd 同源）。无 pcat-mgr/无电池时
`available=false`，消费方隐藏电池卡；本节为可选加法，不升契约版本。

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `available` | bool | `true` = `pcat-battery` 与 `pcat-charger` 均可读；`false` = 无电池/服务未运行 |
| `present` | bool | 电池在位（`pcat-battery/present`） |
| `charger_online` | bool | 充电器在线（`pcat-charger/online`） |
| `capacity` | int | 电量百分比 0–100（`pcat-battery/capacity`） |
| `status` | string | `Full` / `Charging` / `Discharging` / `Unknown`（上游英文枚举，展示层本地化） |
| `voltage_mv` | int | 电池电压（mV；由 sysfs `voltage_now` µV 换算） |
| `energy_now_wh` | number | 当前能量（Wh，1 位小数；由 `energy_now` µWh 换算） |
| `energy_full_wh` | number | 满电能量（Wh，1 位小数；由 `energy_full` µWh 换算） |
| `technology` | string（可选） | 电池化学，如 `Li-ion` |
| `manufacturer` | string（可选） | 厂商，如 `Ariaboard` |

- `available=false` 时除 `available` 外的字段可为零值/空串，消费方不得据此展示数值。
- 消费方义务：`available !== true` 或整节缺失 → 不渲染电池卡。

### 3.11 `fan`（可空；2026-12-26 加法，风扇控制 2.3+）

数据源：`/etc/config/fancontrol`（UCI 导出文件，读取 `enabled`、曲线与 `interval`）+
`/var/run/fancontrol.status.json`（fancontrol 守护进程原子写入的结构化运行态）。纯文件读，
daemon 不执行 ubus/AT；未安装 fancontrol（无配置文件）→ 整节省略；配置存在但运行态文件
缺失/过期（`ts` 超过 `3×interval+10s`）→ `running=false`、`status="not-running"`，不记
`errors`。本节为可选加法，不升契约版本。

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `available` | bool | `true` = 检测到 `/etc/config/fancontrol`；消费方以 `available === true` 作为卡片显示条件 |
| `enabled` | bool | 配置中的 `fancontrol.settings.enabled` |
| `running` | bool | 守护进程运行态文件新鲜且有效（`enabled=false` 时恒为 false） |
| `status` | string | `running` / `standby` / `failsafe` / `disabled` / `not-running`（展示层负责本地化） |
| `pwm` | int（可选） | 当前 PWM 输出（0–255）；仅 `running=true` 时出现 |
| `pwm_max` | int（可选） | PWM 满量程（当前为 255） |
| `pwm_pct` | number（可选） | `pwm/pwm_max` 百分比（0–100，1 位小数）；缺省时可由 `pwm/pwm_max` 计算 |
| `rpm` | int（可选） | 实测转速；无转速反馈时省略 |
| `temp_c` | number（可选） | 当前有效温度（所选来源最高温，°C）；保护态/待机无读数时省略 |
| `driving_source` | string（可选） | 当前最高温来源 id（`cpu` / `wifi:…` / `modem:…`） |
| `fault` | string（可选） | 故障码（当前仅 `no-temperature-source`，`status="failsafe"` 时出现） |
| `sensors` | array（可选，≤8） | 传感器摘要：`{id, kind, name, temp_c?, selected, available, driving?}`；`kind` 为 `cpu`/`wifi`/`modem`/`unknown`；`temp_c` 缺失/不可用时省略 |
| `curve` | object（可选） | 当前曲线摘要：`{start_c, full_c, hysteresis, start_pwm?, max_pwm?}`；`start_pwm`/`max_pwm` 来自运行态，用于迷你曲线 |

- 消费方义务：`fan` 缺失或 `fan.available !== true` → 不渲染卡片；`running=false` 时区分
  `enabled=false`（已停用）与 `enabled=true`（已启用但服务未运行）；`status="failsafe"`
  按告警展示但不得用红色铺底；`sensors` 为空时不得伪造读数。
- `fan` 节不进入 `errors[]`：未安装/服务停用/运行态过期均属正常状态。

## 4. 完整示例（基准，同时见 `dev/mock/status.json`）

```json
{
  "v": 1, "ts": 1760000000, "interval": 2, "collect_ms": 12,
  "host": { "hostname": "QuartzWrt-R4S", "model": "FriendlyElec NanoPi R4S",
            "release": "QuartzWrt 1.0.0 (ImmortalWrt 25.12)", "kernel": "6.6.94", "uptime": 306120 },
  "system": {
    "load": [0.42, 0.31, 0.25], "cpu_pct": 7.8,
    "mem":    { "total": 4294967296, "used": 1374389535, "pct": 32.0 },
    "swap":   { "total": 0, "used": 0, "pct": 0 },
    "rootfs": { "total": 1073741824, "used": 402653184, "pct": 37.5 },
    "temp_c": 46.5
  },
  "net": {
    "wan": { "up": true, "ifname": "eth0", "proto": "dhcp", "ipv4": "100.64.7.23",
             "rx_bps": 1312000, "tx_bps": 343000 },
    "series": { "step": 2, "rx": [0], "tx": [0] }
  },
  "battery": {
    "available": true, "present": true, "charger_online": true,
    "capacity": 82, "status": "Charging", "voltage_mv": 3980,
    "energy_now_wh": 21.2, "energy_full_wh": 25.9,
    "technology": "Li-ion", "manufacturer": "Ariaboard"
  },
  "docker": { "available": true, "running": 3, "total": 5, "images": 7, "unhealthy": ["nextcloud"] },
  "clients": { "total": 12, "items": [
    { "mac": "00:11:32:7d:55:60", "ip": "192.168.1.10", "host": "NAS", "iface": "br-lan", "last_seen": 1760000000 }
  ]},
  "services": {
    "openclash": { "running": true, "core": "mihomo 1.19.2", "core_update": "1.19.4" },
    "dockerd":   { "running": true }
  },
  "bandix": {
    "available": true, "devices": 12, "online": 9,
    "wan": { "rx_bps": 3481600, "tx_bps": 522240 },
    "top": [
      { "mac": "00:11:32:7d:55:60", "host": "NAS",    "ip": "192.168.1.10", "rx_b": 823456789, "tx_b": 123456789, "pct": 38.6 },
      { "mac": "aa:bb:cc:dd:ee:ff", "host": "laptop", "ip": "192.168.1.20", "rx_b": 456789012, "tx_b": 78901234,  "pct": 21.9 },
      { "mac": "11:22:33:44:55:66", "host": "phone",  "ip": "192.168.1.30", "rx_b": 234567890, "tx_b": 45678901,  "pct": 11.4 }
    ],
    "conn": { "total": 128, "tcp": 96, "udp": 32 },
    "dns": { "queries": 45231 }
  },
  "errors": []
}
```

## 5. 消费者义务（WP-3/WP-5）

1. **只读**：不写快照、不触发采集（v1；写操作走 WP-5 的 rpcd API）。
2. **降级四态**（DESIGN.md §2.2）：文件缺失 → "采集器未运行"；解析失败 → "数据损坏"；节/叶字段为 `null` → 卡内"不可用/—"；`errors[]` → 卡角弱化提示。任何情况不白屏。
3. **未知容忍**：忽略未知字段/未知节；未知 `v` 显示"客户端需升级"提示。老前端对新版 daemon 不得报错。
4. **轮询**：默认 5s；`document.hidden` 时**不取数**（LuCI `Poll` 自身不判断可见性——壳层自行实现），恢复可见时立即补取一次。
5. **series 缺失**时：前端自行从轮询累积（开页后逐点成形），不报错。
6. **battery 可选**：`battery.available !== true` 或整节缺失 → 不渲染电池卡；`status` 为上游英文枚举，展示层负责本地化。

## 6. 生产者义务（WP-4）

1. **原子写**：临时文件 + `rename`；权限 0644；路径固定 `/var/run/quartz/status.json`。
2. **单节失败不中断**：该节置 `null`（或叶片字段置 `null`），`errors` 记一条；其余节照常。
3. **上限自守**：≤32KB / `clients.items` ≤32 / `series` ≤120（超出时截断，不超发）。
4. **字段一致**：`interval`、`series.step` 与实际采集周期一致；`ts` 为采样完成时刻。
5. **契约只增**：改契约走 §0 的变更流程并同步 `dev/mock/` 基准样例。
6. **battery 采集失败不阻塞**：pcat-mgr 未运行/节点缺失时输出 `available=false`，不记 `errors`（属正常无电池态）。

---

*变更记录：2026-10-12 v1 冻结（用户拍板；自 `luci-app-dashboard/docs/DESIGN.md` §3 草案转正，`collect_ms` 提升为顶层字段）。*
*2026-10-17 加法（不升版）：新增可选节 `bandix`（§3.7，WP-8 bridge 链路 P2——daemon 慢刷经 `quartz.bandix`；`available` 隐藏谓词 + `top ≤8`；`errors` 顺延为 §3.8）；§4 示例与 `dev/mock/` 同步。*
*2026-10-18 加法三（W6.12 蜂窝轮，IA v2 定案）：新增可选节 `cellular`（§3.9——qmodem 读面经 daemon 慢车道，三端〔Dashboard 卡 / App 概览卡 / App 蜂窝 tab〕同源；含 daemon 侧累积的 RSRP 环形序列 `signal.series`）；`errors` 顺延为 §3.8、`cellular` 为 §3.9。*
*2026-10-17 加法二（限速策略轮，用户指令）：`bandix.limits`（总体限速策略摘要）+ `top[]` 增 `rx_r/tx_r/wl/sch/q`；`wan` 保留但内置卡片/App 不再展示（与网络卡重复）。*
*2026-11-09 加法（不升版）：新增可选节 `battery`（§3.10，Photonicat 一代 pcat-mgr/FUSE 电池数据；`available` 隐藏谓词）；§4 示例与 `dev/mock/` 同步。*

*2026-12-05 加法四（用户指令，不升版）：`interval` 默认 2s→**1s**、`net.series` 上限 60→**120** 点（保持 2 分钟窗口）；`services.<id>.enabled`（可选）标注手动停用，避免 "停用" 被消费方误报为异常；dashboard 轮询 5s→1s。*

*2026-12-05 加法五（不升版）：`cellular.modems[].dial` 的速率/IPv4 在默认路由为 `wwan*`（单模组）时随快车道 1s 刷新（接口计数器，不发 AT）；信号/服务小区/流量/SIM 等 AT 字段保持 10s 慢车道。dashboard 蜂窝卡移除 RSRP 折线图（`signal.series` 保留给 App）。*
*2026-12-11 加法六（不升版）：`wan.cellular`（默认路由是否由模组数据面承载；FM350 走 `eth2` 而非 `wwan*`）+ `cellular.modems[].network`；`dial` 快车道覆盖改以 `wan.cellular` 为准；`wan.proto` 改为默认路由接口优先（modem 拨号时不再取备用 wan 的 dhcp）。dashboard 上行卡据此把蜂窝标为「主上行」。*
*2026-12-26 加法七（不升版）：新增可选节 `fan`（§3.11，fancontrol 2.3+ 的 `/var/run/fancontrol.status.json` + UCI 配置，纯文件读）；含 `status/pwm/rpm/temp_c/driving_source/sensors/curve`，`fan.sensors ≤ 8`；Dashboard 新增全宽「温度与风扇」条件卡，`dev/mock/status.json` 已同步。*
