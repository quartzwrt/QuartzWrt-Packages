<script setup>
import { computed, reactive, ref, watch } from 'vue';
import ConfirmDialog from '../components/ConfirmDialog.vue';
import { operatorLabel, simStatusText } from '../lib/format.js';

const props = defineProps({
  modem: { type: Object, default: null },
  host: { type: Object, required: true }
});
const emit = defineEmits(['refresh']);
const sim = computed(() => props.modem?.sim || null);
const status = computed(() => simStatusText(sim.value?.status));
const simOk = computed(() => String(sim.value?.status || '').toLowerCase().includes('ready'));
const storage = ref(null);
const smsConfig = ref(null);
const simInfo = ref(null);
const loading = ref(false);
const slotBusy = ref(false);
const slotDialog = reactive({ open: false, slot: '', busy: false });

async function loadSMSInfo() {
  if (!props.modem?.id || !props.host?.smsStorage)
    return;
  loading.value = true;
  try {
    const [s, c, info] = await Promise.all([
      props.host.smsStorage(props.modem.id),
      props.host.smsConfig?.(props.modem.id).catch(() => null),
      props.host.simSlots?.(props.modem.id).catch(() => null)
    ]);
    storage.value = s;
    smsConfig.value = c;
    simInfo.value = info;
  } catch {
    storage.value = null;
  } finally {
    loading.value = false;
  }
}

watch(() => props.modem?.id, loadSMSInfo, { immediate: true });

const currentSlot = computed(() => {
  if (simInfo.value?.current != null && simInfo.value.current !== '')
    return String(simInfo.value.current);
  if (sim.value?.slot != null && sim.value.slot !== '')
    return String(Number(sim.value.slot) - 1);
  return '';
});

function slotLabel(slot) {
  return `槽位 ${Number(slot) + 1}`;
}

function askSlot(slot) {
  if (slot === currentSlot.value)
    return;
  slotDialog.slot = slot;
  slotDialog.open = true;
}

async function switchSlot() {
  slotDialog.busy = true;
  slotBusy.value = true;
  try {
    await props.host.simSetSlot(props.modem.id, slotDialog.slot);
    props.host.notify?.(`已切换到${slotLabel(slotDialog.slot)}，模组正在重新拨号`, 'info');
    slotDialog.open = false;
    emit('refresh');
    setTimeout(loadSMSInfo, 1800);
  } catch (e) {
    props.host.notify?.(e.message || String(e), 'error');
  } finally {
    slotDialog.busy = false;
    slotBusy.value = false;
  }
}

const slotRows = computed(() => {
  const slots = storage.value?.slots || {};
  return ['SM', 'ME', 'MT'].filter(name => slots[name]).map(name => ({ name, ...slots[name] }));
});
</script>

