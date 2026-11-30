# dev/draft-v2 — Quiet Glass 设计草稿

**状态**：草稿（2026-11-29）；**v2.2 已落地生产主题**（见 `docs/DESIGN.md` v2.2 §10 W2.16–W2.18、§13 AI 工作法）。本目录保留设计预览、草稿 CSS 与真机证据：`shots/real-before/`（v1.8 基线）、`shots/real-final/`（v2.0 历史）、`shots/audit-2k/`（2K 54 页 × 暗/浅）、`shots/audit-9x18/`（360×720 14 页 × 暗/浅）、`shots/audit-1440/`（1440 关键页 + rail/登录）、`shots/AUDIT-v2.2.md`、`shots/evidence/`（关键样张）、`shots/audit-config/`（配置范围与缓存修复）。草稿 CSS 只在 `dev/` 预览中引用，**不是生产文件**。

| 文件 | 说明 |
| :--- | :--- |
| `preview-v2.html` | 多页面评审稿：概览 / 表单 / 表格 / 日志 / 软件包 / 无线 / 第三方（qmodem）/ 空态 |
| `preview-v2-login.html` | 登录页品牌时刻 |
| `draft-v2.css` | 草稿样式，叠加在 `root/www/luci-static/quartz/cascade.css`（v1.8）之后 |
| `capture.py` | Playwright 截图 + 横向溢出 + token 对比度检查 |
| `shots/` | 生成的截图与 `report.json` |

## 打开方式

直接双击 HTML 或起一个静态服务器：

```sh
cd luci-theme-quartz
python3 -m http.server 8080
# http://127.0.0.1:8080/dev/draft-v2/preview-v2.html?page=overview&theme=dark
```

URL 参数：

- `page=overview|form|table|logs|packages|wireless|thirdparty|empty`
- `theme=auto|dark|light`
- `wallpaper=1` 壁纸层
- `alpha=50` 界面不透明度（对应 `panel_opacity`）
- `blur=0` 模糊强度
- `bare=1` 隐藏预览控制条（截图用）

## 重新生成证据

```sh
python3 dev/draft-v2/capture.py           # 双模桌面 8 页 + 壁纸/半透明 + 登录 + 移动端
python3 dev/draft-v2/capture.py --quick   # 只拍暗色 4 页
```

`shots/report.json` 记录每张截图的 `docScrollWidth/innerWidth`（横向溢出）与暗/浅色 token 对比度。

## 与生产主题的边界

- 本目录全部在 `dev/`，**不进安装包**（`luci.mk` 只收集 htdocs / luasrc / root / po）。
- 草稿 CSS 未分层，故意压过 v1.8 的 `@layer qz-theme`；生产实施时规则要收回层内，并保留第三方 `revert-layer` 兜底。
- 设计依据与页面适配矩阵见 `docs/DESIGN-V2-DRAFT.md`。
