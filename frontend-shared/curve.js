/* 曲线数学原子（dashboard 与 quartzmodem 的 Sparkline 共源）。
 * 只共享纯函数：EMA 平滑、等距降采样、Catmull-Rom→三次贝塞尔 path 生成。
 * 坐标映射（viewBox/槽位/右对齐/域规则）是各 app 的版式决策，不在此层。 */

/* 指数移动平均（α≈0.3：整体柔和，见 WORKPLAN 坑位/IA v2 R3 拍板口径） */
export function ema(values, alpha = 0.3) {
  if (!Array.isArray(values) || !values.length) return [];
  const out = [values[0]];
  let prev = values[0];
  for (let i = 1; i < values.length; i++) {
    prev = prev + alpha * (values[i] - prev);
    out.push(prev);
  }
  return out;
}

/* 等距降采样（保留首末点；60 槽窗口内 ~13 点足够柔和且不失帧） */
export function downsample(arr, maxPoints = 13) {
  if (!Array.isArray(arr) || arr.length <= maxPoints) return (arr || []).slice();
  const out = [];
  const step = (arr.length - 1) / (maxPoints - 1);
  for (let i = 0; i < maxPoints; i++)
    out.push(arr[Math.round(i * step)]);
  return out;
}

/* Catmull-Rom → 三次贝塞尔 path。入参为已映射的 [{x, y}]（≥2 点），
 * 输出 'M… C…' 路径串（round join/cap 由调用方在 stroke 属性上设置）。 */
export function catmullPath(pts) {
  if (!Array.isArray(pts) || pts.length < 2) return '';
  let d = `M${pts[0].x.toFixed(1)} ${pts[0].y.toFixed(1)}`;
  for (let i = 0; i < pts.length - 1; i++) {
    const p0 = pts[i - 1] || pts[i];
    const p1 = pts[i];
    const p2 = pts[i + 1];
    const p3 = pts[i + 2] || p2;
    const c1x = p1.x + (p2.x - p0.x) / 6;
    const c1y = p1.y + (p2.y - p0.y) / 6;
    const c2x = p2.x - (p3.x - p1.x) / 6;
    const c2y = p2.y - (p3.y - p1.y) / 6;
    d += ` C${c1x.toFixed(1)} ${c1y.toFixed(1)} ${c2x.toFixed(1)} ${c2y.toFixed(1)} ${p2.x.toFixed(1)} ${p2.y.toFixed(1)}`;
  }
  return d;
}
