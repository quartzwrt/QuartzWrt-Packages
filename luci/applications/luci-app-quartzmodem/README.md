# luci-app-quartzmodem (M4c / 0.2.1)

QuartzWrt 的 5G/LTE 模组 LuCI 前端，用来接替 `luci-app-qmodem-next` 的网页位置。
数据只来自 `quartz-modem-api` 适配层（ubus `quartz-modem-api`），前端不直接散调 qmodem。

## 已实现范围（M1 + M2 + M3 + M4a + M4b + M4c）

- 全局壳：页内工具栏（模组选择/刷新）、状态条、6 段页签；模组选择显示实际型号（snapshot 精确型号优先，Info 回退 UCI `name`）。
- 概览：左右两区状态甲板（左：运营商 logo/名称/PLMN、RSRP 大字 + dashboard 同款 5 段信号表、速率、SINR·RSRQ·RSSI·CQI/AMBR 微指标、band chips；右：RSRP 曲线）、KPI、服务小区/CA、流量、SIM、设备。
- 连接（M2）：拨号状态 + 连接/断开/重新拨号（确认弹窗）；APN/PDP/认证/用户名/密码/PIN/DNS/metric/强制 APN/ubus 表单；网络偏好 3G/4G/5G 复选。
- 信号：实时指标 + 曲线、质量档位、服务小区表；频段锁定面板（UMTS/LTE/NR 分组、全选/应用、二次确认）。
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
- 预算：app.js gzip ≤150KB、app.css ≤30KB（当前约 53.7KiB / 4.5KiB，raw 159.9KiB / 23.1KiB）。
- `frontend/node_modules/` 已在 `.gitignore`；构建脚本不会把它带进包。

## 数据与 ACL

- 依赖 `quartz-modem-api`（`utils/quartz-modem-api/`）与 qmodem core。
- ACL：`root/usr/share/rpcd/acl.d/luci-app-quartzmodem.json`：
  - read：`info/snapshot/signal/config_get/lockband_get/sms_list/sms_storage_get/sms_config_get/sms_modems/diag_get/dial_log/at_cfg/sim_slots/modems_available`；
  - write：`config_set/dial/network_set/lockband_set/sms_sync/sms_send/sms_delete/sms_mark_read/dial_log_clear/at_send/reboot/imei_set/network_restart/sim_set_slot/modems_scan/modem_remove`。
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
