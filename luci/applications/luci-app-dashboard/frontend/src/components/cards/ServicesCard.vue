<script setup>
/* 服务与核心：按 payload.services 的实际键渲染（开放映射）。
 * 已知键固定顺序 + title 兜底；未装键不渲染；running=false 显示 stopped。
 * 只有 quartz-daemon 时整卡隐藏（由注册表 visible 谓词与 lib/layout.js 保证），
 * 采集状态留在页面页脚。 */
import { computed } from 'vue';
import { Dot } from '../primitives.js';

const props = defineProps({ payload: { type: Object, required: true }, host: { type: Object, default: () => ({}) } });
const t = (s) => (props.host.t ? props.host.t(s) : s);

const services = computed(() => props.payload.services || {});
const modemCount = computed(() => {
	const c = props.payload.cellular;
	return (c && c.available === true && Array.isArray(c.modems)) ? c.modems.length : 0;
});

function pageHref(page) {
	if (!page || !props.host.hasPage || !props.host.hasPage(page)) return null;
	return props.host.url ? props.host.url(page) : null;
}

/* 已知键：显示名 / 说明 / 深链；未知键用 title || id 兜底 */
const KNOWN = ['openclash', 'bandix', 'tailscale', 'qmodem'];

/* 停止态文案：enabled=false 是用户手动停用（契约 §3.6 加法字段），不算异常 */
const stoppedText = (s) => (s.enabled === false ? t('Disabled') : t('stopped'));
const runningValue = (s, v) => (s.running ? (v || t('running')) : stoppedText(s));

const rows = computed(() => {
	const p = props.payload;
	const svc = services.value;
	const out = [];

	/* Docker 行：Docker 卡可用时作为快捷入口（容器数/不健康） */
	const d = p.docker;
	if (d && d.available !== false) {
		const unhealthy = Array.isArray(d.unhealthy) ? d.unhealthy.length : 0;
		out.push({
			id: 'docker', name: 'Docker', running: true, enabled: true,
			value: d.running + ' / ' + d.total + ' ' + t('running'),
			note: unhealthy ? unhealthy + ' ' + t('Unhealthy') : '',
			noteTone: unhealthy ? 'warn' : '',
			href: '#docker', internal: true
		});
	}

	const meta = {
		openclash: {
			name: 'OpenClash',
			value: (s) => runningValue(s, s.core),
			note: (s) => (s.core_update ? t('Core update available') + ' ' + s.core_update : ''),
			noteTone: () => 'warn',
			href: () => pageHref('admin/services/openclash')
		},
		bandix: {
			name: 'Bandix',
			value: (s) => runningValue(s, s.core),
			note: () => (props.payload.bandix && props.payload.bandix.available === true ? '' : t('Traffic detail disabled')),
			noteTone: () => 'warn',
			href: () => pageHref('admin/network/bandix')
		},
		tailscale: {
			name: 'Tailscale',
			value: (s) => runningValue(s, s.version),
			note: (s) => {
				const parts = [];
				if (s.peers_online != null) parts.push(s.peers_online + ' ' + t('Peers online'));
				if (s.backend_state) parts.push(s.backend_state);
				return parts.join(' · ');
			},
			href: () => pageHref('admin/vpn/tailscale')
		},
		qmodem: {
			name: 'QuartzModem',
			value: (s) => runningValue(s),
			note: () => {
				const parts = ['5G 模组'];
				if (modemCount.value) parts.push(modemCount.value + ' ' + t(modemCount.value === 1 ? 'modem' : 'modems'));
				return parts.join(' · ');
			},
			href: () => pageHref('admin/modem/qmodem')
		}
	};

	for (const key of KNOWN) {
		const s = svc[key];
		if (!s) continue;
		const m = meta[key];
		out.push({
			id: key,
			name: m.name,
			running: !!s.running,
			enabled: s.enabled !== false,
			value: m.value(s),
			note: m.note(s),
			noteTone: m.noteTone ? m.noteTone(s) : '',
			href: m.href(s)
		});
	}

	/* 未知键：显示 title（daemon probes.d 可带）或键名，保持前向兼容 */
	Object.keys(svc).sort().forEach((key) => {
		if (KNOWN.indexOf(key) >= 0 || key === 'dockerd') return;
		const s = svc[key];
		if (!s) return;
		out.push({
			id: key,
			name: s.title || key,
			running: !!s.running,
			enabled: s.enabled !== false,
			value: runningValue(s),
			note: '',
			href: pageHref('admin/services/' + key)
		});
	});
	return out;
});

const runningCount = computed(() => rows.value.filter((r) => r.running).length);
const countText = computed(() => {
	/* 分母排除手动停用项：2 / 2 运行中，而不是 2 / 3 */
	const total = rows.value.filter((r) => r.enabled !== false).length;
	return runningCount.value === total
		? runningCount.value + ' ' + t('services running')
		: runningCount.value + ' / ' + total + ' ' + t('running');
});
</script>

<template>
	<div class="qzd-card-meta">
		<span class="qzd-card-note">{{ countText }}</span>
	</div>

	<div class="qzd-svc-list">
		<div v-for="row in rows" :key="row.id" class="qzd-svc-row" :class="'qzd-svc-' + row.id">
			<div class="qzd-svc-top">
				<Dot :state="row.running ? 'ok' : (row.enabled ? 'err' : '')" />
				<span class="qzd-svc-name">{{ row.name }}</span>
				<a v-if="row.href" class="qzd-svc-arrow" :href="row.href" :aria-label="t('Details') + ' · ' + row.name">&rarr;</a>
			</div>
			<div class="qzd-svc-sub">
				<span class="qz-mono">{{ row.value }}</span>
				<span v-if="row.note" :class="row.noteTone === 'warn' ? 'qzd-warn-text' : ''">{{ row.note }}</span>
			</div>
		</div>
		<div v-if="!rows.length" class="qzd-empty">{{ t('No services detected') }}</div>
	</div>

	<div class="qzd-svc-foot">
		<Dot state="ok" />quartz-daemon · {{ t('collect') }} {{ payload.interval }}s
		<template v-if="payload.collect_ms != null"> · {{ t('last') }} {{ payload.collect_ms }}ms</template>
	</div>
</template>
