<script setup>
/* 设备与流量：presence（clients）摘要 + Bandix 流量表；Bandix 缺失时整表回退 clients。
 * 同一对象两个镜头，避免旧版「在线设备」与「流量明细」两张全宽表重复。
 * 数据契约 §3.5 / §3.7；卡片不自行取数。 */
import { computed } from 'vue';
import { Dot } from '../primitives.js';
import { fmtRate, fmtBytes, fmtAgo } from '../../lib/format.js';
import { isSelfDevice, bandixActiveCount } from '../../lib/layout.js';

const props = defineProps({ payload: { type: Object, required: true }, host: { type: Object, default: () => ({}) } });
const t = (s) => (props.host.t ? props.host.t(s) : s);
const deviceLabel = (n) => n + ' ' + t(n === 1 ? 'device online' : 'devices online');

const b = computed(() => {
	const v = props.payload.bandix;
	return v && v.available === true ? v : null;
});
const c = computed(() => props.payload.clients || null);
const top = computed(() => (b.value && Array.isArray(b.value.top) ? b.value.top : []));
const items = computed(() => (c.value && Array.isArray(c.value.items) ? c.value.items : []));
/* 表格与计数都按「客户端设备」口径：去掉 bandix 设备表里的路由器自身行 */
const rows = computed(() => top.value.filter((it) => !isSelfDevice(it, props.payload)));
const hasTraffic = computed(() => rows.value.length > 0);
const activeCount = computed(() => bandixActiveCount(props.payload));

/* clients（DHCP/ARP 侧）主机名按 MAC 建索引：bandix 的 host 可能为空或带 DNS 域名
 * （"Xiaomi-13.lan"），这里统一优先用 clients 的干净名字，再退 bandix、IP、MAC。 */
const clientHosts = computed(() => {
	const out = {};
	items.value.forEach((it) => {
		if (it.mac) out[String(it.mac).toLowerCase()] = it.host || '';
	});
	return out;
});

const recent = computed(() => items.value.slice(0, 3).map((it) => ({
	name: it.host || it.ip || it.mac,
	ago: fmtAgo(Math.max(0, (props.payload.ts || 0) - it.last_seen), t)
})));
const totalPct = computed(() => rows.value.reduce((a, it) => a + (Number(it.pct) || 0), 0));

const policy = (it) => {
	if (it.wl) return { text: t('Whitelisted'), tone: 'ok' };
	if (it.sch) return { text: t('Limits:') + ' ' + it.sch, tone: 'warn' };
	if (it.q) return { text: t('Quota'), tone: '' };
	return { text: t('Default'), tone: '' };
};
const name = (it) => {
	const clean = (s) => String(s || '').replace(/\.lan$/i, '');
	const byMac = clientHosts.value[String(it.mac || '').toLowerCase()];
	return clean(byMac || it.host) || it.ip || it.mac;
};
const agoOf = (it) => fmtAgo(Math.max(0, (props.payload.ts || 0) - it.last_seen), t);

const routesHref = computed(() => {
	if (!props.host.hasPage || !props.host.hasPage('admin/status/routes')) return null;
	return props.host.url ? props.host.url('admin/status/routes') : null;
});
</script>

