# luci-app-quartzmodem (0.2.2)

QuartzWrt 的 5G/LTE 模组 LuCI 前端，用来接替 `luci-app-qmodem-next` 的网页位置。
数据只来自 `quartz-modem-api` 适配层（ubus `quartz-modem-api`），前端不直接散调 qmodem。

## 已实现范围（M1 + M2 + M3 + M4a + M4b + M4c + 邻区/锁小区）

- 全局壳：页内工具栏（模组选择/刷新）、状态条、6 段页签；模组选择显示实际型号（snapshot 精确型号优先，Info 回退 UCI `name`）。
- 概览：左右两区状态甲板（左：运营商 logo/名称/PLMN、RSRP 大字 + dashboard 同款 5 段信号表、速率、SINR·RSRQ·RSSI·CQI/AMBR 微指标、band chips；右：RSRP 曲线）、KPI、服务小区/CA、流量、SIM、设备。
- 连接（M2）：拨号状态 + 连接/断开/重新拨号（确认弹窗）；APN/PDP/认证/用户名/密码/PIN/DNS/metric/强制 APN/ubus 表单；网络偏好 3G/4G/5G 复选。
- 信号：实时指标 + 曲线、质量档位、服务小区表；邻区测量（显式扫描/本区/同频/异频/异系统/填入锁定表单）；频段锁定面板（UMTS/LTE/NR 分组、全选/应用、二次确认）；小区锁定（RAT/PCI/ARFCN/Band/SCS/开机自动锁定、当前状态、解除锁定）。
- 短信（M3）：会话列表 + 对话气泡、未读标记、打开会话标已读、写信弹窗 + 发送二次确认、单条/整会话删除、同步按钮、SIM 存储用量/模式。
- SIM（M3/M4c）：SIM 状态/槽位/运营商 + 短信存储容量 + 槽位切换（断网重拨确认）。
- 系统（M4a/M4b/M4c）：设备信息（IMEI 服务端掩码）、DNS/禁用功能/重启能力、AT 控制台（任意命令/高危确认）、拨号日志、软/硬重启、IMEI 修改、模组扫描/可用设备/移除。
- 轮询：5s，页面隐藏暂停；数据新鲜度 30s/60s 分级提示；空态/错误态/加载骨架。
- 响应式：主题侧栏内全宽内容；≤600px 表格卡片化、6 页签单行、表单单列、短信单栏、主操作 ≥40px。

## 构建

```bash
# 1) 前端（产物已提交；改源码后重跑）
cd frontend
pnpm install            # 或 node_modules 链接到 luci-app-dashboard/frontend/node_modules
cd ../dev && ./build.sh # 构建 + 体积断言 + 回写壳层 BUILD 哈希

# 2) 单包编译（在 Builder 构建树内；把 luci-app-quartzmodem 与 utils/quartz-modem-api 复制到 package/）
env PATH="/path/to/build/staging_dir/host/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin" \
  make package/quartz-modem-api/compile package/luci-app-quartzmodem/compile -j1
```

- 前端产物：`root/www/luci-static/resources/quartzmodem/{app.js,app.css}`（提交入库；放 `root/www/` 绕开 csstidy）。
- 壳层：`root/www/luci-static/resources/view/quartzmodem/app.js`（手写，注入产物 + RPC host）。
- 预算：app.js gzip ≤150KB、app.css ≤30KB（当前约 57.7KiB / 4.5KiB，raw 173.9KiB / 23.0KiB）。
- `frontend/node_modules/` 已在 `.gitignore`；构建脚本不会把它带进包。

## 数据与 ACL

- 依赖 `quartz-modem-api`（`utils/quartz-modem-api/`）与 qmodem core。
- ACL：`root/usr/share/rpcd/acl.d/luci-app-quartzmodem.json`：
  - read：`info/snapshot/signal/neighbor_get/config_get/lockband_get/sms_list/sms_storage_get/sms_config_get/sms_modems/diag_get/dial_log/at_cfg/sim_slots/modems_available`；
  - write：`config_set/dial/network_set/lockband_set/cell_lock_set/cell_unlock/sms_sync/sms_send/sms_delete/sms_mark_read/dial_log_clear/at_send/reboot/imei_set/network_restart/sim_set_slot/modems_scan/modem_remove`。
- 菜单：`admin/modem/qmodem`（沿用 qmodem-next 的路由），构建菜单 `2. Advanced`。
- 包与 `luci-app-qmodem-next` 通过 `qmodem-luci-ui` 提供关系互斥（apk 会报 conflicts）；
  **安装前先移除 qmodem-next**，qmodem core/qmodem-smsd 保持不动。

## M2 写入面

