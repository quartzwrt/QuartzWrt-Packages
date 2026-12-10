<script setup>
/* 上行链路：Internet → WAN → 本机 → LAN 路径 + 备用蜂窝分支 + 2 分钟吞吐。
 * 合并旧 Hero 的 WAN 摘要与旧网络卡，地址只在这里和状态条各出现一次。 */
import { computed } from 'vue';
import { Dot, IpValue, Sparkline } from '../primitives.js';
import { fmtRate, fmtUptime } from '../../lib/format.js';
import { operatorName } from '@shared/operators.js';
import { bandixActiveCount, wanIsCellular } from '../../lib/layout.js';

const props = defineProps({ payload: { type: Object, required: true }, host: { type: Object, default: () => ({}) } });
const t = (s) => (props.host.t ? props.host.t(s) : s);

const net = computed(() => props.payload.net || {});
const wan = computed(() => net.value.wan || null);
const clients = computed(() => props.payload.clients || null);
const hostInfo = computed(() => props.payload.host || {});

const modem = computed(() => {
	const c = props.payload.cellular;
	return (c && c.available === true && Array.isArray(c.modems) && c.modems.length) ? c.modems[0] : null;
});
/* 默认路由由模组数据面承载（qmodem eth2 / wwan*）时，蜂窝是主上行而不是备用 */
const wanCellular = computed(() => wanIsCellular(wan.value));
const branchPrimary = wanCellular;
const branchRates = computed(() => {
	const d = modem.value && modem.value.dial;
	if (!d || !d.running) return null;
	return { rx: parts(d.rx_bps || 0), tx: parts(d.tx_bps || 0) };
});
const branchTitle = computed(() => {
	const m = modem.value;
	if (!m) return '';
	const op = operatorName(m.operator || (m.sim && m.sim.isp));
	return [m.network_mode, op].filter(Boolean).join(' · ');
});

const lanIf = computed(() => {
	const items = (clients.value && Array.isArray(clients.value.items)) ? clients.value.items : [];
	return (items[0] && items[0].iface) || 'br-lan';
});
const lanActive = computed(() => bandixActiveCount(props.payload));

function parts(bps) {
	const s = fmtRate(bps || 0);
	const i = s.lastIndexOf(' ');
	return { n: s.slice(0, i), u: s.slice(i + 1) };
}
const down = computed(() => parts(wan.value && wan.value.rx_bps));
const up = computed(() => parts(wan.value && wan.value.tx_bps));
const axisRate = (bps) => (bps ? fmtRate(bps) : '0');
const series = computed(() => (net.value && net.value.series) || null);
const peak = computed(() => {
	const s = series.value && Array.isArray(series.value.rx) ? series.value.rx : [];
	const tx = series.value && Array.isArray(series.value.tx) ? series.value.tx : [];
	const current = (wan.value && wan.value.rx_bps) || 0;
	return fmtRate(Math.max(current, ...s, ...tx));
});
</script>

