<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import Overview from './views/Overview.vue';
import Signal from './views/Signal.vue';
import Connection from './views/Connection.vue';
import Sim from './views/Sim.vue';
import Sms from './views/Sms.vue';
import System from './views/System.vue';
import SignalBars from './components/SignalBars.vue';
import StatusDot from './components/StatusDot.vue';
import { ageClass, ageOf, ageText, firstBand, fmtRate, networkLabel, operatorLabel, qualityOf } from './lib/format.js';
import { operatorMeta } from '@shared/operators.js';

const props = defineProps({
  host: { type: Object, required: true }
});

const tabs = [
  { id: 'overview', label: '概览' },
  { id: 'connection', label: '连接' },
  { id: 'signal', label: '信号' },
  { id: 'sim', label: 'SIM' },
  { id: 'sms', label: '短信' },
  { id: 'system', label: '系统' }
];

const tab = ref('overview');
const loading = ref(true);
const error = ref(null);
const modems = ref([]);
const selected = ref('');
const snapshot = ref(null);
const updated = ref(0);
const now = ref(Date.now());
const series = ref([]);
let stopPoll = null;
let lastSeriesAt = 0;
let clock = null;

const modem = computed(() => snapshot.value?.modem || null);
const signal = computed(() => modem.value?.signal || null);
const quality = computed(() => qualityOf(signal.value?.rsrp));
const age = computed(() => ageOf(updated.value, now.value));
const operator = computed(() => operatorLabel(modem.value));
const op = computed(() => operatorMeta(modem.value?.sim?.isp, operator.value));
const network = computed(() => networkLabel(modem.value));
const band = computed(() => firstBand(modem.value));
const noSim = computed(() => {
  const s = String(modem.value?.sim?.status || '').toLowerCase();
  return !!modem.value && s !== '' && s !== 'ready' && !s.includes('ready');
});
const statusText = computed(() => {
  if (!modem.value) return '未检测到模组';
  if (noSim.value) return 'SIM 未就绪';
  if (modem.value.dial?.running) return '已连接';
  if (modem.value.registered) return '已注册';
  return '未连接';
});
const statusKind = computed(() => {
  if (!modem.value) return 'err';
  if (noSim.value) return 'warn';
  if (modem.value.dial?.running || modem.value.registered) return 'ok';
  return 'warn';
});
const statusClass = computed(() => `qzm-status-${statusKind.value}`);
const updatedClass = computed(() => ageClass(age.value));
function modemLabel(m) {
  const model = String(m?.model || '').trim();
  const alias = String(m?.alias || '').trim();
  if (model)
    return alias && alias !== model ? `${model}（${alias}）` : model;
  return alias || m?.id || '未知模组';
}
function modemOptionLabel(m) {
  if (m.id === selected.value && modem.value?.model)
    return modemLabel({ ...m, model: modem.value.model });
  return modemLabel(m);
}
const selectedLabel = computed(() => {
  const item = modems.value.find(m => m.id === selected.value);
  if (modem.value?.model)
    return modemLabel({ ...(item || {}), model: modem.value.model });
  return item ? modemLabel(item) : (selected.value || '未检测到模组');
});

async function loadInfo() {
  loading.value = true;
  error.value = null;
  try {
    const data = await props.host.info();
    modems.value = Array.isArray(data?.modems) ? data.modems : [];
    if (!modems.value.length) {
      snapshot.value = null;
      loading.value = false;
      return;
    }
    if (!modems.value.some(m => m.id === selected.value))
      selected.value = modems.value[0].id;
    await loadSnapshot(true);
  } catch (e) {
    error.value = { code: e.code || 'error', message: e.message || String(e) };
    loading.value = false;
  }
}

async function loadSnapshot(reset = false) {
  if (!selected.value)
    return;
  try {
    const data = await props.host.snapshot(selected.value);
    if (reset) {
      snapshot.value = null;
      series.value = [];
      lastSeriesAt = 0;
    }
    snapshot.value = data;
    updated.value = data?.updated || Math.floor(Date.now() / 1000);
    error.value = null;
    const seed = data?.modem?.signal?.series?.rsrp;
    if (Array.isArray(seed) && seed.length && !series.value.length) {
      series.value = seed.filter(v => Number.isFinite(Number(v))).slice(-60);
    }
    const rsrp = data?.modem?.signal?.rsrp;
    const nowMs = Date.now();
    if (rsrp != null && (!series.value.length || nowMs - lastSeriesAt >= 9000)) {
      series.value = [...series.value, Number(rsrp)].slice(-60);
      lastSeriesAt = nowMs;
    }
    loading.value = false;
  } catch (e) {
    error.value = { code: e.code || 'error', message: e.message || String(e) };
    loading.value = false;
  }
}

function onModemChange(event) {
  selected.value = event.target.value;
  snapshot.value = null;
  series.value = [];
  updated.value = 0;
  lastSeriesAt = 0;
  loadSnapshot(true);
}

function refresh() {
  loadSnapshot(false);
}

onMounted(async () => {
  clock = setInterval(() => { now.value = Date.now(); }, 1000);
  await loadInfo();
  if (!error.value)
    stopPoll = props.host.poll(() => loadSnapshot(false), 5);
});

onBeforeUnmount(() => {
  if (stopPoll) stopPoll();
  if (clock) clearInterval(clock);
});
</script>

