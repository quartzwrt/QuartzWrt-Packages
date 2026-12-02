<script setup>
/* 蜂窝卡（重构版）：状态头 + 信号 / 服务小区 / 拨号 / 用量与 SIM 四栏 + 硬件设置折叠。
 * 数据面 = daemon cellular 慢刷节（契约 §3.9）；敏感信息（IMEI/IMSI/ICCID）不进快照。
 * 前端接替为 luci-app-quartzmodem（路由仍 admin/modem/qmodem，core 仍是 qmodem）。 */
import { computed } from 'vue';
import { Dot, EmptyState, Sparkline, ErrorChip, IpValue } from '../primitives.js';
import { fmtRate, fmtBytes, fmtTemp } from '../../lib/format.js';
import { PLMN_NAMES } from '../../lib/operators.js';
import chinaMobileLogo from '../../assets/operators/china-mobile.svg?raw';
import chinaUnicomLogo from '../../assets/operators/china-unicom.svg?raw';
import chinaTelecomLogo from '../../assets/operators/china-telecom.svg?raw';

const props = defineProps({ payload: { type: Object, required: true }, host: { type: Object, default: () => ({}) } });
const t = (s) => (props.host.t ? props.host.t(s) : s);

const LOGOS = {
	中国移动: chinaMobileLogo, 中国联通: chinaUnicomLogo, 中国电信: chinaTelecomLogo
};
const c = computed(() => props.payload.cellular);
const modems = computed(() => (c.value && Array.isArray(c.value.modems) ? c.value.modems : []));
const m = computed(() => modems.value[0] || null);
const sig = computed(() => (m.value && m.value.signal) || null);
const ci = computed(() => (m.value && m.value.cell_info) || {});
const cells = computed(() => (m.value && Array.isArray(m.value.serving_cells) ? m.value.serving_cells : []));
/* 服务小区优先 NR（NSA 的辅载波）；没有 NR 时回退第一条 */
const cell = computed(() => cells.value.find((x) => /NR/i.test(x.rat || '')) || cells.value[0] || {});
const secondary = computed(() => cells.value.find((x) => x !== cell.value) || null);
const dial = computed(() => (m.value && m.value.dial) || null);
const traffic = computed(() => (m.value && m.value.traffic) || null);
const sim = computed(() => (m.value && m.value.sim) || null);
const settings = computed(() => (m.value && m.value.settings) || {});

/* ---- 信号 ---- */
const quality = computed(() => (sig.value && sig.value.quality_pct != null ? Number(sig.value.quality_pct) : null));
const bars = computed(() => (quality.value == null ? 0 : Math.max(0, Math.min(5, Math.round(quality.value / 20)))));
const tone = computed(() => (quality.value == null ? '' : quality.value >= 70 ? 'ok' : quality.value >= 40 ? 'warn' : 'err'));
const qualityText = computed(() => {
	if (quality.value == null) return t('Unavailable');
	if (quality.value >= 70) return t('Good');
	if (quality.value >= 40) return t('Fair');
	return t('Poor');
});
const series = computed(() => (sig.value && sig.value.series && Array.isArray(sig.value.series.rsrp) ? sig.value.series.rsrp : null));
const sigSub = computed(() => {
	const s = sig.value || {};
	const withUnit = (v, unit) => (v == null ? '—' : v + ' ' + unit);
	return 'RSRQ ' + withUnit(s.rsrq, 'dB') + ' · SINR ' + withUnit(s.sinr, 'dB') + ' · RSSI ' + withUnit(s.rssi, 'dBm');
});

/* ---- 运营商 ---- */
const operator = computed(() => {
	const v = (m.value && m.value.operator) || (sim.value && sim.value.isp) || '';
	if (!v) return null;
	const name = PLMN_NAMES[v];
	return { plmn: v, name: name || v, logo: name ? LOGOS[name] : '' };
});
const operatorText = computed(() => (operator.value ? operator.value.name : '—'));

/* ---- 速率 / 用量 ---- */
const dialIpv4 = computed(() => {
	if (dial.value && dial.value.ipv4) return dial.value.ipv4;
	const wan = props.payload.net && props.payload.net.wan;
	if (wan && wan.ifname && String(wan.ifname).startsWith('wwan') && wan.ipv4) return wan.ipv4;
	return '';
});
const rxText = computed(() => (dial.value && dial.value.running ? fmtRate(dial.value.rx_bps || 0) : '—'));
const txText = computed(() => (dial.value && dial.value.running ? fmtRate(dial.value.tx_bps || 0) : '—'));
const usbModeText = computed(() => (settings.value.usb_mode ? String(settings.value.usb_mode).toUpperCase() : '—'));
const usbSpeedText = computed(() => {
	const mm = m.value;
	if (!mm || !mm.usb_speed_mbps) return '—';
	const ver = mm.usb_version ? 'USB ' + mm.usb_version + ' · ' : '';
	return ver + mm.usb_speed_mbps + ' Mbps';
});
const usage = computed(() => (traffic.value && traffic.value.available
	? {
		total: fmtBytes((traffic.value.rx_bytes || 0) + (traffic.value.tx_bytes || 0)),
		rx: fmtBytes(traffic.value.rx_bytes || 0),
		tx: fmtBytes(traffic.value.tx_bytes || 0)
	}
	: null));