<template>
	<div class="qzd-card-meta">
		<span class="qzd-chip" :class="wan && wan.up ? 'qzd-chip-ok' : 'qzd-chip-err'">
			<Dot :state="wan && wan.up ? 'ok' : 'err'" />{{ t(wan && wan.up ? 'online' : 'offline') }}
		</span>
	</div>

	<div class="qzd-path">
		<div class="qzd-path-node">
			<span class="qzd-picon" aria-hidden="true">
				<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.5 2.6 3.8 5.6 3.8 9S14.5 18.4 12 21c-2.5-2.6-3.8-5.6-3.8-9S9.5 5.6 12 3Z"/></svg>
			</span>
			<div class="qzd-path-name">{{ t('Internet') }}</div>
			<div class="qzd-path-val">{{ t(wan && wan.up ? 'Internet reachable' : 'Internet unreachable') }}</div>
			<div class="qzd-path-sub">IPv4<template v-if="wan && wan.ipv6"> · IPv6</template></div>
		</div>

		<div class="qzd-path-node qzd-path-active">
			<span class="qzd-picon" aria-hidden="true">
				<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M9 3v5M15 3v5M6 8h12v3a6 6 0 0 1-12 0V8ZM12 17v4"/></svg>
			</span>
			<div class="qzd-path-name">{{ t(wanCellular ? 'Cellular' : 'WAN') }}</div>
			<div class="qzd-path-val">{{ wan ? wan.ifname + ' · ' + wan.proto : '—' }}</div>
			<div class="qzd-path-sub">
				<IpValue v-if="wan && wan.ipv4" :value="wan.ipv4" :show-label="t('Click to reveal')" :hide-label="t('Click to hide')" />
				<span v-else>—</span>
			</div>
		</div>

		<div class="qzd-path-node">
			<span class="qzd-picon" aria-hidden="true">
				<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="13" width="18" height="7" rx="2"/><path d="M7 17h2M13 17h4M7 13V9M17 13V9"/></svg>
			</span>
			<div class="qzd-path-name">{{ t('This device') }}</div>
			<div class="qzd-path-val">{{ hostInfo.hostname || '—' }}</div>
			<div class="qzd-path-sub">{{ t('Uptime') }} <span class="qz-mono">{{ fmtUptime(hostInfo.uptime || 0) }}</span></div>
		</div>

		<div class="qzd-path-node">
			<span class="qzd-picon" aria-hidden="true">
				<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="5" r="2"/><circle cx="5" cy="18" r="2"/><circle cx="19" cy="18" r="2"/><path d="M12 7v4M12 11l-5.5 5M12 11l5.5 5"/></svg>
			</span>
			<div class="qzd-path-name">LAN</div>
			<div class="qzd-path-val">{{ lanIf }}</div>
			<div class="qzd-path-sub">
				<template v-if="lanActive !== null">{{ lanActive }} {{ t('active') }}</template>
				<template v-else>{{ clients ? clients.total : 0 }} {{ t('devices online') }}</template>
			</div>
		</div>
	</div>

	<div v-if="modem" class="qzd-branch">
		<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 20h14M12 20v-7"/><path d="M8.5 13a5 5 0 0 1 7 0M6 10a9 9 0 0 1 12 0"/><circle cx="12" cy="20" r=".8" fill="currentColor" stroke="none"/></svg>
		<span class="qzd-branch-k">{{ t(branchPrimary ? 'Primary uplink' : 'Backup uplink') }}</span>
		<span class="qzd-branch-v">{{ branchTitle }}</span>
		<span class="qzd-chip" :class="modem.dial && modem.dial.running ? 'qzd-chip-ok' : ''">
			<Dot :state="modem.dial && modem.dial.running ? 'ok' : 'warn'" />{{ t(modem.dial && modem.dial.running ? 'Connected' : 'Disconnected') }}
		</span>
		<span v-if="branchRates" class="qzd-branch-rate qz-mono">&darr; {{ branchRates.rx.n }} {{ branchRates.rx.u }} · &uarr; {{ branchRates.tx.n }} {{ branchRates.tx.u }}</span>
		<a class="qzd-branch-link" href="#cellular">{{ t('Details') }} &rarr;</a>
	</div>

	<div class="qzd-rates">
		<div class="qzd-rate qzd-rate-down">
			<div class="k"><i aria-hidden="true"></i>{{ t('Download') }}</div>
			<div class="v"><span>{{ down.n }}</span><small>{{ down.u }}</small></div>
		</div>
		<div class="qzd-rate qzd-rate-up">
			<div class="k"><i aria-hidden="true"></i>{{ t('Upload') }}</div>
			<div class="v"><span>{{ up.n }}</span><small>{{ up.u }}</small></div>
		</div>
		<div class="qzd-peak">{{ t('2 min peak') }}<br><b class="qz-mono">{{ peak }}</b></div>
	</div>

	<div class="qzd-chart">
		<Sparkline :series="series" :rx="(wan && wan.rx_bps) || 0" :tx="(wan && wan.tx_bps) || 0"
			axis :axis-format="axisRate" :height="120" />
	</div>
	<div class="qzd-chart-x" aria-hidden="true"><span>{{ t('2 min ago') }}</span><span>{{ t('1 min ago') }}</span><span>{{ t('now') }}</span></div>
	<div class="qzd-chart-foot">
		<span>{{ t('Last 2 minutes · every 1 second · daemon ring buffer') }}</span>
		<span v-if="wan && wan.ipv6">WAN <span class="qz-mono">{{ wan.ifname }}</span> · IPv6
			<IpValue :value="wan.ipv6" :show-label="t('Click to reveal')" :hide-label="t('Click to hide')" /></span>
	</div>
</template>