<template>
  <div class="qzm">
    <div v-if="loading" class="qzm-stack" aria-busy="true" aria-label="正在读取模组">
      <div class="qzm-card" style="padding: 16px">
        <div class="qzm-skeleton qzm-sk-title"></div>
        <div class="qzm-skeleton qzm-sk-deck"></div>
      </div>
      <div class="qzm-kpi-grid">
        <div v-for="i in 4" :key="i" class="qzm-card" style="padding: 16px">
          <div class="qzm-skeleton qzm-sk-kpi"></div>
        </div>
      </div>
    </div>

    <div v-else-if="error && !snapshot" class="qzm-empty">
      <div class="qzm-empty-icon" aria-hidden="true">
        <svg class="qzm-icon" viewBox="0 0 24 24" style="width: 20px; height: 20px"><path d="M12 4 21 20H3z"/><path d="M12 9v5M12 17.5v.5"/></svg>
      </div>
      <h3>无法读取模组</h3>
      <p>{{ error.message }}。请确认 <span class="qzm-mono">quartz-modem-api</span> 已安装并运行，且 qmodem 已检测到模组。</p>
      <div class="qzm-row">
        <button class="qzm-btn qzm-btn-primary" type="button" @click="loadInfo">重试</button>
      </div>
    </div>

    <div v-else-if="!modems.length" class="qzm-empty">
      <div class="qzm-empty-icon" aria-hidden="true">
        <svg class="qzm-icon" viewBox="0 0 24 24" style="width: 20px; height: 20px"><path d="M4.5 19.5v-4M9 19.5v-8M13.5 19.5V7.5M18 19.5V4.5"/></svg>
      </div>
      <h3>未检测到模组</h3>
      <p>请检查 USB/PCIe 连接与供电，或在 qmodem 设置中运行扫描；模组识别后此页会自动刷新。</p>
      <div class="qzm-row">
        <button class="qzm-btn" type="button" @click="loadInfo">重新检测</button>
      </div>
    </div>

    <template v-else>
      <div class="qzm-toolbar">
        <div class="qzm-subtitle">连接、信号、SIM 与短信的一站式管理</div>
        <div class="qzm-toolbar-actions">
          <label class="qzm-row" style="gap: 6px">
            <select v-if="modems.length > 1" class="qzm-modem-select" :value="selected" aria-label="选择模组" @change="onModemChange">
              <option v-for="m in modems" :key="m.id" :value="m.id" :title="m.id">{{ modemOptionLabel(m) }}</option>
            </select>
            <span v-else class="qzm-chip" :title="selected">{{ selectedLabel }}</span>
          </label>
          <button class="qzm-icon-btn" type="button" aria-label="刷新数据" title="刷新数据" @click="refresh">
            <svg class="qzm-icon" viewBox="0 0 24 24"><path d="M20 11a8 8 0 1 0-2.3 6.7"/><path d="M20 5v6h-6"/></svg>
          </button>
        </div>
      </div>

      <div v-if="error && snapshot" class="qzm-banner qzm-banner-err">
        <svg class="qzm-icon" viewBox="0 0 24 24"><path d="M12 4 21 20H3z"/><path d="M12 9v5M12 17.5v.5"/></svg>
        <span><strong>读取失败。</strong> 显示的是上次数据（{{ error.message }}）。</span>
        <span class="qzm-spacer"></span>
        <button class="qzm-btn qzm-btn-ghost" type="button" @click="refresh">重试</button>
      </div>

      <div class="qzm-ribbon">
        <span class="qzm-op">
          <StatusDot :kind="statusKind" />
          <span v-if="op.logo" class="qzm-op-logo qzm-op-logo-sm" :title="op.name" v-html="op.logo"></span>
          <strong>{{ op.name }}</strong>
          <span class="qzm-chip qzm-chip-rat">{{ network }}</span>
        </span>
        <span class="qzm-status" :class="statusClass">{{ statusText }}</span>
        <span class="qzm-row">
          <SignalBars :count="quality.bars" :tone="quality.key" :label="`信号 ${quality.bars}/5，${quality.text}`" />
          <span class="qzm-mono qzm-small">{{ signal?.rsrp != null ? `${signal.rsrp} dBm` : '—' }}</span>
        </span>
        <span class="qzm-chip qzm-mono">{{ band }}</span>
        <span class="qzm-grow"></span>
        <span class="qzm-rates">
          <span>↓ <b>{{ fmtRate(modem?.dial?.rx_bps) }}</b></span>
          <span>↑ <b>{{ fmtRate(modem?.dial?.tx_bps) }}</b></span>
        </span>
        <span class="qzm-updated" :class="updatedClass">{{ ageText(age) }}</span>
      </div>

      <nav class="qzm-tabs" role="tablist" aria-label="模组页面">
        <button
          v-for="t in tabs"
          :key="t.id"
          class="qzm-tab"
          type="button"
          role="tab"
          :aria-selected="tab === t.id ? 'true' : 'false'"
          :aria-controls="`qzm-view-${t.id}`"
          @click="tab = t.id"
        >{{ t.label }}</button>
      </nav>

      <Overview
        v-if="tab === 'overview'"
        id="qzm-view-overview"
        :modem="modem"
        :series="series"
        :updated="updated"
        :errors="snapshot?.errors || []"
        @navigate="tab = $event"
      />
      <Signal v-else-if="tab === 'signal'" id="qzm-view-signal" :modem="modem" :series="series" :updated="updated" :host="host" />
      <Connection v-else-if="tab === 'connection'" id="qzm-view-connection" :modem="modem" :host="host" @refresh="loadSnapshot(false)" @navigate="tab = $event" />
      <Sim v-else-if="tab === 'sim'" id="qzm-view-sim" :modem="modem" :host="host" @refresh="loadSnapshot(false)" />
      <Sms v-else-if="tab === 'sms'" id="qzm-view-sms" :modem="modem" :host="host" />
      <System v-else-if="tab === 'system'" id="qzm-view-system" :modem="modem" :host="host" />
    </template>
  </div>
</template>