- `config_get` 读 `uci show qmodem` + `get_network_prefer`；密码/PIN 只返回 `password_set/pin_set`，不回显值。
- `config_set` 只接受白名单键（APN/PDP/认证/用户名/密码/PIN/DNS/metric/enable_dial/force_set_apn/use_ubus），校验后合成一次 `uci batch`，外层 `flock /var/lock/qmodem-config.lock`。
- 保存只写 UCI，**不自动断网**；返回 `needs_redial`，由用户点「重新拨号」。
- `dial` 映射 `modem_dial/modem_hang/modem_redial`；`network_set` 映射 `set_network_prefer`。
- `lockband_get/set` 归一 qmodem 的嵌套/扁平 `get_lockband`；UI 全选=不限制，应用前二次确认。
- 写入验证只做单测与 `uci batch` 语法/白名单检查；**没有在 NL68K 上执行写入**，避免无确认改设备配置。

## M3 短信

- 适配层方法：`sms_list/sms_sync/sms_send/sms_delete/sms_mark_read/sms_storage_get/sms_config_get/sms_modems`。
- 列表保留 qmodem 的 `id/type/sender/recipient/conversation_contact/content/timestamp/is_read/success/complete`；布尔字段兼容 `true/"1"/1`。
- `sms_storage_get` 解析 `AT+CPMS` 的 mem1/2/3 与 used/total；`sms_config_get` 返回 mode/轮询/转发状态。
- 发送前校验号码（不猜测国家码）和内容长度；发送、删除、标已读都只通过 `qmodem.sms`，不直接写数据库。
- UI：会话/对话、未读、打开会话标已读、写信 + 发送二次确认、同步、SIM 存储；移动端单栏 + 返回。
- 后续真机测试已补：`sms_sync`、向 10010 发送测试短信、`sms_mark_read`、`sms_delete` 均通过；`sms_list` 只打印条数/字段名，不打印内容/号码。

## M4a 诊断

- 适配层方法：`diag_get/dial_log/dial_log_clear/at_cfg/at_send`。
- `diag_get`：IMEI 在服务端只保留末 4 位；返回软/硬重启能力、禁用功能、IPv4/IPv6 DNS；单项失败进 `errors[]`。
- `dial_log`：最后 N 行（默认 100，最多 500）；`dial_log_clear` 只删日志，不动连接。
- `at_cfg`：有效端口 + 预置命令；`at_send` 校验端口白名单与 AT 前缀/长度/控制字符，**允许写入 AT**（CFUN/CGDCONT/锁频/改 IMEI 等），由 UI 强警告 + 二次确认。
- UI：系统页设备信息（掩码 IMEI）、DNS/能力、AT 控制台（端口/任意命令/输出/高危确认）、拨号日志（刷新/复制/清空确认）。
- NL68K 验证：`diag_get`、`dial_log`（取 20 行）、`at_cfg`、`at_send AT+CGMM`；后续 `dial_log_clear` 实测 total=0。写入类 AT 未执行。

## M4b 重启与 IMEI

- `reboot` 先读 `get_reboot_caps` 做 soft/hard 能力门控，再调 `do_reboot`；不支持的方法直接拒绝。
- `imei_set` 要求 15 位数字，并校验当前 IMEI 末 4 位确认；返回掩码 IMEI + `reboot_required`，不返回完整 IMEI。
- UI：系统页「模组操作」卡；硬重启需输入 `REBOOT`，IMEI 修改需输入当前末 4 位，均为红色危险确认。
- 后续真机测试已补：软重启实测（动作成功但 qmodem ubus 响应丢失，之后 redial 恢复）；IMEI 写入测试值并恢复原值均通过。硬重启能力为 false。

## M4c SIM 槽位与模组管理

