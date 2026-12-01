<script setup>
const props = defineProps({
  count: { type: Number, default: 0 },
  large: { type: Boolean, default: false },
  tone: { type: String, default: 'ok' },
  label: { type: String, default: '' }
});
</script>

<template>
  <span
    class="qzm-meter"
    :class="[large ? 'qzm-meter-lg' : '', tone && tone !== 'ok' ? `qzm-meter-${tone}` : '']"
    :aria-label="label || `信号 ${count}/5`"
  >
    <i v-for="i in 5" :key="i" :class="{ on: i <= count }" />
  </span>
</template>
