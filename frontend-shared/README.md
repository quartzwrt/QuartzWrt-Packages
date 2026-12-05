# frontend-shared — 前端共享源码层（构建期依赖，不进包）

dashboard（`luci-app-dashboard`）与 quartzmodem（`luci-app-quartzmodem`）两个 Vue 应用
的共享代码**唯一事实源**。两轮（WP-3 / WP-18）各自实现后合并抽出（2026-12-05）。

## 范围边界（重要）

- **只共享「数据 / 数学 / 资产」**：运营商表+logo SVG、曲线数学、速率/字节格式化原子、
  **RSRP 五档评级**（`rsrpQuality()`——2026-12-05 用户要求两处评级一致后抽入）。
- **不共享「视图」**：两个 app 的 CSS 体系（`qzd-*` / `qzm-*`）与版式（域规则、槽位、
  右对齐、面积闭合）是各自的设计决策，模板不进本层——避免视觉演进互相牵连。
- 信号**条**（Bar 视觉/分档色块）仍未抽：阈值已共用，两边的 Bar 组件与文案映射各持。

## 接入方式（vite alias，两 app 一致）

```js
// frontend/vite.config.js
import { fileURLToPath } from 'node:url';
resolve: { alias: { '@shared': fileURLToPath(new URL('../../../../frontend-shared', import.meta.url)) } }
```

```js
import { operatorMeta, PLMN_NAMES } from '@shared/operators.js';
import { ema, downsample, catmullPath } from '@shared/curve.js';
import { fmtRate, fmtBytes, bytesParts, fmtNum, rsrpQuality } from '@shared/format.js';
```

## 构建语义

本层是**纯 dev 期源码**：两 app 的 `dev/build.sh`（Vite IIFE 单文件 + BUILD 内容哈希）
在构建期把它内联进各自 `app.js`；产物提交入库，**包构建零 node 依赖**——改本层后须
分别重跑两个 `dev/build.sh` 并提交两份产物。

## 维护规则

- 本层归 WP-3/WP-18 共有：**只追加、不破坏式修改**；语义变更须同时知会两个 WP
  （WORKPLAN §4 有登记）。
- 修改时先看两边的消费面（`grep -rn "@shared" luci/applications/*/frontend/src`）。
- `operators/*.svg` 与运营商表变动须核对商标/许可说明（`operators/README.md`）。