- `sim_slots` 读取支持的 0-based 槽位与当前槽位；`sim_set_slot` 切换后 qmodem 会立即重拨。
- SIM 页新增槽位切换卡：当前槽位、切换按钮、断网警告 + 二次确认。
- `modems_available` 列出 qmodem 已知设备；`modems_scan` 触发 USB/PCIe/全量扫描；`modem_remove` 删除当前模组配置并停实例。
- 系统页新增模组管理卡：扫描按钮、可用设备列表、移除当前模组（需输入型号确认）。
- **NL68K 真机测试（WAN 口在线，允许模组断网）**：
  - SIM `0→1→0` 切换成功；恢复后 `sim_slot=0`、`dial_status` running、`ping -I wwan0` 与 HTTP 通过。
  - `modems_scan usb/pcie/all` 均返回 queued；等待后 modem 8_1 仍在、dial running、wwan 可达。
  - `modem_remove` 实测删除 8_1；恢复 `/etc/config/qmodem` + `/etc/config/network` 后重启 `qmodem_init`/`qmodem_network`，modem/dial/wwan 全部恢复。
  - `config_set` 实测 APN/DNS/metric 写入与清除，修复了单条 DNS 列表被解析成标量的问题。
  - `dial` 的 hang/dial/redial、`dial_log_clear`、软重启、IMEI 改测试值并恢复原值均实测；软重启动作成功但 qmodem 的 ubus 响应会丢失，需重新 redial。
  - `network_set` 修复了数组被 shell 拆开导致静默回落全模的问题；单 5G/全模可用，**4G+5G 在 FM150 上仍返回 AT+GTACT ERROR（qmodem 上游限制）**。
  - `lockband_set` 实测 FM150 返回 AT+GTACT ERROR；适配层现在会明确报错，不再误报成功。
  - `sms_sync`、`sms_send`（10010 测试短信）、`sms_mark_read`、`sms_delete` 实测；修复空 `conversation_contact` 导致 qmodem.sms send 失败的问题。
  - 真实 LuCI 壳内加载概览/SIM/系统页；临时测试菜单/ACL/adapter 已清理；qmodem 配置备份在 `/root/qz-wp18-backup/`。

## 正式安装与回滚（NL68K，2026-12-01）

- quartz feed 更新到 `9963ed3` 后，从 feed 编译出 `luci-app-quartzmodem-0.2.0-r1.apk`、`quartz-modem-api-0.2.0-r1.apk`、i18n 包，`make package/index` 通过。
- NL68K 上移除 `luci-app-qmodem-next` 后安装三个 0.2.0 包（适配层为本次手工打包的 `aarch64_generic` apk，因为本地树是 H5000M/cortex-a53）；`admin/modem/qmodem` 页面 6 页签、FM150-AE 数据正常，`dial_status=running`、wwan 可达。
- 回滚测试：`apk del` 新包 + 恢复 qmodem-next 文件备份 `/root/qz-wp18-backup/qmodem-next-files.tar.gz`，QModem 页面恢复；随后重新安装 0.2.0 作为当前最终状态。
- **注意**：NL68K 的适配层正式 apk 仍应在 rockchip/armv8 树构建；本次 generic apk 只用于安装/回滚验证。qmodem-next 的 apk 数据库记录未恢复（手工文件回滚），正式迁移应由 Builder/feed 完成。

## 0.2.1：共享前端层与软重启恢复

- WP-3/WP-18 抽出仓库级 `frontend-shared/`（operators/curve/format 原子），两个 app 经 `@shared` 引用；bundle 已重编，版本升到 0.2.1。
- 新增 `network_restart`：重启 `qmodem_init` + `qmodem_network`，等待 wwan 默认路由恢复后才返回成功。
- 系统页软重启后 45 秒自动调用恢复（给模组 USB 重枚举留时间）；也可手动点「恢复网络服务」。本次 NL68K 实测 `network_restart` 可恢复 wwan 路由；UI 软重启 45s 自动恢复流程也已实测成功（路由/wwan ping 恢复）。

## 0.2.2：邻区扫描与小区锁定