const resetText = computed(() => {
	const r = traffic.value && traffic.value.reset;
	if (!r || !r.enabled) return t('No reset plan');
	const time = ('0' + (r.hour || 0)).slice(-2) + ':00';
	if ((r.type || 'monthly') === 'monthly') return t('Monthly') + ' ' + (r.day || 1) + ' · ' + time;
	if (r.type === 'weekly') return t('Weekly') + ' · ' + time;
	if (r.type === 'daily') return t('Daily') + ' · ' + time;
	return r.type + ' · ' + time;
});

/* ---- 服务小区 ---- */
const bandText = computed(() => {
	if (cell.value.band) return cell.value.band;
	const b = ci.value.band;
	if (!b) return '—';
	return /NR/i.test((m.value && m.value.network_mode) || '') ? 'n' + b : 'B' + b;
});
const bwValue = computed(() => cell.value.dl_bandwidth || ci.value.dl_bandwidth || '');
const pciText = computed(() => cell.value.pci || ci.value.pci || '—');
const arfcnText = computed(() => cell.value.channel || ci.value.arfcn || '—');
const scsText = computed(() => {
	const v = cell.value.scs || ci.value.scs;
	return v ? v + ' kHz' : '—';
});
const roleText = computed(() => cell.value.role || 'PCC');
const secondaryText = computed(() => {
	const s = secondary.value;
	if (!s) return '';
	return [s.rat, s.band, 'PCI ' + (s.pci || '—'), (s.dl_bandwidth ? s.dl_bandwidth + ' MHz' : '')].filter(Boolean).join(' · ');
});

/* ---- 细节 ---- */
const cqiText = computed(() => {
	const ul = m.value && m.value.cqi_ul != null ? m.value.cqi_ul : '—';
	const dl = m.value && m.value.cqi_dl != null ? m.value.cqi_dl : '—';
	return ul + ' / ' + dl;
});
const ambrText = computed(() => {
	const ul = m.value && m.value.ambr_ul != null ? m.value.ambr_ul : '—';
	const dl = m.value && m.value.ambr_dl != null ? m.value.ambr_dl : '—';
	return ul + ' / ' + dl + ' Mbps';
});
const voltageText = computed(() => {
	const mv = Number(m.value && m.value.voltage_mv);
	return Number.isFinite(mv) && mv > 0 ? (mv / 1000).toFixed(2) + ' V' : '—';
});
const vendorText = computed(() => {
	const v = (m.value && m.value.vendor) || '';
	return v ? v.charAt(0).toUpperCase() + v.slice(1) : '—';
});
const cellPick = (a, b) => ci.value[a] || (cell.value && cell.value[b]) || '—';
const mccMnc = computed(() => (ci.value.mcc ? ci.value.mcc + ' / ' + (ci.value.mnc || '—') : '—'));
const swText = computed(() => (sim.value ? (sim.value.switchable ? t('Yes') : t('No')) : '—'));
const lockText = computed(() => {
	const v = settings.value.lockband;
	if (Array.isArray(v)) return v.length ? v.join(', ') : t('None');
	return v || t('None');
});
</script>

