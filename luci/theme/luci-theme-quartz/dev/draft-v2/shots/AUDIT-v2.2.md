# v2.2 设计审计 · 2K 16:9 / 手机 9:18

**日期**：2026-11-29
**设备**：NL68K · `192.168.1.1` · QuartzWrt `local-20261123-screen-r2` · LuCI 25.12
**主题**：`luci-theme-quartz` v2.2（热装；未构建 apk）
**基准**：桌面 **2560×1440（2K 16:9）**、手机 **360×720（9:18，1080p @3x）**；另做 1440 回归。

## 1. 本轮改动（v2.2 为当前；含 v2.1 基础）

> v2.2 修正重点：按用户反馈回退 2K 自动双列；表单/按钮/表格行内操作按间距阶修整。

1. **侧栏收起进侧栏 + 图标 rail**
   - `header.ut` 底部新增 `#qz-sidebar-collapse`；`theme.js` 切换 `qz-nav-collapsed`。
   - 桌面收起 = **64px 窄栏**（只显示图标、group 分隔线、原生 `title` 提示），不再整体移出屏幕；顶栏汉堡桌面隐藏；内容/顶栏/页脚让位到 88px。
   - 移动端同一按钮关闭抽屉；`aria-expanded` / 文案随状态更新。
2. **搜索框图标/placeholder 重叠**
   - 原因是表单输入规则在侧栏搜索规则之后覆盖了 padding；用 `#qz-nav-filter` ID 钉住 `padding-left:32px`，图标 10–24px、文字 32px 起、⌘K 右留 42px。
3. **2K 16:9**
   - **保持原单列**（v2.1 自动双列已回退，`renderFormGrid`/`qz-form-grid` 删除）。
   - 输入 ≤720px、select ≤520px、textarea ≤1000px、control-group ≤720px。
   - qmodem `td[width="33%"]` 收至 240px；软件包描述 ≤1000px；内容边距 32px、页头 24px、表格行距加松。
4. **手机 9:18**
   - `#tabmenu` / `.cbi-tabmenu` 单行横向滚动（标签 nowrap），长页签不再压成多行。
   - 无线概览 radio 行一行一卡（ifacebox 自适应宽度，修复 58px 首列导致的竖排文字）。
   - 沿用 v2.0：软件包筛选区堆叠、空表隐藏列头、全表 `data-title` 卡片化。
5. **v2.2 间距/对齐**
   - 表单行内按钮 36px 与输入同高；直接并排按钮 8px，`control-group` 多按钮 6px（input+button 合并组不受影响）。
   - 表格行内操作外层 `flex + gap 6px`、操作列 250px，`☰/Edit/Clone/Delete` 单行不贴边；区段操作 10px。
   - 手机卡片表行内按钮 36px，提高触控高度。

## 2. 结果

| 项 | 结果 |
| :--- | :--- |
| 2K 2560×1440 暗/浅 | **54/54 页** top 截图，`overflow: none` |
| 9:18 360×720 暗/浅 | **54/54 页 top + 14 页全页**，`overflow: none`、0 重复页头 |
| 1440 回归 | 54 页扫描：0 横向溢出、0 重复页头 |
| 侧栏 rail | 展开 232px / 收起 64px / 内容让位 88px；aria/文案/持久化正常 |
| 搜索 | 图标右缘 47px，文字起点 55px（8px 间距），placeholder 无重叠 |
| 2K 表单 | **保持单列**；控件 ≤720px；按钮 36px 与输入同高、并排按钮 6–8px |
| 2K qmodem | 标签列 33%→240px，值列从 ~1040px 收到 ~425px |
| 9:18 页签 | System/QModem/Firewall 单行横滚，不再换行 |
| 9:18 无线 | radio 卡：ifacebox 顶部、详情、按钮三段式，无竖排 |
| 间距/对齐 | 行内操作 `☰/Edit/Clone/Delete` 单行、6px 缝；软件包 Actions 6px；表格操作列 250px |
| 主题资源 | 无 404（仅 wallpaper 预期）；无新增 pageerror |

## 3. 证据

> 仓库提交 `shots/evidence/` 的关键样张（已剔除含 IMEI/MAC/SSID 的 QModem/无线/状态概览、v1.8 基线和含用户壁纸的配置页）；完整 54 页目录保留本地（`shots/{audit-2k,audit-9x18,audit-1440}`，由 `shots/.gitignore` 排除），可用 `real-test.py` 重新生成。

```
audit-2k/dark-final/        # 54 页 *-top.png（2560×1440，clean：去壁纸/半透明）
audit-2k/light-final/       # 同上（浅色）
audit-2k/actual-final/      # 4 个关键页，保留设备实际外观（无 clean）
audit-9x18/dark-final/      # 14 页 top + 全页（360×720）
audit-9x18/light-final/     # 同上（浅色）
audit-9x18/dark-all/        # 54 页 *-top.png（360×720，clean）
audit-9x18/light-all/       # 同上（浅色）
audit-1440/                 # 8 个关键页 + expanded/rail/login（1440×900）
real-before/                # v1.8 基线（关键页）
real-final/                 # v2.0 历史证据（54 页，1440）
```

> `clean` 只移除截图画面的壁纸/半透明（不改设备配置），用于检查结构/布局；实际设备保留用户 `panel_opacity=50` 设置。

## 4. 复现

```sh
cd QuartzWrt-Packages/luci/theme/luci-theme-quartz

# 2K 全页结构审计
QZ_DEVICE_PASS=... python3 dev/draft-v2/real-test.py \
  --base http://192.168.1.1 --out dev/draft-v2/shots/audit-2k/dark-final \
  --theme dark --viewport 2560x1440 --clean --top-only

# 手机 9:18
QZ_DEVICE_PASS=... python3 dev/draft-v2/real-test.py \
  --base http://192.168.1.1 --out dev/draft-v2/shots/audit-9x18/dark-final \
  --theme dark --viewport 360x720 --clean
```

## 5. 配置范围（v2.2.1）

- 界面不透明度 20–100、模糊 0–80；配置页说明与中文 po 已同步。
- **缓存修复**：用户保存时仍提示 50–100，根因是 LuCI view JS URL 只带核心版本；配置页视图改为版本化 `config-v221.js` + 菜单 path `quartz/config-v221`，旧 `config.js` 删除。
- 真机验证：20/80 生效（alpha .2 / blur 80px），越界 10/100 被 header clamp 到 20/80，测试后恢复 50/20。
- 证据：`audit-config/REPORT.md`（含 `config-50-20.png`、`config-20-80.png`、`dashboard-20-80.png`）。

## 6. 已知边界

- 页面级主操作仍在 LuCI 原位置（未搬到页头右侧）。
- 移动端页签超长时单行横滚，无渐隐提示。
- 2K 保持原本单列布局，只限制控件宽度；不做自动双列。
- 桌面 rail 的图标提示使用原生 `title`，不是自绘浮层。
- 用户当前 `panel_opacity=50`：内容面板按设计保持半透明；若追求最高可读性，建议在「Quartz Theme」调到 80–100。
- `status/routes` / `network/switch` 在该镜像 404 属菜单/上游路径问题。