- 适配层方法：`neighbor_get/cell_lock_set/cell_unlock`；`neighbor_get` 同时返回当前 `lockcell_status` 与 `lockcell_boot_hook`。
- `neighbor_get` 归一 Fibocom/Quectel/Gosuncn/OpenLuAT 的邻区字段：RSRP/RSRQ/SINR 统一 dBm/dB，band 数字 + `n78/B3` 标签，越界哨兵值丢弃；Fibocom 旧版脚本列偏移会标记 `legacy` 并换算可恢复字段。
- `cell_lock_set` 校验 RAT（NR/LTE）、PCI（NR ≤1007 / LTE ≤503）、ARFCN 范围、NR band 与 SCS（15/30/60/120 kHz 或索引）；ARFCN 必填，PCI 可空（仅锁频点）。qmodem 返回的 AT `ERROR`/`unsupported` 会明确报错，不误报成功。
- `cell_unlock` 以空 PCI/ARFCN 调 `set_neighborcell`，同时清 qmodem 的 `lockcell_boot_hook`；UI 的「解除锁定」与锁小区一样有二次确认。
- 前端信号页新增「邻区测量」卡（显式扫描/进度/本区/同频/异频/异系统/行内「锁定此小区」回填）与「小区锁定」卡（RAT/PCI/ARFCN/Band/SCS/开机自动锁定、当前状态、解除锁定）；不支持模组整区禁用并说明。
- 后端修复：Fibocom `get_neighborcell` 的 GTCCINFO 列偏移（按手册 §9.1.14 区分 service cell 与 neighbor cell 两种列布局）；同步 `QuartzWrt-ThirdParty/qmodem`、`QModem` fork 与 Builder NL68K 设备层 overlay。
- **频段锁定修复（2026-12-07）**：FM150 的 `AT+GTACT` 拒绝混合 UMTS+LTE+NR 的 band 列表（旧脚本返回 `ERROR`）；`fibocom_gtact_lock_params` 对 FM150 改为只发送所选 RAT 的 band codes（空选择 = `0` 自动，即不限制），n78 单锁与全选解除均经真实 UI 实测通过。
- 验证：`go test ./...` 绿；Playwright 预览 1440/390 扫描→填入→锁定→解除全流程 0 console error/0 溢出；NL68K 热装 adapter 0.2.2 + 修复脚本 + bundle 后，真实 LuCI 扫描返回 FM150-AE n78 -75 dBm / RSRQ -11 / SINR 29 / 本区，回填 161/627264/78 正常。
- 真机写入闭环：LTE PCI 锁（1650/162）经适配层应用成功并回读 `lockcell_status=1,0,0,1650,162`，解除后回到 NR n78，wwan 路由/ping 正常。NR PCI 锁在 FM150 固件 `89602.1000.00.03.07.17` 返回 OK 但实际不生效；适配层对 Fibocom 写入后校验，未生效时回滚并报错。
- Fibocom `lockcell_all` 已按 FM150 AT 手册 §9.1.19 改为 `AT+GTCELLLOCK=<mode>,<rat>,<type>,<earfcn>[,<PCI>]`（旧 7 参数 SCS/band 形式被固件拒绝）。
- **V3.6.7 手册（2021-04）对照**：GTCELLLOCK 增加可选 `<scs>/<nrband>`，且 Note 3 要求写入后重启 UE 使 EFS 生效；GTCCINFO 明确“当前不支持获取 SA 邻区”。真机 FM150-AE `89602.1000.00.03.07.17`：NR 5 参数返回 OK 但 `+GTCELLLOCK?` 始终 0（重启后仍不生效），7 参数（手册形式）返回 ERROR；仅 LTE 参数化锁与 `AT+GTCELLLOCK=1`（锁上次 LTE 小区）有效。SA 下只显示服务小区与手册注一致。适配层在 Fibocom 锁定/解除成功后返回 `reboot_required`，UI 提示重启模组。
- 已知：FM150-AE 的 NR 参数化小区锁定被固件忽略（仅 LTE 生效）；当前 SA 网络 `AT+GTCCINFO?` 只上报服务小区（0 个邻区 + 1 个本区）；`AT+GTCCINFO=?`/`=1` 返回 ERROR。Quectel 的锁小区状态依赖上游 QNWLOCK 解析，未在本轮硬件复验。

## FM350-GL（MediaTek T700）适配（2026-12-09）

真机：H29K（RK3528）+ Fibocom FM350-GL，固件 `81600.0000.00.29.24.02`，中国联通 5G SA n78，RNDIS。

**qmodem fork（`QuartzWrt-ThirdParty/qmodem`，同步 `QModem` fork）**
- `fibocom_is_fm350()`：`platform=mediatek` 或型号 `fm350*`/`rw350r*`；与 Qualcomm FM150/FM160 分路。
- **ARFCN/PCI 解析修复**：`fibocom_hex_to_dec` 原来把纯数字字段当十六进制，FM350 的 `620640`/`900` 被读成 `6424128`/`2304`。现在只有带 `0x` 或含 `A-F` 的字段按十六进制，纯数字按十进制（TAC/cell id 仍按十六进制）。
- **运营商名 hex 解码**：FM350 在 `AT+GTCURCAR?` 为空时会回退 `AT+COPS?`，后者可能返回 UTF-16BE hex（`4E2D56FD8054901A` = 中国联通）。新增 `fibocom_decode_cops_name` 解码，`sim_info`/`network_info` 的 ISP 不再显示十六进制串；适配层 `OperatorName` 也做同样解码作为兜底。
- **NR SINR**：MediaTek 的 `ss_sinr` 直读 dB（不是 3GPP 0.5 dB −23.5）；`cell_info` 原有 MTK 特判，`get_neighborcell` 补上同样处理。
- **带宽单位**：FM350 的 `+GTCCINFO/+GTCAINFO <bandwidth>` 是 0.2 MHz 单位（100=20MHz、500=100MHz），`get_bandwidth` 对 MTK÷5。
- **band 回退**：SA 下 `+GTCCINFO` 有时不给 `<band>`，`fibocom_nr_band_from_arfcn` 按 38.104 范围回退（n78/n41/n1/n28 优先）；邻区同样补 band 标签。
- **锁小区**：FM350 不支持 `AT+GTCELLLOCK`（CME 100），改用 `AT+EMMCHLCK`：
  - NR PCI+ARFCN：`AT+EMMCHLCK=1,11,0,<narfcn>,<pci>,3`
  - NR 仅 ARFCN：`AT+EMMCHLCK=1,11,1,<narfcn>`
  - LTE：`AT+EMMCHLCK=1,7,0,<earfcn>,<pci>`
  - 查询 `AT+EMMCHLCK?`（`0` 或 `1,<act>,<type>,<arfcn>,<pci>[,<scs>]`），解除 `AT+EMMCHLCK=0`。
  - 锁定记录立即写入，但**需重启模组/CFUN 循环后才驻留目标小区**；解除立即生效。`get_neighborcell` 的 `lockcell_status` 对 MTK 改读 EMMCHLCK。
