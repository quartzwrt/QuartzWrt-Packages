<script setup>
/*
 * 页面骨架：页眉 + 状态条 + 等高卡片栅格 + 页脚。
 * 数据四态（正常 / 采集器未运行 / 数据损坏 / 部分节不可用由各卡降级）不变；
 * 数据来源 host.readStatus()，轮询由 host.poll 接管（含页面隐藏时不取数）。
 */
import { ref, computed, onMounted, onUnmounted } from 'vue';
import Masthead from './components/Masthead.vue';
import StatusStrip from './components/StatusStrip.vue';
import CardShell from './components/CardShell.vue';
import cards from './cards';
import { hasDocker, hasBattery, hasServices, cardSpan } from './lib/layout.js';

const props = defineProps({ host: { type: Object, required: true } });
const host = props.host;
const t = (s) => (host.t ? host.t(s) : s);

const state = ref('loading');       // loading | normal | down | broken
const payload = ref(null);
const now = ref(Math.floor(Date.now() / 1000));

let agoTimer = null;

async function refresh() {
	try {
		payload.value = await host.readStatus();
		state.value = 'normal';
		now.value = Math.floor(Date.now() / 1000);
	} catch (e) {
		state.value = (e && e.kind === 'broken') ? 'broken' : 'down';
		payload.value = null;
	}
}

onMounted(() => {
	refresh();
	/* 2026-12-05 用户指令：数据刷新统一 1 秒（daemon 快车道同拍 1s） */
	if (host.poll)
		host.poll(refresh, 1);
	agoTimer = setInterval(() => { now.value = Math.floor(Date.now() / 1000); }, 1000);
});

onUnmounted(() => { if (agoTimer) clearInterval(agoTimer); });

const wifiBattery = computed(() => (payload.value ? hasBattery(payload.value) : false));
const wifiDocker = computed(() => (payload.value ? hasDocker(payload.value) : false));
const wifiServices = computed(() => (payload.value ? hasServices(payload.value) : false));

const visible = computed(() => {
	if (!payload.value)
		return [];
	return cards
		.filter((c) => !c.visible || c.visible(payload.value))
		.map((c) => ({ ...c, span: cardSpan(c, payload.value) }));
});

const agoText = computed(() => {
	const ts = payload.value && payload.value.ts;
	if (!ts) return '';
	const d = Math.max(0, now.value - ts);
	return d < 45 ? t('just now') : d < 3600 ? Math.round(d / 60) + ' ' + t('min ago') : Math.round(d / 3600) + ' ' + t('h ago');
});

const linkActive = (card) => (card.linkVisible ? card.linkVisible(payload.value) : true);
</script>

<template>
	<div class="qzd-root">
		<Masthead :payload="payload" :ago="agoText" :host="host" />

		<template v-if="payload">
			<StatusStrip :payload="payload" :host="host"
				:has-services="wifiServices" :has-docker="wifiDocker" />
			<div class="qzd-grid">
				<CardShell v-for="c in visible" :key="c.id" :id="c.id" :span="c.span"
					:title="t(c.title)" :link="c.link" :link-label="c.linkLabel ? t(c.linkLabel) : null"
					:link-active="linkActive(c)" :host="host"
					:class="{ 'qzd-sys-solo': c.id === 'system' && !wifiBattery }">
					<component :is="c.component" :payload="payload" :host="host" />
				</CardShell>
			</div>
			<div class="qzd-pagefoot">
				<span>{{ payload.host.release }}</span>
				<span class="qzd-sep">·</span>
				<span>Linux <span class="qz-mono">{{ payload.host.kernel }}</span></span>
				<span class="qzd-pagefoot-r">
					{{ t('Data source') }} quartz-daemon · <span class="qz-mono">/var/run/quartz/status.json</span>
					· {{ t('Collected') }} {{ agoText }}
					<template v-if="payload.collect_ms != null"> · {{ payload.collect_ms }}ms</template>
				</span>
			</div>
		</template>

		<template v-else>
			<div v-if="state === 'down' || state === 'broken'" class="qzd-downstate" role="alert">
				<div class="qzd-down-icon" aria-hidden="true">
					<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="7" rx="2"/><rect x="3" y="13" width="18" height="7" rx="2"/><path d="M7 7.5h.01M7 16.5h.01"/></svg>
				</div>
				<div>
					<h2>{{ t(state === 'down' ? 'Collector is not running' : 'Collector data is corrupted') }}</h2>
					<p v-if="state === 'down'"><code>/var/run/quartz/status.json</code> {{ t('is missing — quartz-daemon is not started or not installed. Retrying automatically every 5 seconds.') }}</p>
					<p v-else>{{ t('The status snapshot could not be parsed. Waiting for the next collection to overwrite it.') }}</p>
					<p v-if="state === 'down'" class="qzd-down-hint">{{ t('If just installed, check System → Startup and enable quartz-daemon, or run /etc/init.d/quartz-daemon start over SSH.') }}</p>
				</div>
			</div>

			<div class="qzd-grid qzd-skel-grid">
				<div v-for="n in 4" :key="n" class="qzd-card qzd-skel" :class="n % 2 ? 'qzd-sp-8' : 'qzd-sp-4'">
					<h4><span class="qzd-flex-1">&nbsp;</span><span class="qzd-muted qzd-skel-note">{{ t('Waiting for data') }}</span></h4>
					<div class="qzd-skel-bar" style="width:62%"></div>
					<div class="qzd-skel-bar" style="width:84%"></div>
					<div class="qzd-skel-bar" style="width:47%"></div>
				</div>
			</div>
		</template>
	</div>
</template>