<template>
	<template v-if="c && m">
		<div class="qzd-card-meta">
			<span class="qzd-chip" :class="m.registered ? 'qzd-chip-ok' : 'qzd-chip-err'">
				<Dot :state="m.registered ? 'ok' : 'err'" />{{ t(m.registered ? 'Registered' : 'Not registered') }}
			</span>
			<span v-if="operator" class="qzd-op">
				<span v-if="operator.logo" class="qzd-op-logo" :title="operator.name" v-html="operator.logo"></span>
				<span>{{ operatorText }}</span><span class="qz-mono">{{ operator.plmn }}</span>
			</span>
			<span v-if="m.network_mode" class="qzd-chip">{{ m.network_mode }}</span>
			<span v-if="m.network_type" class="qzd-chip qzd-muted">{{ m.network_type }}</span>
		</div>

		<div class="qzd-cell-grid">
			<div class="qzd-cell-block">
				<div class="qzd-cell-label">{{ t('Signal') }}</div>
				<div class="qzd-sig-quality">
					<Dot :state="tone" />{{ qualityText }}
					<span class="qzd-meter" :class="tone" aria-hidden="true"><i v-for="n in 5" :key="n" :class="{ on: n <= bars }"></i></span>
				</div>
				<div class="qzd-sig-v">{{ sig && sig.rsrp != null ? sig.rsrp : '—' }}<small>dBm</small></div>
				<div class="qzd-sig-sub">{{ sigSub }}</div>
				<Sparkline v-if="series" :values="series" fill :height="46" class="qzd-sig-chart" />
			</div>

			<div class="qzd-cell-block">
				<div class="qzd-cell-label">{{ t('Serving cell') }}</div>
				<div class="qzd-cell-big">{{ bandText }}<small v-if="bwValue">{{ bwValue }} MHz</small></div>
				<div class="qzd-cell-line">{{ roleText }} · PCI <span class="qz-mono">{{ pciText }}</span> · ARFCN <span class="qz-mono">{{ arfcnText }}</span></div>
				<div class="qzd-cell-line">SCS <span class="qz-mono">{{ scsText }}</span><template v-if="cell.rat"> · {{ cell.rat }}</template></div>
				<div v-if="secondaryText" class="qzd-cell-sep"></div>
				<div v-if="secondaryText" class="qzd-cell-line">{{ secondaryText }}</div>
			</div>

			<div class="qzd-cell-block">
				<div class="qzd-cell-label">{{ t('Dial') }}</div>
				<div class="qzd-sig-quality"><Dot :state="dial && dial.running ? 'ok' : 'warn'" />{{ t(dial && dial.running ? 'Connected' : 'Disconnected') }}</div>
				<div class="qzd-cell-big">{{ rxText }}<small>&darr;</small></div>
				<div class="qzd-cell-line">
					<IpValue v-if="dialIpv4" :value="dialIpv4" :show-label="t('Click to reveal')" :hide-label="t('Click to hide')" />
					<span v-else>—</span>
					· {{ t('Uplink') }} <span class="qz-mono">{{ txText }}</span>
				</div>
				<div class="qzd-cell-line">{{ usbModeText }}<template v-if="settings.prefer"> · {{ t('Preference') }} {{ settings.prefer }}</template></div>
			</div>

			<div class="qzd-cell-block">
				<div class="qzd-cell-label">{{ t('This month') }}</div>
				<template v-if="usage">
					<div class="qzd-cell-big">{{ usage.total }}</div>
					<div class="qzd-cell-line">&darr; {{ usage.rx }} · &uarr; {{ usage.tx }}</div>
					<div class="qzd-cell-line">{{ resetText }}</div>
				</template>
				<div v-else class="qzd-cell-big qzd-muted">{{ t('Not supported') }}</div>
				<div v-if="sim" class="qzd-cell-sep"></div>
				<div v-if="sim" class="qzd-cell-line">SIM {{ sim.status || '—' }} · {{ t('slot') }} <span class="qz-mono">{{ sim.slot || '—' }}</span> · {{ t(swText === t('Yes') ? 'Switchable' : 'Not supported') }}</div>
				<div v-if="m.temp_c != null" class="qzd-cell-line">{{ t('Temperature') }} <span class="qz-mono">{{ fmtTemp(m.temp_c) }}</span></div>
			</div>
		</div>

		<details class="qzd-cell-more">
			<summary>{{ t('Hardware & settings') }}<span class="qzd-chev" aria-hidden="true"></span></summary>
			<div class="qzd-kv4">
				<div><div class="k">{{ t('Manufacturer') }}</div><div class="v">{{ vendorText }} {{ m.model || '' }}</div></div>
				<div><div class="k">{{ t('Revision') }}</div><div class="v">{{ m.firmware || '—' }}</div></div>
				<div><div class="k">{{ t('AT Port') }}</div><div class="v">{{ m.at_port || '—' }}</div></div>
				<div><div class="k">{{ t('Voltage') }}</div><div class="v">{{ voltageText }}</div></div>
				<div><div class="k">{{ t('Network Type') }}</div><div class="v">{{ m.network_type || '—' }}</div></div>
				<div><div class="k">{{ t('Duplex') }}</div><div class="v">{{ cellPick('duplex', 'duplex') }}</div></div>
				<div><div class="k">{{ t('MCC / MNC') }}</div><div class="v">{{ mccMnc }}</div></div>
				<div><div class="k">{{ t('TAC') }}</div><div class="v">{{ cellPick('tac', 'tac') }}</div></div>
				<div><div class="k">{{ t('Cell ID') }}</div><div class="v">{{ cellPick('cell_id', 'cell_id') }}</div></div>
				<div><div class="k">{{ t('CQI UL / DL') }}</div><div class="v">{{ cqiText }}</div></div>
				<div><div class="k">{{ t('AMBR UL / DL') }}</div><div class="v">{{ ambrText }}</div></div>
				<div><div class="k">{{ t('USB speed') }}</div><div class="v">{{ usbSpeedText }}</div></div>
				<div><div class="k">{{ t('Preference') }}</div><div class="v">{{ settings.prefer || '—' }}</div></div>
				<div><div class="k">{{ t('Band lock') }}</div><div class="v">{{ lockText }}</div></div>
			</div>
		</details>

		<ErrorChip v-if="c.errors && c.errors.length" :msg="c.errors.join('; ')" />
		<div class="qzd-cell-foot">
			<span>{{ t('IMEI / IMSI / ICCID stay on the QuartzModem page') }}</span>
			<span class="qzd-muted">{{ t('Cellular slow lane · 10s') }}</span>
		</div>
	</template>
	<EmptyState v-else :msg="t('No cellular modem')" />
</template>