- **GTACT**：FM350 拒绝 `AT+GTACT=14,,,<list>`；`fibocom_gtact_params` 对 MTK 固定发 `,6,3,`（如 `14,6,3,5078`、`17,6,6,...` 由锁频分支生成）。**NR 频段锁定保留当前 RAT 偏好**（`fibocom_gtact_lock_params` 用 `GTACT_PARAM1`，14/16/17/20 原样，非法值回落 17）：5G-only 模组锁 n78 现在发 `14,6,6,5078`，不再被硬编码 17 切成 LTE+NR；LTE 类仍走 17 以同时保留 LTE+NR。
- **温度**：`+GTSENRDTEMP` 返回毫度（`31070`=31.07°C）；新增 `fibocom_temp_from_millideg` 换算，修复旧 `${response:0:2}` 把 `9500` 显示成 95°C 的问题（<10°C 场景）。FM350（MTK）改用 `AT+GTSENRDTEMP=0` 读全部 23 个通道：按手册 §18.3 原始值 0 表示通道未装配/不可用，不再显示成 0°C；优先 sensor 1（soc_max），否则取最高有效通道，全 0 时不出温度条目（UI 显示「—」）。
- **运营商英文名归一**：适配层 `OperatorName` 把 `China Unicom/CHN-UNICOM`→中国联通、`China Mobile/CMCC`→中国移动、`China Telecom/CHN-CT`→中国电信、`China Broadnet/Broadcast`→中国广电；避免 GTCURCAR 与 COPS 回退导致名称中英摆动。
- 邻区越界值：FM350 偶发 `rxlev/ss_rsrp=686/445`（3GPP 上限 255），脚本丢弃该测量，不再输出 529/304 dBm。

**quartz-modem-api**
- `modemPlatform()` 读 UCI `platform`：MTK 隐藏 UMTS 频段类、4G/5G 偏好里隐藏 3G；`lockband_set UMTS` / `network_set 3G` 直接拒绝。
- `BandFromNRARFCN()`（Go 与 shell 同表）：服务小区/邻区/锁定表单在 band 为空时从 ARFCN 推导；`cell_lock_set` 允许 Band 留空。
- `cell_unlock` 对 MTK 返回 `reboot_required=false`（EMMCHLCK=0 立即生效）；锁定仍返回 `reboot_required=true`。
- FM350 的 `ss_sinr` 已是 dB，适配层按 dB 透传；越界 RSRP/RSRQ 继续由 `clampMeasurements` 丢弃。
- `snapshot` 的 `dial.rx_bps/tx_bps`：拨号运行时优先取模组 `network` 网卡计数器（`/sys/class/net/<if>/statistics/{rx,tx}_bytes`，按 section 在 `/tmp/quartz-modem-api/` 保存基线；首次 250ms 预热，≥1s 用间隔差值，过期重新预热，计数器回绕归零）覆盖 qmodem 的 AT 速率；FM350 的 `network_info` 没有 `AT+GTSTATIS` 速率字段，靠该覆盖显示上/下行。接口缺失时保留 `network_info` 原值。

**前端**
- 连接页：型号匹配 FM350 且 APN 为空时显示警示（空 APN 会使 `AT+CGACT=1,0` 返回 `+CME ERROR 5848`，无法拨号）；APN 占位符改为“必填，如 3gnet / cmnet / ctnet”。
- **APN 推荐（2026-12-09 追加，不改 qmodem 拨号逻辑）**：按 **SIM 归属运营商** 给出 APN 候选与默认值（移动 `cmnet`、联通 `3gnet`、电信 `ctnet`、广电 `cbnet`），输入框带 `<datalist>` 候选；FM350 空 APN 时自动预填推荐值（显示“已按运营商填入”，保存后生效），其他模组只显示推荐 + 「填入」按钮。运营商判定优先用适配层新增的 `sim.plmn`（由 IMSI 推导），其次 `sim.isp/operator` 名称（含 UTF-16BE hex 解码）；**不使用服务小区 MCC/MNC**——共享 RAN 下联通卡可能驻留 46011 小区，APN 必须跟随 SIM。
- 信号页：小区锁定不再强制 Band（适配层按 ARFCN 推导）；锁小区说明按 FM350 显示 EMMCHLCK/重启生效，解除锁定立即生效。

