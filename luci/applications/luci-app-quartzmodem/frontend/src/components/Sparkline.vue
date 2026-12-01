<script setup>
import { computed } from 'vue';

const props = defineProps({
  series: { type: Array, default: () => [] },
  label: { type: String, default: 'RSRP' },
  height: { type: Number, default: 56 }
});

/* Fixed 10-minute window: 60 slots at 10s/point. Data is right-aligned so a
 * fresh page does not stretch 1–2 samples across the whole chart. */
const SLOTS = 60;
const W = 320;
const PAD = 3;

const clean = computed(() => props.series
  .filter(v => typeof v === 'number' && Number.isFinite(v))
  .slice(-SLOTS));
const hasData = computed(() => clean.value.length > 0);

const domain = computed(() => {
  const values = clean.value;
  if (!values.length)
    return { min: 0, max: 1 };
  const min = Math.min(...values) - 1;
  const max = Math.max(...values) + 1;
  return { min, max, span: Math.max(1, max - min) };
});
const labels = computed(() => {
  if (!hasData.value)
    return ['—', '—', '—'];
  return [
    String(Math.round(domain.value.max)),
    String(Math.round((domain.value.min + domain.value.max) / 2)),
    String(Math.round(domain.value.min))
  ];
});

function ema(values, alpha = 0.3) {
  if (!values.length)
    return [];
  const out = [values[0]];
  let prev = values[0];
  for (let i = 1; i < values.length; i++) {
    prev = prev + alpha * (values[i] - prev);
    out.push(prev);
  }
  return out;
}

const step = computed(() => (W - PAD * 2) / (SLOTS - 1));
const start = computed(() => SLOTS - clean.value.length);
const xOf = (i) => PAD + (start.value + i) * step.value;
const yOf = (v) => props.height - PAD - ((v - domain.value.min) / domain.value.span) * (props.height - PAD * 2);

const points = computed(() => {
  const values = ema(clean.value);
  return values.map((v, i) => ({ x: xOf(i), y: yOf(v) }));
});
const linePath = computed(() => {
  const pts = points.value;
  if (pts.length < 2)
    return '';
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
});
const areaPath = computed(() => {
  const pts = points.value;
  if (pts.length < 2)
    return '';
  const bottom = props.height - 0.5;
  return `${linePath.value} L${pts[pts.length - 1].x.toFixed(1)} ${bottom} L${pts[0].x.toFixed(1)} ${bottom} Z`;
});
const end = computed(() => {
  const pts = points.value;
  if (!pts.length)
    return null;
  return { x: pts[pts.length - 1].x, y: pts[pts.length - 1].y };
});
const aria = computed(() => {
  const values = clean.value;
  if (!values.length)
    return `${props.label}曲线：暂无数据`;
  if (values.length === 1)
    return `${props.label}曲线：当前 ${values[0]}，正在采集`;
  return `${props.label}曲线，近 ${values.length * 10} 秒，范围 ${Math.round(Math.min(...values))} 到 ${Math.round(Math.max(...values))}`;
});
</script>

<template>
  <div class="qzm-spark-frame">
    <div class="qzm-spark-ylabels" aria-hidden="true">
      <span v-for="(item, i) in labels" :key="i">{{ item }}</span>
    </div>
    <div class="qzm-spark-plot">
      <svg class="qzm-spark" :viewBox="`0 0 ${W} ${height}`" preserveAspectRatio="none" role="img" :aria-label="aria">
        <line class="base" x1="0" :y1="height - 0.5" :x2="W" :y2="height - 0.5" />
        <path v-if="areaPath" class="area" :d="areaPath" />
        <path v-if="linePath" class="line" :d="linePath" />
      </svg>
      <span v-if="end" class="qzm-spark-dot" :style="{ left: `${(end.x / W) * 100}%`, top: `${(end.y / height) * 100}%` }" />
    </div>
  </div>
  <div class="qzm-spark-xaxis" aria-hidden="true"><span>10 分钟前</span><span>现在</span></div>
</template>
