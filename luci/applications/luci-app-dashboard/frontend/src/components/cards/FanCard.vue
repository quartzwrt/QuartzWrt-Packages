<script setup>
/* 温度与风扇：fancontrol 运行态 + 多温度源（契约 §3.11）。
 * 只消费聚合快照 pg.fan，不直接读 UCI/sysfs；缺失时由注册表整卡隐藏。 */
import { computed } from 'vue';
import { Dot, EmptyState } from '../primitives.js';

const props = defineProps({ payload: { type: Object, required: true }, host: { type: Object, default: () => ({}) } });
const t = (s) => (props.host.t ? props.host.t(s) : s);

const f = computed(() => props.payload.fan || null);
const isDisabled = computed(() => !!f.value && !f.value.enabled);
const isNotRunning = computed(() => !!f.value && f.value.enabled && !f.value.running);
const isFailsafe = computed(() => !!f.value && f.value.running && f.value.status === 'failsafe');
const isStandby = computed(() => !!f.value && f.value.running && f.value.status === 'standby');

const chipClass = computed(() => {
	if (isDisabled.value || isStandby.value) return '';
	return isNotRunning.value || isFailsafe.value ? 'qzd-chip-warn' : 'qzd-chip-ok';
});
const dotState = computed(() => {
	if (isDisabled.value || isStandby.value) return '';
	return isNotRunning.value || isFailsafe.value ? 'warn' : 'ok';
});
const statusText = computed(() => {
	if (!f.value) return '';
	if (isDisabled.value) return t('Disabled');
	if (isNotRunning.value) return t('Not running');
	if (isFailsafe.value) return t('Protecting');
	if (isStandby.value) return t('Standby');
	return t('Running');
});

const missingSelected = computed(() => {
	if (!f.value || !Array.isArray(f.value.sensors)) return 0;
	return f.value.sensors.filter((s) => s.selected && !s.available).length;
});
const metaText = computed(() => {
	if (isDisabled.value) return t('Automatic control is off');
	if (isNotRunning.value) return t('Service is not running');
	if (isFailsafe.value) return t('All selected temperature sources are unavailable');
	if (isStandby.value) return t('Below start temperature');
	if (missingSelected.value > 0) return missingSelected.value + ' ' + t('selected source(s) unavailable');
	return t('Highest selected source');
});

const allSensors = computed(() => (f.value && Array.isArray(f.value.sensors) ? f.value.sensors : []));
const sensors = computed(() => {
	const rank = (s) => (s.driving ? 0 : s.selected ? (s.available ? 1 : 2) : (s.available ? 3 : 4));
	return allSensors.value.slice().sort((a, b) => rank(a) - rank(b)).slice(0, 4);
});
const hiddenSensorCount = computed(() => Math.max(0, allSensors.value.length - sensors.value.length));
const driverName = computed(() => {
	if (!f.value) return '';
	const byId = allSensors.value.find((s) => s.id === f.value.driving_source);
	if (byId) return byId.name;
	const driving = allSensors.value.find((s) => s.driving);
	return driving ? driving.name : (f.value.driving_source || '');
});

const num = (v) => (v == null || !Number.isFinite(Number(v)) ? null : Number(v));
const fmt1 = (v) => { const n = num(v); return n == null ? '—' : n.toFixed(1); };
const fmtRpm = (v) => { const n = num(v); return n == null ? '—' : Math.round(n).toLocaleString('en-US'); };
const pwmText = computed(() => {
	const n = num(f.value && f.value.pwm_pct);
	return n == null ? '—' : String(Math.round(n));
});
const pwmBarPct = computed(() => {
	const n = num(f.value && f.value.pwm_pct);
	return n == null ? 0 : Math.min(100, Math.max(0, n));
});
const pwmRaw = computed(() => {
	if (!f.value || f.value.pwm == null) return '';
	const max = num(f.value.pwm_max) || 255;
	return f.value.pwm + '/' + max;
});

const sensorSub = (s) => {
	if (!s.available) return t('Unavailable');
	if (s.driving) return t('Current driver');
	if (s.selected) return t('Selected');
	return t('Not selected');
};
const sensorDot = (s) => {
	if (!s.available) return 'warn';
	if (s.driving) return 'accent';
	if (s.selected) return 'ok';
	return '';
};

const curveRange = computed(() => {
	const c = f.value && f.value.curve;
	if (!c) return '';
	return Number(c.start_c) + '–' + Number(c.full_c) + ' °C';
});

/* 小曲线：与设置页同一形状（起转前 0 → 起转点跳到起始 PWM → 全速点最大 → 水平）。 */
const ramp = computed(() => {
	const c = f.value && f.value.curve;
	if (!c) return null;
	const w = 220, h = 24, pad = 2;
	const plotW = w - pad * 2, plotH = h - pad * 2;
	const start = Number(c.start_c), full = Number(c.full_c);
	const startRaw = num(c.start_pwm);
	const maxRaw = num(c.max_pwm);
	const startPct = startRaw == null ? 25 : Math.max(0, Math.min(100, startRaw * 100 / 255));
	const maxPct = maxRaw == null ? 100 : Math.max(0, Math.min(100, maxRaw * 100 / 255));
	const dMin = Math.min(20, Math.floor(start / 10) * 10 - 10);
	const dMax = Math.max(90, Math.ceil(full / 10) * 10 + 10);
	const x = (temp) => pad + Math.min(1, Math.max(0, (temp - dMin) / (dMax - dMin))) * plotW;
	const y = (pct) => pad + (100 - Math.min(100, Math.max(0, pct))) / 100 * plotH;
	const xStart = x(start), xFull = x(full);
	const ys = y(startPct), ym = y(maxPct);
	let dot = null;
	const temp = num(f.value.temp_c);
	if (temp != null) {
		const pwmPct = num(f.value.pwm_pct);
		dot = { cx: x(temp).toFixed(1), cy: y(pwmPct == null ? 0 : pwmPct).toFixed(1) };
	}
	return {
		muted: 'M' + pad + ',' + y(0).toFixed(1) + 'H' + xStart.toFixed(1),
		line: 'M' + xStart.toFixed(1) + ',' + y(0).toFixed(1) + 'V' + ys.toFixed(1) + 'L' + xFull.toFixed(1) + ',' + ym.toFixed(1) + 'H' + (w - pad),
		dot
	};
});
</script>