**真机验证（2026-12-09，H29K `192.168.10.1`）**
- `snapshot/signal`：n78、PCI/ARFCN 正确（修复前 PCI 900→2304、ARFCN 620640→6424128）、带宽 100MHz、SINR 直读 dB。
- UI 扫描邻区 9 个，band 全为 n78（推导），弱区 RSRP 显示 `—` 而不是 529；本区/同频/异频分类正常。
- UI 锁定 NR PCI 159 / ARFCN 627264（Band 留空自动推导 78）→ `lockcell_status=lock/NR/PCI 159/ARFCN 627264`，解除后 `unlock`；仅 ARFCN 锁定同样通过。
- LTE 锁（EARFCN 1650 / PCI 162）经 qmodem + EMMCHLCK 实测通过并解除。
- 频段锁定 n78 应用/解除、`network_set 5G`、`config_set apn=3gnet`、`sms_storage_get/sms_list` 均通过。
- **写入面补齐（2026-12-09）**：短信发送 10010 成功（`sms_send` success/parts=1，列表回读 `FM350 test`）；LTE 仅 ARFCN 锁定（`AT+EMMCHLCK=1,7,1,1650`）→状态 `LTE/arfcn/1650`→解除；NR 开机自动锁定（boot hook）在**整机重启后**仍生效（`EMMCHLCK=1,11,77,627264,161,3`，服务小区即锁定小区），解除后 hook 清空；SIM 槽位 0→1→0（槽 1 无卡无数据，切回 0 后 SIM ready、eth1 IP/ping 恢复）；IMEI 写入测试值 `…1698` 并恢复原值 `…1623`，数据不受影响。
- **qmodem 包升级守护修复**：替换运行中的 `modem_dial.sh` 会让拨号 shell 退出、PDP 仍在但无守护（NL68K 复现 `dial_status=false`）。qmodem Makefile 增加 `postinst`（非镜像安装时重启 `qmodem_init`/`qmodem_network`）；NL68K 安装后 `dial_status` 自动恢复 true 并重新拨号。
- **NL68K/FM150-AE 回归**：最新 qmodem r2 + adapter/app 0.2.2 安装后，FM150 5G SA n78 数据正常；`sim.plmn=46001`（无 IMSI 时由 `sim.isp=46001` 兜底）、运营商「中国联通」、logo 正常；APN 推荐显示 3gnet 但**不自动预填**（非 FM350）；UMTS/LTE/NR 频段类保留；1440 宽 0 溢出。FM350 PCIe/MBIM 本轮未测（按用户指示）。
- APN 推荐真机闭环：清空 UCI `apn` 后重载连接页，FM350 自动预填 `3gnet` 并显示“已按运营商填入推荐 APN”；点保存后 UCI 恢复 `apn=3gnet`，eth1 IP 与 ping 不断。运营商显示为「中国联通」（此前为 `4E2D56FD8054901A`），`sim.plmn=46001`。
- 概览运营商 logo 改用 `sim.plmn` 查表（IMSI 推导）；此前 `sim.isp` 从 PLMN 变成中文名后 `operatorMeta()` 匹配不到 logo。ISP/PLMN 行显示「中国联通 · 46001」，状态条显示「PLMN 46001」。
- 空 APN 实测：`AT+CGACT=1,0` → `+CME ERROR: 5848`；填 `3gnet` 后 `+CGEV: ME PDN ACT 0`，qmodem `ip_change_fm350` 写 eth1 静态 IP/默认路由，ping 通。
- 桌面 1440/移动 390 六页签 0 横向溢出；重新拨号 30–40s 内恢复 eth1 IP 与 ping。
- 说明：先热装验证，随后在 H29K 本地树单包编译并 `apk add --allow-untrusted` 升级为 `qmodem 3.4.0_rc3-r2` / `quartz-modem-api 0.2.2-r1` / `luci-app-quartzmodem 0.2.2-r1` / i18n 0.2.2，安装后复验页面/邻区/数据正常；未发 feed/未出镜像，正式发布仍走 feed/镜像构建窗口。

## 测试镜像验收

