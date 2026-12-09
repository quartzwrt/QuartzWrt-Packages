# M1 首轮真机页面记录

这三张截图采集于 2026-12-01 的 NL68K 临时测试页（`admin/modem/quartzmodem-test`），
用于证明真实 Quartz 壳内页面/数据通路可用，qmodem-next 未动。

- `overview-1440.png` / `signal-1440.png` / `sim-1440.png`
- **注意**：采集时甲板还是旧版“三列指标 + 窄曲线”；最新左右两区布局与修正后的曲线见
  `../deck-v2-overview-1440.png`、`../deck-v2-overview-2560.png`、`../deck-v2-signal-1440.png`。
- 截图不含 IMEI/IMSI/ICCID；IPv4 未出现在概览页。

## 0.2.2 邻区扫描/小区锁定（2026-12-07）

`neighbor-*.png` 采集于 NL68K 真实 LuCI 壳内（FM150-AE / 5G SA n78），使用热装的
adapter 0.2.2 + 修复后的 Fibocom 脚本 + 新 bundle：

- `neighbor-scan-1440.png`：点击「扫描邻区」后的结果。当前 SA 网络只上报服务小区，
  因此显示「0 个邻区」+ 1 条「本区」（PCI 161 / ARFCN 627264 / n78 / -75 dBm / -11 dB / 29 dB）。
- `neighbor-lock-form-1440.png`：点「锁定此小区」后回填 RAT/PCI/ARFCN/Band。
- `neighbor-scan-390.png`：390px 移动布局，0 横向溢出。
- 本轮未在截图流程中执行锁定写入；写入闭环另行实测：LTE PCI 锁（1650/162）生效并回读，解除后回到 NR；NR 锁在 FM150 固件返回 OK 但不生效，适配层校验后报错并回滚（详见 `docs/DESIGN.md` v0.10）。