<template>
	<EmptyState v-if="!f || !f.available" :msg="t('Unavailable')" />
	<template v-else>
		<div class="qzd-card-meta">
			<span class="qzd-chip" :class="chipClass"><Dot :state="dotState" />{{ statusText }}</span>
			<span class="qzd-card-note">{{ metaText }}</span>
			<span v-if="f.curve" class="qzd-card-note qzd-fan-meta-right qz-mono">{{ curveRange }}</span>
		</div>

		<div v-if="isDisabled" class="qzd-empty-block">
			<div class="t">{{ t('Fan follows the kernel thermal policy or default PWM') }}</div>
			<p>{{ t('Enable automatic fan control to use the selected temperature sources.') }}</p>
		</div>

		<div v-else-if="isNotRunning" class="qzd-empty-block">
			<div class="t">{{ t('Fan control service is not running') }}</div>
			<p>{{ t('No live PWM or temperature reading is available from fancontrol.') }}</p>
		</div>

		<template v-else>
			<div class="qzd-fan-grid">
				<div class="qzd-fan-block">
					<div class="qzd-fan-k">{{ t('Fan') }}</div>
					<div class="qzd-fan-state" :class="isFailsafe ? 'is-warn' : ''">{{ isFailsafe ? t('Fail-safe output') : (isStandby ? t('Standby') : t('Running')) }}</div>
					<div class="qzd-fan-big"><b>{{ pwmText }}</b><span>% PWM</span></div>
					<div class="qzd-fan-bar" role="progressbar" :aria-label="t('PWM output')" aria-valuemin="0" aria-valuemax="100" :aria-valuenow="Math.round(pwmBarPct)">
						<i :style="{ width: pwmBarPct + '%' }"></i>
					</div>
					<div class="qzd-fan-sub"><span>{{ fmtRpm(f.rpm) }} RPM</span><template v-if="pwmRaw"><span> · PWM {{ pwmRaw }}</span></template></div>
				</div>

				<div class="qzd-fan-block qzd-fan-temp">
					<div class="qzd-fan-k">{{ t('Effective temperature') }}</div>
					<div class="qzd-fan-big"><b>{{ f.temp_c == null ? '—' : fmt1(f.temp_c) }}</b><span v-if="f.temp_c != null">°C</span></div>
					<div class="qzd-fan-driver">
						<template v-if="f.temp_c == null">{{ t('No available selected temperature source') }}</template>
						<template v-else>{{ t('Driver source') }} <b>{{ driverName || '—' }}</b></template>
					</div>
					<svg v-if="ramp" class="qzd-fan-ramp" viewBox="0 0 220 24" preserveAspectRatio="none" aria-hidden="true">
						<path class="qzd-fan-ramp-muted" :d="ramp.muted" />
						<path class="qzd-fan-ramp-line" :d="ramp.line" />
						<circle v-if="ramp.dot" class="qzd-fan-ramp-dot" :cx="ramp.dot.cx" :cy="ramp.dot.cy" r="3" />
					</svg>
				</div>

				<div class="qzd-fan-sensors-wrap">
					<div class="qzd-fan-k">{{ t('Temperature sources') }}</div>
					<div v-if="sensors.length" class="qzd-fan-sensors" :style="{ '--fan-cols': sensors.length }">
						<div v-for="s in sensors" :key="s.id" class="qzd-fan-sensor" :class="{ 'is-unavailable': !s.available }">
							<div class="qzd-fan-sensor-top">
								<Dot :state="sensorDot(s)" />
								<span class="qzd-fan-sensor-name">{{ s.name }}</span>
							</div>
							<div class="qzd-fan-sensor-val">
								<b>{{ s.available ? fmt1(s.temp_c) : '—' }}</b><span v-if="s.available">°C</span>
							</div>
							<div class="qzd-fan-sensor-sub" :class="{ 'is-driver': s.driving }">{{ sensorSub(s) }}</div>
						</div>
					</div>
					<div v-else class="qzd-fan-no-sensors">{{ t('No temperature sources detected') }}</div>
				</div>
			</div>

			<div class="qzd-fan-foot">
				<template v-if="f.curve"><span>{{ t('Curve') }} <span class="qz-mono">{{ curveRange }}</span></span></template>
				<template v-if="hiddenSensorCount"><span>· {{ hiddenSensorCount }} {{ t('more source(s) not shown') }}</span></template>
				<span class="qzd-fan-foot-r">
					<span v-if="isFailsafe" class="qzd-chip qzd-chip-warn">{{ t('Fail-safe full speed') }}</span>
					<span v-else-if="missingSelected" class="qzd-chip qzd-chip-warn">{{ missingSelected }} {{ t('source(s) unavailable') }}</span>
				</span>
			</div>
		</template>
	</template>
</template>