**0.2.1b（test-wp18-0.2.1b-20261205，已刷入 NL68K 并验收）**：`artifacts-local/nlnet_xiguapi-v3-wp18-021b/immortalwrt-rockchip-armv8-nlnet_xiguapi-v3-squashfs-sysupgrade.img.gz`（66M，sha256 `c648879e…2c1bd0`），feed pin `a5279c1`；manifest 含 `luci-app-quartzmodem 0.2.1-r1`、`quartz-modem-api 0.2.1-r1`、无 `luci-app-qmodem-next`；bundle `7127c324`（含 45s 自动恢复）；Gate A/B 与签名一致性 PASS=14/0。刷后验收：包版本 0.2.1、6 页签全部加载、1440/390 宽 0 横向溢出、拨号与 `wwan0` ping 正常；镜像内 `network_restart` 实测 15s 返回 `restarted/running`，默认路由与 ping 恢复（`/etc/config` 保留，`/root` 旧备份按默认策略未保留）。

**0.2.0（test-wp18-20261201，已刷并验收）**：`artifacts-local/nlnet_xiguapi-v3-wp18/immortalwrt-rockchip-armv8-nlnet_xiguapi-v3-squashfs-sysupgrade.img.gz`（66M，sha256 `6728468a…f3f0fde2`），manifest 含 app/adapter 0.2.0、无 qmodem-next。

已测：
- 真实 LuCI 6 页签全部加载，1440/390 0 横向溢出。
- `config_set` APN/DNS + redial + 恢复、`network_set` 5G/全模、SIM `0→1→0`、SMS 发送/标已读/删除、USB 扫描、AT+CGMM 查询均通过。
- 镜像默认 `fancontrol enabled=0`；本次 sysupgrade 保留了旧 `/etc/config/fancontrol`（enabled=1），属配置保留，不是镜像默认。

已知问题：
- 软重启动作实际生效，但 qmodem 的 ubus 响应会丢失；本次镜像上单靠 `dial redial` 未恢复 wwan 默认路由，执行 `/etc/init.d/qmodem_network restart` 后恢复。UI 需在软重启提示中写明可能需要恢复网络服务。
- AT 查询在模组刚重启/忙时可能返回 `status 0`，稍后重试正常。

## 曲线数据窗口（为什么之前像“长尾蝌蚪”）

M1 首轮真机截图里 RSRP 曲线像长尾蝌蚪：页面刚打开时 daemon 的环形缓冲只有 1–2 个点，旧组件把“实际点数”均匀铺满整张图，2 个点就被插值成一条横贯 10 分钟宽度的直线，右端有一个小折角。这不是射频走势。

现已改为固定 **60 槽 = 近 10 分钟（10s/点）**，并且把甲板从“三列指标 + 窄曲线”改成**左右两区**：
- 左区：运营商 logo/PLMN、RSRP 大字 + 5 段信号表 + 质量、速率、SINR/RSRQ/RSSI/CQI·AMBR 微指标、band chips。
- 右区：整块 RSRP 曲线（160px，2K 180px），固定 60 槽右对齐；1 点只画端点，2 点只画右侧一小段，左侧留空。
- 曲线：8% 面积填充、EMA + Catmull-Rom 平滑、Y 轴 max/mid/min、X 轴 10 分钟前/现在、HTML 6px 端点（避免 SVG 圆在非等比缩放下变成椭圆“大头”）。
- <60 点显示“采集中 n/60”；满 60 点才是完整 10 分钟曲线。

信号摘要与运营商标识（2026-12-01 视觉轮）：
- 信号从纯黑竖条改为 **dashboard 同款 5 段横向表**：ribbon 14×7、甲板 18×9，激活段按质量用 `--qz-ok`/`--qz-warn`/`--qz-err`，未激活段 `--qz-text-2` 22%；质量文字仍单独着色。
- 运营商块按 PLMN 显示 **中国移动/中国联通/中国电信 logo**（与 dashboard 同源 trimmed SVG；甲板 20px、ribbon 16px），无匹配时只显示名称。商标归各运营商，说明见 `frontend-shared/operators/README.md`。

证据：`dev/shots/deck-v2-overview-1440.png`、`deck-v2-overview-2560.png`、`deck-v2-signal-1440.png`、`deck-v2-sparse-1440.png`（3/60），均包含运营商 logo 与新信号表。`dev/shots/real-nl68k/` 的三张真机图采集于 M1 首轮（甲板/曲线/信号条为旧版），保留作为页面验收记录。

M2 证据：`dev/shots/m2-connection-1440.png`、`m2-connection-dialog-1440.png`、`m2-signal-lock-1440.png`、`m2-connection-390.png`；Playwright 走通保存/网络偏好/重新拨号/频段应用四条弹窗流程，0 console error、0 横向溢出。

