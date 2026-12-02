<script setup>
/* 卡片外壳：材质 + 标题 + 可选深链（存在性判定，不死链）+ 单卡错误边界。
 * flex 列：卡片内容里的脚注类用 margin-top:auto 贴底，保证同排卡片等高时观感一致。 */
import { ref, computed, onErrorCaptured } from 'vue';

const props = defineProps({
	id: { type: String, required: true },
	span: { type: Number, default: 4 },
	title: { type: String, required: true },
	link: { type: String, default: null },
	linkLabel: { type: String, default: null },
	linkActive: { type: Boolean, default: true },
	host: { type: Object, default: () => ({}) }
});

const failed = ref(false);
onErrorCaptured(() => { failed.value = true; return false; });

const href = computed(() => {
	if (!props.link || !props.linkActive || !props.host.hasPage)
		return null;
	if (!props.host.hasPage(props.link))
		return null;
	return props.host.url ? props.host.url(props.link) : null;
});
</script>

<template>
	<section class="qzd-card" :id="id" :class="'qzd-sp-' + span">
		<h4>
			<span class="qzd-card-title">{{ title }}</span>
			<a v-if="href" class="qzd-more" :href="href">{{ linkLabel }} <span class="qzd-arrow" aria-hidden="true">&rarr;</span></a>
		</h4>
		<div v-if="failed" class="qzd-empty">{{ host.t ? host.t('Card failed to render') : 'Card failed to render' }}</div>
		<slot v-else />
	</section>
</template>
