# FM350-GL 真机证据（2026-12-09）

设备：H29K（RK3528）+ Fibocom FM350-GL，固件 `81600.0000.00.29.24.02`，
中国联通 5G SA n78，RNDIS；qmodem 3.4.0_rc3-r2（0.2.2 + FM350 适配），
quartz-modem-api 0.2.2-r1，luci-app-quartzmodem 0.2.2-r1。

| 文件 | 内容 |
|---|---|
| `overview-1440.png` | 概览：FM350-GL / 中国联通 / 5G SA / n78 / PCI 161 / ARFCN 627264 / 100 MHz；运营商名已从 hex 解码 |
| `signal-neighbor-scan-1440.png` | 信号页显式扫描：9 个邻区，band 由 ARFCN 推导为 n78，弱区 RSRP 显示 `—` |
| `cell-locked-1440.png` | 小区锁定写入 EMMCHLCK 后的提示与状态（NR PCI 159 / ARFCN 627264） |
| `connection-apn-empty-1440.png` | 连接页：FM350 清空 APN 时的警示（空 APN 会导致 `+CME ERROR 5848`） |
| `apn-recommend-1440.png` | APN 推荐：`推荐：3gnet（中国联通）`，datalist 候选与「填入」按钮 |
| `apn-autofill-1440.png` | 空 APN 重载页面后自动预填 `3gnet`，提示“已按运营商填入推荐 APN”；保存后 UCI 恢复 |
| `overview-390.png` / `signal-390.png` | 390×844 移动端概览/信号页，0 横向溢出 |

说明：截图仅含运营商、频段、PCI/ARFCN 与已掩码的设备信息；不含 IMEI、
SIM 号码或 ICCID。验证先走热装，随后在 H29K 本地树单包编译并安装
`qmodem 3.4.0_rc3-r2` / `quartz-modem-api 0.2.2-r1` / app 0.2.2-r1；
未发 feed/出镜像。
