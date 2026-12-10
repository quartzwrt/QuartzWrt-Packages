<script setup>
/* 蜂窝卡（重构版）：状态头 + 信号 / 服务小区 / 拨号 / 用量与 SIM 四栏 + 硬件设置折叠。
 * 数据面 = daemon cellular 慢刷节（契约 §3.9）；敏感信息（IMEI/IMSI/ICCID）不进快照。
 * 前端接替为 luci-app-quartzmodem（路由仍 admin/modem/qmodem，core 仍是 qmodem）。 */
import { computed } from 'vue';
import { Dot, EmptyState, ErrorChip, IpValue } from '../primitives.js';
import { fmtRate, fmtBytes, fmtTemp } from '../../lib/format.js';
import { wanIsCellular } from '../../lib/layout.js';
import { operatorMeta } from '@shared/operators.js';
import { rsrpQuality } from '@shared/format.js';

const props = defineProps({ payload: { type: Object, required: true }, host: { type: Object, default: () => ({}) } });
const t = (s) => (props.host.t ? props.host.t(s) : s);

/* ---- 数据面（契约 §3.9；敏感字段不进快照） ---- */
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

/* ---- 信号（RSRP 五档，阈值与 QuartzModem 同源 @shared/format.js） ---- */
const quality = computed(() => rsrpQuality(sig.value && sig.value.rsrp));
const bars = computed(() => quality.value.bars);
const tone = computed(() => quality.value.key);
const qualityText = computed(() => ({
	0: t('No signal'),
	1: t('Excellent'),
	2: t('Good'),
	3: t('Fair'),
	4: t('Weak'),
	5: t('Poor')
}[quality.value.grade]));
const sigVal = (k) => (sig.value && sig.value[k] != null ? sig.value[k] : '—');
const rsrpText = computed(() => sigVal('rsrp'));
const sinrText = computed(() => sigVal('sinr'));
const rsrqText = computed(() => (sig.value && sig.value.rsrq != null ? sig.value.rsrq + ' dB' : '—'));
const rssiText = computed(() => (sig.value && sig.value.rssi != null ? sig.value.rssi + ' dBm' : '—'));
/* 服务小区：RAT 取服务小区 RAT，缺省回退网络类型（NR5G/LTE 等） */
const ratText = computed(() => (cell.value && cell.value.rat) || (m.value && m.value.network_type) || '—');

/* ---- 运营商 ---- */
const operator = computed(() => {
	const v = (m.value && m.value.operator) || (sim.value && sim.value.isp) || '';
	if (!v) return null;
	const meta = operatorMeta(v);
	return { plmn: meta.plmn, name: meta.name, logo: meta.logo };
});
const operatorText = computed(() => (operator.value ? operator.value.name : '—'));

/* ---- 速率 / 用量 ---- */
const dialIpv4 = computed(() => {
	if (dial.value && dial.value.ipv4) return dial.value.ipv4;
	const wan = props.payload.net && props.payload.net.wan;
	if (wanIsCellular(wan) && wan.ipv4) return wan.ipv4;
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
const tacText = computed(() => cellPick('tac', 'tac'));
const cellIdText = computed(() => cellPick('cell_id', 'cell_id'));
/* SIM 槽位：Fibocom GTDUALSIM 为 0 基（App 侧同一判据），展示统一 1 基；非数字原样 */
const simSlotText = computed(() => {
	const s = sim.value && sim.value.slot;
	if (s == null || s === '') return '—';
	const n = Number(s);
	if (!Number.isFinite(n)) return String(s);
	return String(/fibocom/i.test((m.value && m.value.vendor) || '') ? n + 1 : n);
});
const swText = computed(() => (!sim.value ? '—' : t(sim.value.switchable ? 'Switchable' : 'Not supported')));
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
			<span v-if="m.temp_c != null" class="qzd-chip qzd-muted">{{ fmtTemp(m.temp_c) }}</span>
		</div>

		<div class="qzd-cell-grid">
			<div class="qzd-cell-block">
				<div class="qzd-cell-label">{{ t('Signal') }}</div>
				<div class="qzd-sig-quality">
					<Dot :state="tone" />{{ qualityText }}
					<span class="qzd-meter" :class="tone" aria-hidden="true"><i v-for="n in 5" :key="n" :class="{ on: n <= bars }"></i></span>
				</div>
				<div class="qzd-sig-pair">
					<div class="qzd-sig-metric">
						<div class="v">{{ rsrpText }}<small v-if="sig && sig.rsrp != null">dBm</small></div>
						<div class="k">RSRP</div>
					</div>
					<div class="qzd-sig-metric">
						<div class="v">{{ sinrText }}<small v-if="sig && sig.sinr != null">dB</small></div>
						<div class="k">SINR</div>
					</div>
				</div>
				<div class="qzd-sig-sub">RSRQ {{ rsrqText }} · RSSI {{ rssiText }}</div>
			</div>

			<div class="qzd-cell-block">
				<div class="qzd-cell-label">{{ t('Serving cell') }}<span class="qzd-cell-role">{{ roleText }}</span></div>
				<div class="qzd-cell-big">{{ bandText }}<small v-if="bwValue">{{ bwValue }} MHz</small></div>
				<div class="qzd-cell-kv2">
					<div><span class="k">PCI</span><span class="v">{{ pciText }}</span></div>
					<div><span class="k">ARFCN</span><span class="v">{{ arfcnText }}</span></div>
					<div><span class="k">SCS</span><span class="v">{{ scsText }}</span></div>
					<div><span class="k">RAT</span><span class="v">{{ ratText }}</span></div>
				</div>
				<div v-if="tacText !== '—' || cellIdText !== '—'" class="qzd-cell-line">
					TAC <span class="qz-mono">{{ tacText }}</span> · Cell ID <span class="qz-mono">{{ cellIdText }}</span>
				</div>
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
				<div v-if="sim" class="qzd-cell-line">SIM {{ sim.status || '—' }} · {{ t('slot') }} <span class="qz-mono">{{ simSlotText }}</span> · {{ swText }}</div>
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
			<span class="qzd-muted">{{ t('Rates 1s · modem data 10s') }}</span>
		</div>
	</template>
	<EmptyState v-else :msg="t('No cellular modem')" />
</template>
