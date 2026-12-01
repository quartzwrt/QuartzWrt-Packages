<script setup>
const props = defineProps({
  kind: { type: String, default: 'idle' }
});
</script>

<template>
  <i class="qzm-dot" :class="`qzm-dot-${kind}`" aria-hidden="true" />
</template>