<template>
  <div class="qzm-stack">
    <div class="qzm-banner">
      <svg class="qzm-icon" viewBox="0 0 24 24"><circle cx="12" cy="12" r="8.5"/><path d="M12 11v5M12 8v.5"/></svg>
      <span><strong>SIM 槽位切换会断网重拨。</strong> 切换后 qmodem 会立即重新拨号；请确认目标槽位已插卡。</span>
    </div>

    <div class="qzm-card">
      <div class="qzm-card-head">
        <div><div class="qzm-card-title">SIM 状态</div><div class="qzm-card-sub">卡槽与运营商</div></div>
        <div class="qzm-card-actions">
          <span class="qzm-status" :class="simOk ? 'qzm-status-ok' : 'qzm-status-warn'">
            <i class="qzm-dot" :class="simOk ? 'qzm-dot-ok' : 'qzm-dot-warn'" />{{ status }}
          </span>
        </div>
      </div>
      <div class="qzm-card-body">
        <dl class="qzm-kv">
          <div class="qzm-kv-row"><dt>运营商</dt><dd>{{ operatorLabel(modem) }}</dd></div>
          <div class="qzm-kv-row"><dt>ISP / PLMN</dt><dd class="qzm-mono">{{ sim?.isp || '—' }}</dd></div>
          <div class="qzm-kv-row"><dt>槽位</dt><dd class="qzm-mono">{{ sim?.slot ? `${sim.slot} / ${sim.slots || '—'}` : '—' }}</dd></div>
          <div class="qzm-kv-row"><dt>槽位切换</dt><dd>{{ simInfo?.supported || sim?.switchable ? '支持' : '不支持' }}</dd></div>
        </dl>
      </div>
    </div>

    <div class="qzm-card">
      <div class="qzm-card-head">
        <div><div class="qzm-card-title">SIM 槽位</div><div class="qzm-card-sub">切换后 qmodem 会立即重新拨号</div></div>
        <div class="qzm-card-actions">
          <span class="qzm-chip qzm-mono">当前 {{ currentSlot !== '' ? slotLabel(currentSlot) : '—' }}</span>
        </div>
      </div>
      <div class="qzm-card-body">
        <div v-if="simInfo?.supported" class="qzm-row" style="flex-wrap: wrap">
          <button
            v-for="slot in simInfo.slots"
            :key="slot"
            class="qzm-btn"
            :class="slot === currentSlot ? 'qzm-btn-primary' : ''"
            type="button"
            :disabled="slotBusy || slot === currentSlot"
            @click="askSlot(slot)"
          >{{ slotLabel(slot) }}{{ slot === currentSlot ? '（当前）' : '' }}</button>
        </div>
        <p v-else class="qzm-tiny" style="margin: 0">该模组未上报可切换的 SIM 槽位。</p>
        <p class="qzm-tiny" style="margin: 10px 0 0">切换会触发重新拨号，网络短暂中断；请确认目标槽位已插卡。</p>
      </div>
    </div>

    <div class="qzm-card">
      <div class="qzm-card-head">
        <div><div class="qzm-card-title">短信存储</div><div class="qzm-card-sub">SIM / 模组短信容量与模式</div></div>
        <div class="qzm-card-actions">
          <span class="qzm-chip qzm-mono">{{ smsConfig?.mode || '—' }}</span>
        </div>
      </div>
      <div class="qzm-card-body">
        <div v-if="loading && !storage" class="qzm-skeleton qzm-sk-card"></div>
        <template v-else>
          <div class="qzm-kpi-grid" style="grid-template-columns: repeat(2, minmax(0, 1fr))">
            <div v-for="slot in slotRows" :key="slot.name" class="qzm-kpi" style="min-height: 84px">
              <div class="qzm-kpi-label">{{ slot.name }} 存储</div>
              <div class="qzm-kpi-value">{{ slot.used }}<small>/ {{ slot.total }}</small></div>
              <div class="qzm-kpi-meta">{{ slot.total ? `${Math.round(slot.used / slot.total * 100)}% 已用` : '容量未上报' }}</div>
            </div>
          </div>
          <p v-if="!slotRows.length" class="qzm-tiny" style="margin: 0">该模组未上报短信存储容量。</p>
          <p class="qzm-tiny" style="margin: 10px 0 0">
            配置：{{ storage?.mem1 || '—' }} / {{ storage?.mem2 || '—' }} / {{ storage?.mem3 || '—' }}
            <span v-if="smsConfig?.poll_interval"> · 轮询 {{ smsConfig.poll_interval }}s</span>
          </p>
        </template>
      </div>
    </div>
    <ConfirmDialog
      :open="slotDialog.open"
      title="切换 SIM 槽位"
      :message="`将切换到${slotLabel(slotDialog.slot)}并立即重新拨号。`"
      :details="['当前数据连接会中断；如果目标槽位未插卡，模组可能无法上网。', '切换失败时可在本页切回原槽位。']"
      confirm-text="切换并重拨"
      danger
      :busy="slotDialog.busy"
      @confirm="switchSlot"
      @cancel="slotDialog.open = false"
    />
  </div>
</template>
