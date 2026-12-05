<script setup>
/* 系统卡：CPU / 内存 / 存储三条紧凑仪表 + 1/5/15 分钟负载与交换 + 进程/运行时间。
 * 数据契约 §3.2；阈值只做颜色提示（数值 + 百分比文字同时存在）。 */
import { computed } from 'vue';
import { Dot, EmptyState } from '../primitives.js';
import { fmtBytes, fmtPct, fmtTemp, fmtMHz, fmtUptime } from '../../lib/format.js';

const props = defineProps({ payload: { type: Object, required: true }, host: { type: Object, default: () => ({}) } });
const t = (s) => (props.host.t ? props.host.t(s) : s);
const sys = computed(() => props.payload.system || null);

const cpuSub = computed(() => (sys.value && sys.value.cpu_model) || '—');
/* CPU 频率独立仪表：当前频率 / 最高频率（无 cpufreq 的设备只显示"—"与核数） */
const freqPct = computed(() => {
	const s = sys.value || {};
	const cur = Number(s.cpu_mhz) || 0;
	const max = Number(s.cpu_max_mhz) || 0;
	return max > 0 ? Math.min(100, Math.max(0, Math.round(cur / max * 100))) : 0;
});
const freqValue = computed(() => fmtMHz(sys.value && sys.value.cpu_mhz) || '—');
const freqSub = computed(() => {
	const s = sys.value || {};
	const parts = [];
	if (s.cores) parts.push(s.cores + 'C');
	const max = fmtMHz(s.cpu_max_mhz);
	if (max) parts.push(t('Max') + ' ' + max);
	return parts.join(' · ');
});
const memFree = computed(() => {
	const m = sys.value && sys.value.mem;
	return m ? fmtBytes(Math.max(0, (m.total || 0) - (m.used || 0))) : '—';
});
const rootFree = computed(() => {
	const r = sys.value && sys.value.rootfs;
	return r ? fmtBytes(Math.max(0, (r.total || 0) - (r.used || 0))) : '—';
});
const tone = (pct) => (pct >= 90 ? 'is-err' : pct >= 80 ? 'is-warn' : '');
const loadText = computed(() => {
	const l = (sys.value && sys.value.load) || [];
	return [0, 1, 2].map((i) => (typeof l[i] === 'number' ? l[i].toFixed(2) : '—'));
});
const swapText = computed(() => {
	const s = sys.value && sys.value.swap;
	if (!s || !s.total) return t('not enabled');
	return fmtBytes(s.used || 0) + ' / ' + fmtBytes(s.total);
});
</script>

<template>
	<EmptyState v-if="!sys" :msg="t('Unavailable')" />
	<template v-else>
		<div class="qzd-card-meta">
			<span class="qzd-chip" :class="sys.temp_c == null ? '' : 'qzd-chip-ok'">
				<Dot :state="sys.temp_c == null ? '' : 'ok'" />{{ sys.temp_c == null ? t('no sensor') : fmtTemp(sys.temp_c) }}
			</span>
		</div>

		<div class="qzd-gauge">
			<div class="qzd-gauge-top"><span>{{ t('CPU') }}</span><span class="v">{{ fmtPct(sys.cpu_pct) }}</span></div>
			<div class="qzd-track"><i :class="tone(sys.cpu_pct)" :style="{ width: Math.min(100, Math.max(0, sys.cpu_pct || 0)) + '%' }"></i></div>
			<div class="qzd-gauge-sub" :title="cpuSub">{{ cpuSub || '—' }}</div>
		</div>

		<div class="qzd-gauge">
			<div class="qzd-gauge-top"><span>{{ t('CPU freq') }}</span><span class="v">{{ freqValue }}</span></div>
			<div class="qzd-track"><i :style="{ width: freqPct + '%' }"></i></div>
			<div class="qzd-gauge-sub">{{ freqSub || '—' }}</div>
		</div>

		<div class="qzd-gauge">
			<div class="qzd-gauge-top"><span>{{ t('Memory') }}</span><span class="v">{{ fmtBytes(sys.mem.used) }} / {{ fmtBytes(sys.mem.total) }}<span class="pct">{{ fmtPct(sys.mem.pct) }}</span></span></div>
			<div class="qzd-track"><i :class="tone(sys.mem.pct)" :style="{ width: Math.min(100, Math.max(0, sys.mem.pct || 0)) + '%' }"></i></div>
			<div class="qzd-gauge-sub">{{ t('Free') }} <span class="qz-mono">{{ memFree }}</span></div>
		</div>

		<div class="qzd-gauge">
			<div class="qzd-gauge-top"><span>{{ t('Storage') }}</span><span class="v">{{ fmtBytes(sys.rootfs.used) }} / {{ fmtBytes(sys.rootfs.total) }}<span class="pct">{{ fmtPct(sys.rootfs.pct) }}</span></span></div>
			<div class="qzd-track"><i :class="tone(sys.rootfs.pct)" :style="{ width: Math.min(100, Math.max(0, sys.rootfs.pct || 0)) + '%' }"></i></div>
			<div class="qzd-gauge-sub">{{ t('Free') }} <span class="qz-mono">{{ rootFree }}</span></div>
		</div>

		<div class="qzd-vitals">
			<div><div class="k">{{ t('1 min load') }}</div><div class="v">{{ loadText[0] }}</div></div>
			<div><div class="k">{{ t('5 min') }}</div><div class="v">{{ loadText[1] }}</div></div>
			<div><div class="k">{{ t('15 min') }}</div><div class="v">{{ loadText[2] }}</div></div>
			<div><div class="k">{{ t('Swap') }}</div><div class="v">{{ swapText }}</div></div>
		</div>

		<div class="qzd-sys-foot">
			<span><span class="qz-mono">{{ sys.procs != null ? sys.procs : '—' }}</span> {{ t('Processes') }}</span>
			<span class="qzd-sep">·</span>
			<span>{{ t('Uptime') }} <span class="qz-mono">{{ fmtUptime(props.payload.host && props.payload.host.uptime) }}</span></span>
		</div>
	</template>
</template>
