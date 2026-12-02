<script setup>
/* 页眉：品牌时刻（衬线主机名）+ 型号/版本/内核 + 运行时间 / 数据新鲜度。
 * WAN 摘要移入状态条/上行链路，页眉不再重复地址。 */
import { computed } from 'vue';
import { Dot } from './primitives.js';
import { fmtUptime } from '../lib/format.js';

const props = defineProps({
	payload: { type: Object, default: null },
	ago: { type: String, default: '' },
	host: { type: Object, default: () => ({}) }
});
const t = (s) => (props.host.t ? props.host.t(s) : s);

const h = computed(() => (props.payload && props.payload.host) || null);
const online = computed(() => {
	const wan = props.payload && props.payload.net && props.payload.net.wan;
	return wan ? !!wan.up : null;
});
</script>

<template>
	<div v-if="h" class="qzd-masthead">
		<div class="qzd-mast-main">
			<div class="qzd-hostname-row">
				<h1 class="qzd-hostname">{{ h.hostname }}</h1>
				<span v-if="online !== null" class="qzd-chip" :class="online ? 'qzd-chip-ok' : 'qzd-chip-err'">
					<Dot :state="online ? 'ok' : 'err'" />{{ t(online ? 'online' : 'offline') }}
				</span>
			</div>
			<div class="qzd-host-meta">
				<span>{{ h.model }}</span><span class="qzd-sep">&middot;</span>
				<span>{{ h.release }}</span><span class="qzd-sep">&middot;</span>
				<span>Linux {{ h.kernel }}</span>
			</div>
		</div>
		<div class="qzd-mast-summary">
			<div>
				<div class="k">{{ t('Uptime') }}</div>
				<div class="v">{{ fmtUptime(h.uptime) }}</div>
			</div>
			<div>
				<div class="k">{{ t('Collected') }}</div>
				<div class="v"><Dot :state="ago ? 'ok' : ''" />{{ ago || '—' }}</div>
			</div>
		</div>
	</div>

	<div v-else class="qzd-masthead">
		<div class="qzd-mast-main">
			<div class="qzd-hostname-row">
				<h1 class="qzd-hostname">QuartzWrt</h1>
				<span class="qzd-chip qzd-chip-warn"><Dot state="warn" />{{ t('Waiting for data') }}</span>
			</div>
			<div class="qzd-host-meta"><span>{{ t('Status snapshot unavailable; host information cannot be read.') }}</span></div>
		</div>
	</div>
</template>
