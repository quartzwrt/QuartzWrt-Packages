# 配置范围验证 · 界面不透明度 20–100 / 模糊 0–80

**日期**：2026-11-30
**设备**：NL68K · `192.168.1.1` · QuartzWrt `local-20261123-screen-r2`
**主题/配置包**：`luci-theme-quartz` + `luci-app-quartz-config`（热装，未构建 apk）

## 1. 代码改动

| 文件 | 改动 |
| :--- | :--- |
| `luci-app-quartz-config/.../view/quartz/config-v221.js` | 视图文件由 `config.js` 重命名为 `config-v221.js`（菜单路径同步），绕过 LuCI 对 view JS 的旧 URL 缓存；`panel_opacity` datatype `range(20,100)`；`blur` datatype `range(0,80)`；描述补范围与低不透明度可读性提示 |
| `luci-theme-quartz/ucode/template/themes/quartz/header.ut` | 服务端 clamp：`panel_opacity` 20–100；`blur` 0–80 |
| `luci-app-quartz-config/root/etc/config/quartz` | 默认配置注释同步 20–100 / 0–80 |
| `po/zh_Hans/quartz-config.po` | 中文描述同步范围与提示 |
| `docs/DESIGN.md` / `DESIGN-V2-DRAFT.md` | 文档范围同步，v2.2.1 变更记录 |

## 2. 真机验证

> 用户反馈保存时仍提示「50 ~ 100」：根因是 LuCI 的 view JS URL 只带 LuCI 核心版本（`?v=26.322...`），主题包更新不会改变 URL，浏览器/页面缓存了旧 `config.js`。已改为版本化视图 `config-v221.js` + 菜单 path `quartz/config-v221`，新 URL 必然重新拉取；设备上旧 `config.js` 已删除。

- 配置页 `Save & Apply` 保存 **20 / 80** → 页面根变量 `--qz-panel-alpha: 0.2`、`--qz-blur: 80px`，`data-qz-translucent` 生效。
- 配置页显示范围文案：`... in percent (20–100) ...` / `... in pixels (0–80)`。
- 服务端越界钳制：`uci` 写入 `10 / 100` 后重载 → 实际仍为 `0.2 / 80px`。
- 测试后已恢复用户原配置 **50 / 20**（`uci show quartz` 核对）。
- 配置页 / Dashboard 截图见同目录。

## 3. 证据

截图含用户自备壁纸，**不随仓库提交**（保留本地 `audit-config/`；由 `shots/.gitignore` 排除）：

```
config-50-20.png     # 配置页（50/20，范围文案）
config-20-80.png     # 配置页（20/80）
dashboard-20-80.png  # Dashboard 在 20% 不透明度 + 80px 模糊下的效果
```

## 4. 边界

- 20% 不透明度 + 壁纸时内容面板会非常透；配置页已提示「过低可能影响可读性」，建议日常 50–100。
- 本次只改范围与描述，不改默认值（默认仍 100 / 20）；现有设备 50/20 保持不变。
- 未提交、未构建 apk/未发 feed；系统升级会覆盖热装文件。