<template>
	<div class="qzd-card-meta">
		<span class="qzd-chip" :class="items.length ? 'qzd-chip-ok' : ''">
			<Dot :state="items.length ? 'ok' : ''" />{{ deviceLabel(c ? c.total : 0) }}
		</span>
		<span v-if="activeCount != null" class="qzd-card-note">{{ activeCount }} {{ t('active') }}</span>
		<span v-if="!b" class="qzd-card-note">{{ t('Bandix not enabled') }}</span>
	</div>

	<div v-if="recent.length" class="qzd-activity">
		<span class="k">{{ t('Recently active') }}</span>
		<span class="names">
			<template v-for="(r, i) in recent" :key="r.name + i">
				<span v-if="i" class="qzd-sep"> · </span>{{ r.name }}（{{ r.ago }}）
			</template>
		</span>
	</div>

	<template v-if="hasTraffic">
		<div class="qzd-mini-stats">
			<span v-if="b.conn" class="g">{{ t('Connections') }} <b>{{ b.conn.total }}</b> <span>TCP {{ b.conn.tcp }} · UDP {{ b.conn.udp }}</span></span>
			<span v-if="b.conn && (b.dns || b.limits)" class="qzd-vsep" aria-hidden="true"></span>
			<span v-if="b.dns" class="g">{{ t('DNS queries') }} <b>{{ b.dns.queries }}</b></span>
			<span v-if="b.dns && b.limits" class="qzd-vsep" aria-hidden="true"></span>
			<span v-if="b.limits" class="g">{{ t('Default rate limit') }} <b>{{ b.limits.default_rx_bps ? fmtRate(b.limits.default_rx_bps) : t('unlimited') }}</b> <span>/ {{ b.limits.default_tx_bps ? fmtRate(b.limits.default_tx_bps) : t('unlimited') }}</span></span>
			<span v-if="b.limits" class="qzd-vsep" aria-hidden="true"></span>
			<span v-if="b.limits" class="g">{{ t('Policies') }} <b>{{ b.limits.whitelist_count || 0 }}</b> {{ t('Whitelist') }} · <b>{{ b.limits.schedule_count || 0 }}</b> {{ t('Schedules') }} · <b>{{ b.limits.quota_count || 0 }}</b> {{ t('Quotas') }}</span>
		</div>

		<table class="qzd-table qzd-devices-table qzd-traffic-table">
			<thead>
				<tr>
					<th class="qzd-w-dev">{{ t('Device') }}</th>
					<th class="qzd-num qzd-w-rate">{{ t('Download') }}</th>
					<th class="qzd-num qzd-w-rate">{{ t('Upload') }}</th>
					<th class="qzd-num qzd-w-total">{{ t('Total') }}</th>
					<th class="qzd-num qzd-w-share">{{ t('Share') }}</th>
					<th class="qzd-w-policy">{{ t('Policy') }}</th>
				</tr>
			</thead>
			<tbody>
				<tr v-for="it in rows" :key="it.mac">
					<td class="qzd-dev"><b>{{ name(it) }}</b><span>{{ it.mac }}</span></td>
					<td class="qzd-num">{{ fmtRate(it.rx_r || 0) }}</td>
					<td class="qzd-num">{{ fmtRate(it.tx_r || 0) }}</td>
					<td class="qzd-num">{{ fmtBytes((it.rx_b || 0) + (it.tx_b || 0)) }}</td>
					<td class="qzd-num">{{ Number(it.pct || 0).toFixed(1) }}%</td>
					<td><span class="qzd-policy"><Dot :state="policy(it).tone" />{{ policy(it).text }}</span></td>
				</tr>
			</tbody>
		</table>

		<div class="qzd-table-foot">
			<span>{{ deviceLabel(c ? c.total : 0) }} · {{ t('Top %d share').replace('%d', rows.length) }} <span class="qz-mono">{{ totalPct.toFixed(1) }}%</span> · {{ t('Bandix slow lane · 10s') }}</span>
			<a v-if="routesHref" class="qzd-more" :href="routesHref">{{ t('View all') }} &rarr;</a>
		</div>
	</template>

	<template v-else-if="items.length">
		<table class="qzd-table qzd-devices-table qzd-clients-table">
			<thead>
				<tr>
					<th class="qzd-w-dev">{{ t('Device') }}</th>
					<th>IP</th>
					<th>{{ t('Interface') }}</th>
					<th class="qzd-num">{{ t('Last seen') }}</th>
				</tr>
			</thead>
			<tbody>
				<tr v-for="it in items.slice(0, 8)" :key="it.mac">
					<td class="qzd-dev"><b>{{ it.host || it.ip || it.mac }}</b><span>{{ it.mac }}</span></td>
					<td class="qz-mono">{{ it.ip }}</td>
					<td>{{ it.iface }}</td>
					<td class="qzd-num">{{ agoOf(it) }}</td>
				</tr>
			</tbody>
		</table>
		<div class="qzd-table-foot">
			<span>{{ deviceLabel(c.total) }} · {{ t('Sorted by last seen') }}</span>
			<a v-if="routesHref" class="qzd-more" :href="routesHref">{{ t('View all') }} &rarr;</a>
		</div>
	</template>

	<div v-else class="qzd-empty-block">
		<div class="t">{{ t('No devices connected yet') }}</div>
		<p>{{ t('Devices appear here after joining the LAN or Wi-Fi; per-device traffic requires Bandix.') }}</p>
		<a v-if="routesHref" class="qzd-more" :href="routesHref">{{ t('View routes') }} &rarr;</a>
	</div>
</template>
