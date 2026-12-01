<script setup>
import { computed, nextTick, ref, watch } from 'vue';

const props = defineProps({
  open: { type: Boolean, default: false },
  title: { type: String, default: '确认操作' },
  message: { type: String, default: '' },
  details: { type: Array, default: () => [] },
  confirmText: { type: String, default: '确认' },
  danger: { type: Boolean, default: false },
  busy: { type: Boolean, default: false },
  requireText: { type: String, default: '' }
});
const emit = defineEmits(['confirm', 'cancel']);
const okBtn = ref(null);
const input = ref(null);
const typed = ref('');
const canConfirm = computed(() => !props.requireText || typed.value === props.requireText);

watch(() => props.open, async (open) => {
  if (!open)
    return;
  typed.value = '';
  await nextTick();
  if (props.requireText)
    input.value?.focus();
  else
    okBtn.value?.focus();
});
</script>

<template>
  <div v-if="open" class="qzm-modal" role="dialog" aria-modal="true" :aria-label="title" @click.self="!busy && emit('cancel')">
    <div class="qzm-modal-card">
      <h3>{{ title }}</h3>
      <p v-if="message">{{ message }}</p>
      <ul v-if="details.length" class="qzm-modal-details">
        <li v-for="item in details" :key="item">{{ item }}</li>
      </ul>
      <div v-if="requireText" class="qzm-field" style="margin-top: 14px">
        <label for="qzm-confirm-text">输入 <span class="qzm-mono">{{ requireText }}</span> 确认</label>
        <input id="qzm-confirm-text" ref="input" v-model="typed" class="qzm-input qzm-mono" autocomplete="off" />
      </div>
      <div class="qzm-modal-actions">
        <button class="qzm-btn qzm-btn-ghost" type="button" :disabled="busy" @click="emit('cancel')">取消</button>
        <button ref="okBtn" class="qzm-btn" :class="danger ? 'qzm-btn-danger' : 'qzm-btn-primary'" type="button" :disabled="busy || !canConfirm" @click="emit('confirm')">
          {{ busy ? '处理中…' : confirmText }}
        </button>
      </div>
    </div>
  </div>
</template>