M3 证据：`dev/shots/m3-sms-1440.png`、`m3-sms-send-dialog-1440.png`、`m3-sms-390.png`、`m3-sim-1440.png`；Playwright 走通会话切换、写信、发送确认、取消返回编辑，0 console error。

M4a 证据：`dev/shots/m4-system-1440.png`、`m4-at-dialog-1440.png`、`m4-system-390.png`；Playwright 走通 AT 命令确认与清空日志确认，0 console error。

M4b 证据：`dev/shots/m4b-system-1440.png`、`m4b-imei-dialog-1440.png`；Playwright 走通软重启确认、IMEI 输入校验/末 4 位确认。

M5 矩阵：`dev/shots/m5-matrix/` 共 30 张（概览/连接/信号/SIM/短信/系统 × 1440 亮/暗 × 390 亮/暗 + 2560 亮），Playwright 断言 0 横向溢出、0 console error。

M4c 证据：`dev/shots/m5-sim-slots-1440.png`、`m5-modem-mgmt-1440.png`、`m5-modem-remove-dialog-1440.png`。

## 真机验证

- M1：NL68K（192.168.1.1，FM150-AE）用**临时测试菜单** `admin/modem/quartzmodem-test` 验收：概览/信号/SIM 页面在真实 Quartz 主题壳内渲染，数据来自 `quartz-modem-api`；qmodem-next 未动。证据 `dev/shots/real-nl68k/{overview,signal,sim}-1440.png`；临时文件已清理。
- M2：把新 adapter 临时复制到 `/tmp` 在 NL68K 上运行 `info/config_get/lockband_get`（只读）验证：`model=fm150-ae`、`network_prefer=3G/4G/5G`、UMTS/LTE/NR 频段与当前全选状态均正确；未执行任何写入，测试后删除临时二进制。
- M3：临时 adapter 只读运行 `sms_list`（仅统计条数/字段名，不打印内容/号码）、`sms_storage_get`（SM 0/50）、`sms_config_get`（database_poll/300s）、`sms_modems`；未发送/删除/标已读，测试后删除临时二进制。
- M4a：临时 adapter 只读运行 `diag_get`（掩码 IMEI、DNS、reboot caps）、`dial_log`（取 20 行）、`at_cfg`（2 个有效端口/7 条预置命令）、`at_send AT+CGMM`（返回 `FM150-AE`）；查询后 `dial_status` 仍为 running=true。未清空日志、未执行写入 AT。
- 服务器上未安装本包（qmodem-next 仍在）；正式安装前需移除 qmodem-next，并按目标架构（NL68K=`aarch64_generic`）在 rockchip 树构建 adapter。

## 与设计稿的关系

- 设计稿：`docs/DESIGN.md`（v0.8，M1 + M2 + M3 + M4a + M4b + M4c 已实现；D5–D12 已确认，M5 收尾）。
- 视觉原型：`dev/mockups/index.html` + `shots/`（42 张，评审用）。
- 生产预览：`dev/preview.html`（加载真实主题 token + 生产 bundle + mock host；不含 demo 控制）。
- 原型是单文件模拟；生产是 Vue 3 + Vite + 原生 CSS token，二者不互相覆盖。

## 已知限制（M4c）

- 小区锁定未接入；短信转发、多模组健康卡未做。
- FM150 的 `network_set` 4G+5G 组合、`lockband_set` 受 qmodem/AT 固件限制不可用；硬重启能力为 false。
- 连接/信号/短信页尚未在真实 LuCI 壳内逐页走查（生产预览 + 接口真机验证已覆盖）。
- AT 控制台允许任意 AT 命令（含写入）；适配层只做 AT 前缀/长度/控制字符校验和端口白名单，危险操作依赖 UI 警告 + 二次确认。
- `sms_sync` 会触发 qmodem-smsd 把 SIM 短信拉到本地数据库；仅读列表不会自动同步，需点「同步」。
- 短信会话分组按 `conversation_contact`/号码归一；与 qmodem-next 的“显式回复关联”规则相比更简单，极少数跨号码会话可能分组不同。
- 发送/删除/标已读未在真机执行；长短信分段/计费提示只做 UI 提示。
- 网络偏好只支持 qmodem 上报的 3G/4G/5G 子集；频段锁定依赖厂商脚本。
- FM150-AE 的 `network_info` 不提供 IP/CQI/AMBR；适配层用 netifd 补 IPv4，CQI/AMBR 显示 `—`。
- 非 Quartz 主题没有 `--qz-*` token 时的视觉回退尚未实现。
- 文案为中文；po 只覆盖壳层/菜单，Vue 文案提取与 en 翻译在后续补齐。
