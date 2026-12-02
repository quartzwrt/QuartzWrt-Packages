<script setup>
/* 电池：电池图形 + 大号电量 + 电压/能量/化学/厂商。契约 §3.10；不可用时由注册表隐藏。
 * 4 列时上下布局；整行（缺 Docker）时握手 CSS 切为左右两区。 */
import { computed } from 'vue';
import { Dot, EmptyState } from '../primitives.js';

const props = defineProps({ payload: { type: Object, required: true }, host: { type: Object, default: () => ({}) } });
const t = (s) => (props.host.t ? props.host.t(s) : s);
const b = computed(() => props.payload.battery || null);

const statusText = computed(() => {
	const s = String((b.value && b.value.status) || 'Unknown');
	return { Charging: t('Charging'), Discharging: t('Discharging'), Full: t('Full') }[s] || t('Unknown');
});
const dotState = computed(() => {
	const v = b.value || {};
	return v.charger_online === true || v.status === 'Full' ? 'ok' : 'warn';
});
const charging = computed(() => String((b.value && b.value.status) || '') === 'Charging');
const capacity = computed(() => {
	const v = Number(b.value && b.value.capacity);
	if (!Number.isFinite(v)) return 0;
	return Math.min(100, Math.max(0, v));
});
const levelClass = computed(() => (capacity.value <= 20 ? 'is-err' : charging.value ? 'is-ok' : 'is-accent'));
const voltageText = computed(() => {
	const mv = Number(b.value && b.value.voltage_mv);
	return Number.isFinite(mv) && mv > 0 ? (mv / 1000).toFixed(2) + ' V' : '—';
});
const energyText = computed(() => {
	const now = Number(b.value && b.value.energy_now_wh);
	const full = Number(b.value && b.value.energy_full_wh);
	if (!Number.isFinite(full) || full <= 0) return '—';
	return (Number.isFinite(now) ? now : 0).toFixed(1) + ' / ' + full.toFixed(1) + ' Wh';
});
const chargeLabel = computed(() => t('Charge') + ' ' + capacity.value + '%');
</script>

<template>
	<EmptyState v-if="!b || !b.available" :msg="t('Unavailable')" />
	<template v-else>
		<div class="qzd-card-meta">
			<span class="qzd-chip" :class="dotState === 'ok' ? 'qzd-chip-ok' : 'qzd-chip-warn'">
				<Dot :state="dotState" />{{ statusText }}
			</span>
			<span class="qzd-card-note">{{ b.charger_online ? t('Plugged in') : t('Not plugged in') }}</span>
		</div>

		<div class="qzd-batt-body">
			<div class="qzd-batt-main">
				<div class="qzd-batt-glyph" role="progressbar" :aria-label="chargeLabel" aria-valuemin="0" aria-valuemax="100" :aria-valuenow="capacity">
					<div class="qzd-batt-shell"><div class="qzd-batt-level" :class="levelClass" :style="{ width: capacity + '%' }"></div></div>
					<div class="qzd-batt-tip" aria-hidden="true"></div>
				</div>
				<div class="qzd-batt-readout">
					<span class="qzd-batt-pct">{{ capacity }}</span><span class="qzd-batt-pct-u">%</span>
				</div>
			</div>
			<div class="qzd-batt-stats">
				<div class="qzd-batt-stat"><div class="k">{{ t('Voltage') }}</div><div class="v">{{ voltageText }}</div></div>
				<div class="qzd-batt-stat"><div class="k">{{ t('Energy') }}</div><div class="v">{{ energyText }}</div></div>
				<div class="qzd-batt-stat"><div class="k">{{ t('Chemistry') }}</div><div class="v">{{ b.technology || '—' }}</div></div>
				<div class="qzd-batt-stat"><div class="k">{{ t('Manufacturer') }}</div><div class="v">{{ b.manufacturer || '—' }}</div></div>
			</div>
		</div>
	</template>
</template>
