# 证据样张（仓库内）

完整审计截图（2K/9:18/1440 全 54 页）保留在本地 `shots/{audit-2k,audit-9x18,audit-1440,real-before,real-final}/`，不随仓库提交（见 `shots/.gitignore`）；可用 `dev/draft-v2/real-test.py` 重新生成。

本目录只放评审必需的关键样张：

- `2k-16x9/`：2K 2560×1440 关键页（概览/系统/软件包/防火墙/Dashboard）
- `9x18-phone/`：360×720 关键页（概览/防火墙 zone/软件包/系统/Dashboard）
- `1440/`：展开/图标 rail/登录页
- `config/`：配置范围验证记录（`REPORT.md`）；截图含用户壁纸，不随仓库提交

含 IMEI/MAC/SSID 的 QModem/无线/状态概览页（含整页 `status/overview` 的 DHCP 租约）、v1.8 基线，以及含用户壁纸的配置页截图，仅保留本地，不随仓库提交。

指标与完整结论见 `AUDIT-v2.2.md`、`docs/DESIGN.md` v2.2.1、WORKPLAN WP-2。
