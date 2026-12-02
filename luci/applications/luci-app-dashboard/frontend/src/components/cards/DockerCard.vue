<script setup>
/* Docker：引擎/驱动/根目录 + 运行/镜像/网络/卷/不健康 + 容器表（≤8）。
 * 数据契约 §3.4；不可用时由注册表整卡隐藏。 */
import { computed } from 'vue';
import { Dot } from '../primitives.js';
import { fmtBytes } from '../../lib/format.js';

const props = defineProps({ payload: { type: Object, required: true }, host: { type: Object, default: () => ({}) } });
const t = (s) => (props.host.t ? props.host.t(s) : s);

const d = computed(() => props.payload.docker || null);
const cs = computed(() => (d.value && Array.isArray(d.value.containers) ? d.value.containers : []));
const unhealthy = computed(() => (d.value && Array.isArray(d.value.unhealthy) ? d.value.unhealthy : []));
const tone = (state) => (state === 'running' ? 'ok' : state === 'paused' ? 'warn' : 'err');
const stateText = (state) => ({ running: t('running'), paused: t('stopped'), exited: t('stopped'), created: t('stopped'), restarting: t('running') }[state] || state);
</script>

<template>
	<div class="qzd-card-meta">
		<span class="qzd-chip" :class="d && d.available ? 'qzd-chip-ok' : 'qzd-chip-warn'">
			<Dot :state="d && d.available ? 'ok' : 'warn'" />{{ t(d && d.available ? 'running' : 'stopped') }}
		</span>
		<span v-if="d" class="qzd-card-note qz-mono">{{ d.version || '—' }}<template v-if="d.driver"> · {{ d.driver }}</template></span>
		<span v-if="d && d.root_dir" class="qzd-card-note qz-mono">{{ d.root_dir }}</span>
	</div>

	<div v-if="d" class="qzd-statrow">
		<div class="qzd-stat"><div class="k">{{ t('Running') }} / {{ t('Total count') }}</div><div class="v">{{ d.running }} <small>/ {{ d.total }}</small></div></div>
		<div class="qzd-stat"><div class="k">{{ t('Images') }}</div><div class="v">{{ d.images }}</div></div>
		<div class="qzd-stat"><div class="k">{{ t('Networks') }}</div><div class="v">{{ d.networks || 0 }}</div></div>
		<div class="qzd-stat"><div class="k">{{ t('Volumes') }}</div><div class="v">{{ d.volumes || 0 }}</div></div>
		<div class="qzd-stat"><div class="k">{{ t('Unhealthy') }}</div><div class="v" :class="unhealthy.length ? 'qzd-warn-text' : ''">{{ unhealthy.length }}</div></div>
	</div>

	<table v-if="cs.length" class="qzd-table qzd-docker-table">
		<thead>
			<tr>
				<th class="qzd-w-c-name">{{ t('Name') }}</th>
				<th class="qzd-w-c-image">{{ t('Image') }}</th>
				<th class="qzd-w-c-state">{{ t('State') }}</th>
			</tr>
		</thead>
		<tbody>
			<tr v-for="c in cs" :key="c.name">
				<td class="qz-mono">{{ c.name }}</td>
				<td class="qz-mono qzd-dimmer">{{ c.image || '—' }}</td>
				<td><span class="qzd-state"><Dot :state="tone(c.state)" /><b>{{ stateText(c.state) }}</b><template v-if="c.status"> {{ c.status }}</template></span></td>
			</tr>
		</tbody>
	</table>

	<div v-else class="qzd-empty-block">
		<div class="t">{{ t('No containers') }}</div>
		<p>{{ t('The engine is ready, but no containers or images exist yet.') }}</p>
	</div>

	<div class="qzd-docker-foot">
		<span>{{ t('Root') }} <span class="qz-mono">{{ d && d.root_dir ? d.root_dir : '—' }}</span></span>
		<span class="qzd-docker-foot-r">
			<template v-if="d && d.cpus">{{ d.cpus }} CPU · </template>
			<template v-if="d && d.mem_total">{{ fmtBytes(d.mem_total) }}</template>
			<template v-if="unhealthy.length"> · {{ t('Unhealthy') }}: {{ unhealthy.join(', ') }}</template>
		</span>
	</div>
</template>
