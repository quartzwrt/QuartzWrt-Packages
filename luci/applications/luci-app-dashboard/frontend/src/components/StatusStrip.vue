<script setup>
/* 状态条：一屏三问的第一问「现在能用吗」。
 * 上行 / 蜂窝 / 设备 / 注意；点格子跳到对应卡片；缺蜂窝时自动 3 列。 */
import { computed } from 'vue';
import { Dot } from './primitives.js';
import { maskIp, fmtRate, fmtAgo } from '../lib/format.js';
import { bandixActiveCount } from '../lib/layout.js';

const props = defineProps({
	payload: { type: Object, required: true },
	host: { type: Object, default: () => ({}) },
	hasServices: { type: Boolean, default: false },
	hasDocker: { type: Boolean, default: false }
});
const t = (s) => (props.host.t ? props.host.t(s) : s);
const SVC_NAMES = { openclash: 'OpenClash', bandix: 'Bandix', tailscale: 'Tailscale', qmodem: 'QuartzModem' };
const deviceLabel = (n) => n + ' ' + t(n === 1 ? 'device online' : 'devices online');

const p = computed(() => props.payload);
const wan = computed(() => (p.value.net && p.value.net.wan) || null);

const cellular = computed(() => {
	const c = p.value.cellular;
	if (!c || c.available !== true || !Array.isArray(c.modems) || !c.modems.length) return null;
	return c.modems[0];
});
const cellularBackup = computed(() => {
	const w = wan.value;
	return !(w && w.ifname && String(w.ifname).startsWith('wwan'));
});
const cellularSub = computed(() => {
	const m = cellular.value;
	if (!m) return '';
	const sig = (m.signal && m.signal.rsrp != null) ? 'RSRP ' + m.signal.rsrp + ' dBm' : '';
	return [sig, m.network_mode].filter(Boolean).join(' · ');
});

const clients = computed(() => p.value.clients || null);
const bandixActive = computed(() => bandixActiveCount(p.value));
const recent = computed(() => {
	const items = (clients.value && Array.isArray(clients.value.items)) ? clients.value.items : [];
	if (!items.length) return '';
	const first = items[0];
	return (first.host || first.ip || first.mac || '') + ' · ' + fmtAgo(Math.max(0, (p.value.ts || 0) - first.last_seen), t);
});

/* 注意力：容器不健康 / OpenClash 核心可更新 / collector errors */
const issues = computed(() => {
	const out = [];
	const d = p.value.docker;
	if (d && d.available !== false && Array.isArray(d.unhealthy) && d.unhealthy.length)
		out.push({ text: t('Unhealthy') + ': ' + d.unhealthy.join(', '), href: props.hasDocker ? '#docker' : null });
	const oc = p.value.services && p.value.services.openclash;
	if (oc && oc.core_update)
		out.push({ text: t('Core update available') + ' ' + oc.core_update, href: props.hasServices ? '#services' : null });
	Object.keys(p.value.services || {}).forEach((key) => {
		if (key === 'dockerd') return;
		const s = p.value.services[key];
		/* 手动停用（enabled=false，如 OpenClash 开关关掉）不是异常，不进"注意" */
		if (s && s.running === false && s.enabled !== false)
			out.push({ text: (SVC_NAMES[key] || s.title || key) + ' ' + t('stopped'), href: props.hasServices ? '#services' : null });
	});
	(p.value.errors || []).forEach((e) => out.push({ text: e, href: props.hasServices ? '#services' : null }));
	return out;
});
const attentionHref = computed(() => {
	for (const i of issues.value) if (i.href) return i.href;
	return null;
});
const attentionText = computed(() => issues.value.length
	? issues.value.length + ' ' + t(issues.value.length === 1 ? 'item needs attention' : 'items need attention')
	: t('No issues'));
const attentionSub = computed(() => issues.value.length
	? issues.value.slice(0, 2).map((i) => i.text).join(' · ')
	: t('All services running normally'));
const attentionTone = computed(() => (issues.value.length ? 'warn' : 'ok'));

const wanRate = computed(() => {
	if (!wan.value) return '';
	return fmtRate(wan.value.rx_bps || 0) + ' / ' + fmtRate(wan.value.tx_bps || 0);
});
</script>

<template>
	<section class="qzd-statusbar" :class="{ 'qzd-status-3': !cellular }" aria-label="Status summary">
		<a class="qzd-status-cell" href="#uplink">
			<div class="qzd-status-k">
				<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.5 2.6 3.8 5.6 3.8 9S14.5 18.4 12 21c-2.5-2.6-3.8-5.6-3.8-9S9.5 5.6 12 3Z"/></svg>
				{{ t('Uplink') }}<span class="qzd-status-arrow" aria-hidden="true">&rarr;</span>
			</div>
			<div class="qzd-status-v">
				<span class="main">{{ t(wan && wan.up ? 'online' : 'offline') }}</span>
				<span v-if="wan" class="qz-mono">{{ wan.ifname }} &middot; {{ wan.proto }}</span>
			</div>
			<div class="qzd-status-sub qz-mono">{{ wan && wan.ipv4 ? maskIp(wan.ipv4) : '—' }}<template v-if="wanRate"> &middot; {{ wanRate }}</template></div>
		</a>

		<a v-if="cellular" class="qzd-status-cell" href="#cellular">
			<div class="qzd-status-k">
				<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 20h14M12 20v-7"/><path d="M8.5 13a5 5 0 0 1 7 0M6 10a9 9 0 0 1 12 0"/><circle cx="12" cy="20" r=".8" fill="currentColor" stroke="none"/></svg>
				{{ t('Cellular') }}<span class="qzd-status-arrow" aria-hidden="true">&rarr;</span>
			</div>
			<div class="qzd-status-v">
				<span class="main">{{ t(cellular.registered ? 'Registered' : 'Not registered') }}</span>
				<span>{{ cellularBackup ? t('Backup uplink') : t('Primary uplink') }}</span>
			</div>
			<div class="qzd-status-sub">{{ cellularSub }}</div>
		</a>

		<a class="qzd-status-cell" href="#devices">
			<div class="qzd-status-k">
				<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="4" width="18" height="12" rx="2"/><path d="M8 20h8M12 16v4"/></svg>
				{{ t('Clients') }}<span class="qzd-status-arrow" aria-hidden="true">&rarr;</span>
			</div>
			<div class="qzd-status-v">
				<span class="main">{{ deviceLabel(clients ? clients.total : 0) }}</span>
				<span v-if="bandixActive != null">{{ bandixActive }} {{ t('active') }}</span>
			</div>
			<div class="qzd-status-sub">{{ recent || t('No devices connected yet') }}</div>
		</a>

		<component :is="attentionHref ? 'a' : 'div'" class="qzd-status-cell qzd-status-attention" :href="attentionHref || undefined">
			<div class="qzd-status-k">
				<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 4 3 20h18L12 4Z"/><path d="M12 10v4M12 17h.01"/></svg>
				{{ t('Attention') }}<span v-if="attentionHref" class="qzd-status-arrow" aria-hidden="true">&rarr;</span>
			</div>
			<div class="qzd-status-v"><Dot :state="attentionTone" /><span class="main">{{ attentionText }}</span></div>
			<div class="qzd-status-sub">{{ attentionSub }}</div>
		</component>
	</section>
</template>
