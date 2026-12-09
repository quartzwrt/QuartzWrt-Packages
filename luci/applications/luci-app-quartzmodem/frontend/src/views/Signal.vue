<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue';
import Sparkline from '../components/Sparkline.vue';
import SignalBars from '../components/SignalBars.vue';
import ConfirmDialog from '../components/ConfirmDialog.vue';
import { ageOf, ageText, bandwidth, firstBand, firstPCI, networkLabel, qualityOf, shortBand, sparkMeta } from '../lib/format.js';

const props = defineProps({
  modem: { type: Object, default: null },
  series: { type: Array, default: () => [] },
  updated: { type: Number, default: 0 },
  host: { type: Object, required: true }
});
const emit = defineEmits(['refresh']);

const signal = computed(() => props.modem?.signal || null);
const quality = computed(() => qualityOf(signal.value?.rsrp));
const cells = computed(() => props.modem?.serving_cells || []);
const cellInfo = computed(() => props.modem?.cell_info || {});
const age = computed(() => ageOf(props.updated));
const network = computed(() => networkLabel(props.modem));
const band = computed(() => firstBand(props.modem));
const isFm350 = computed(() => /fm350/i.test(props.modem?.model || ''));
const pci = computed(() => firstPCI(props.modem));
const cqi = computed(() => props.modem?.cqi_dl || props.modem?.cqi_ul || 0);
const levels = [
  { name: '优秀', key: 'ok', rsrp: '≥ -80', sinr: '≥ 20' },
  { name: '良好', key: 'ok', rsrp: '-80 ~ -90', sinr: '13 ~ 20' },
  { name: '一般', key: 'warn', rsrp: '-90 ~ -100', sinr: '0 ~ 13' },
  { name: '较弱', key: 'warn', rsrp: '-100 ~ -110', sinr: '—' },
  { name: '差', key: 'err', rsrp: '< -110', sinr: '< 0' }
];

const lock = ref(null);
const lockError = ref(null);
const lockLoading = ref(false);
const lockBusy = ref(false);
const lockSel = reactive({});
const dialog = reactive({ open: false, klass: '', busy: false });

/* ---- neighbor scan + cell lock ---- */
const neighbor = ref(null);
const neighborError = ref(null);
const neighborLoading = ref(false);
const cellLockBusy = ref(false);
const cell = reactive({ rat: 'NR', pci: '', arfcn: '', band: '', scs: '30', bootHook: false });
const cellDialog = reactive({ open: false, busy: false });
const unlockDialog = reactive({ open: false, busy: false });

const serving = computed(() => {
  const c = cells.value[0] || {};
  return {
    rat: c.rat || '',
    arfcn: String(c.channel || cellInfo.value.arfcn || ''),
    pci: String(c.pci || cellInfo.value.pci || '')
  };
});
const neighborCount = computed(() => (neighbor.value?.neighbors || []).filter(n => !isServing(n)).length);
const legacyNeighbors = computed(() => (neighbor.value?.neighbors || []).some(n => n.legacy));
const lockState = computed(() => neighbor.value?.lock || null);
const lockSupported = computed(() => neighbor.value?.supported !== false);
const lockStatusText = computed(() => {
  if (!neighbor.value)
    return '未读取';
  return lockState.value?.locked ? '已锁定' : '未锁定';
});
const lockStatusClass = computed(() => {
  if (!neighbor.value)
    return '';
  return lockState.value?.locked ? 'qzm-status-warn' : 'qzm-status-ok';
});
const lockDotClass = computed(() => {
  if (!neighbor.value)
    return '';
  return lockState.value?.locked ? 'qzm-dot-warn' : 'qzm-dot-ok';
});
const lockDetailText = computed(() => {
  if (!neighbor.value)
    return '';
  const l = lockState.value;
  if (!l?.locked)
    return neighbor.value.boot_hook?.enabled ? '本机未锁定，但开机自动锁定命令仍保留' : '当前未锁定';
  const parts = [`已锁定：${l.rat || '—'}`];
  if (l.pci)
    parts.push(`PCI ${l.pci}`);
  if (l.arfcn)
    parts.push(`ARFCN ${l.arfcn}`);
  if (l.band)
    parts.push(l.rat === 'NR' ? `n${l.band}` : `B${l.band}`);
  if (l.scs)
    parts.push(`SCS ${l.scs} kHz`);
  if (neighbor.value.boot_hook?.enabled)
    parts.push('开机自动锁定开');
  return parts.join(' · ');
});
const neighborSubtitle = computed(() => {
  if (!neighbor.value)
    return '扫描当前频段的邻区测量结果；扫描为显式操作';
  const at = Number(neighbor.value.updated) ? new Date(neighbor.value.updated * 1000) : new Date();
  return `扫描于 ${at.toLocaleTimeString('zh-CN', { hour12: false })} · ${neighborCount.value} 个邻区${legacyNeighbors.value ? ' · 含近似换算' : ''}`;
});
const cellDialogDetails = computed(() => {
  const list = [
    `RAT：${cell.rat}`,
    `PCI：${cell.pci.trim() || '不锁 PCI（仅按频点）'}`,
    `ARFCN：${cell.arfcn.trim() || '—'}`,
    `Band：${cell.band.trim() || '—'}`
  ];
  if (cell.rat === 'NR')
    list.push(`SCS：${cell.scs} kHz`);
  list.push(`开机自动锁定：${cell.bootHook ? '开（重启后重放 AT 命令）' : '关'}`);
  return list;
});
const unlockDetails = computed(() => {
  const l = lockState.value;
  const list = [];
  if (l?.locked) {
    list.push(`当前锁定：${l.rat || '—'}${l.pci ? ` · PCI ${l.pci}` : ''}${l.arfcn ? ` · ARFCN ${l.arfcn}` : ''}`);
  }
  else if (neighbor.value) {
    list.push('当前未锁定');
  }
  list.push('开机自动锁定命令会一并清除');
  return list;
});

function isServing(n) {
  return !!(serving.value.pci && n.pci === serving.value.pci &&
    serving.value.arfcn && n.arfcn === serving.value.arfcn);
}

function relationOf(n) {
  if (isServing(n))
    return '本区';
  if (n.relation === 'intra')
    return '同频';
  if (n.relation === 'inter')
    return '异频';
  if (serving.value.rat && n.rat && n.rat !== serving.value.rat)
    return '异系统';
  if (serving.value.arfcn && n.arfcn === serving.value.arfcn)
    return '同频';
  return '异频';
}

function cellBand(n) {
  if (n.band_label)
    return n.band_label;
  if (!n.band)
    return '—';
  return n.rat === 'NR' ? `n${n.band}` : n.rat === 'LTE' ? `B${n.band}` : n.band;
}

function sigVal(v, unit = '') {
  if (v == null || !Number.isFinite(Number(v)))
    return '—';
  return `${v}${unit ? ` ${unit}` : ''}`;
}

async function scanNeighbors() {
  if (!props.modem?.id || !props.host?.neighborGet || neighborLoading.value)
    return;
  const modemId = props.modem.id;
  neighborLoading.value = true;
  neighborError.value = null;
  try {
    const data = await props.host.neighborGet(modemId);
    if (props.modem?.id !== modemId)
      return;
    neighbor.value = data;
    syncFromScan(data);
  }
  catch (e) {
    neighborError.value = e.message || String(e);
  }
  finally {
    neighborLoading.value = false;
  }
}

function syncFromScan(data) {
  const l = data?.lock;
  if (l?.locked) {
    cell.rat = l.rat === 'LTE' ? 'LTE' : 'NR';
    cell.pci = l.pci || '';
    cell.arfcn = l.arfcn || '';
    cell.band = l.band || '';
    cell.scs = l.scs || '30';
  }
  if (data?.boot_hook)
    cell.bootHook = !!data.boot_hook.enabled;
}

function pickCell(n) {
  cell.rat = n.rat === 'LTE' ? 'LTE' : 'NR';
  cell.pci = n.pci || '';
  cell.arfcn = n.arfcn || '';
  cell.band = n.band || '';
  cell.scs = n.scs_khz ? String(n.scs_khz) : '30';
  props.host.notify?.('已填入小区参数；请确认后应用锁定', 'info');
  if (typeof document !== 'undefined')
    document.getElementById('qzm-cell-lock')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
}

function askCellLock() {
  if (!cell.arfcn.trim()) {
    props.host.notify?.('ARFCN 必填；可先扫描邻区后点「锁定此小区」自动填入', 'warning');
    return;
  }
  // Band may stay empty: the adapter derives it from the ARFCN when the
  // modem (FM350 SA) omits it, and rejects the request if it cannot.
  cellDialog.open = true;
}

async function applyCellLock() {
  cellDialog.busy = true;
  cellLockBusy.value = true;
  try {
    const res = await props.host.cellLockSet(props.modem.id, {
      rat: cell.rat,
      pci: cell.pci.trim(),
      arfcn: cell.arfcn.trim(),
      band: cell.band.trim(),
      scs: cell.rat === 'LTE' ? '' : cell.scs,
      bootHook: cell.bootHook
    });
    cellDialog.open = false;
    props.host.notify?.(res?.reboot_required
      ? '小区锁定已写入；请重启模组后生效（系统 → 模组操作 → 软重启）'
      : '小区锁定已应用；模组可能短暂失去服务', 'info');
    await scanNeighbors();
    emit('refresh');
  }
  catch (e) {
    props.host.notify?.(e.message || String(e), 'error');
  }
  finally {
    cellDialog.busy = false;
    cellLockBusy.value = false;
  }
}

async function applyUnlock() {
  unlockDialog.busy = true;
  cellLockBusy.value = true;
  try {
    const res = await props.host.cellUnlock(props.modem.id);
    unlockDialog.open = false;
    cell.bootHook = false;
    props.host.notify?.(res?.reboot_required
      ? '解除锁定已写入；请重启模组后生效'
      : '小区锁定已解除；模组会重新搜网', 'info');
    await scanNeighbors();
    emit('refresh');
  }
  catch (e) {
    props.host.notify?.(e.message || String(e), 'error');
  }
  finally {
    unlockDialog.busy = false;
    cellLockBusy.value = false;
  }
}

watch(() => props.modem?.id, (id, prev) => {
  if (!id || id === prev)
    return;
  neighbor.value = null;
  neighborError.value = null;
  cell.rat = 'NR';
  cell.pci = '';
  cell.arfcn = '';
  cell.band = '';
  cell.scs = '30';
  cell.bootHook = false;
  loadLock();
});

async function loadLock() {
  if (!props.modem?.id || !props.host?.lockbandGet)
    return;
  lockLoading.value = true;
  lockError.value = null;
  try {
    const data = await props.host.lockbandGet(props.modem.id);
    lock.value = data;
    for (const key of Object.keys(lockSel))
      delete lockSel[key];
    for (const cls of data?.classes || [])
      lockSel[cls.name] = [...(cls.locked || [])];
  } catch (e) {
    lockError.value = e.message || String(e);
    lock.value = null;
  } finally {
    lockLoading.value = false;
  }
}

onMounted(loadLock);

function selectAll(cls) {
  lockSel[cls.name] = (cls.available || []).map(b => b.id);
}

function selectedCount(cls) {
  return (lockSel[cls.name] || []).length;
}

function allSelected(klass) {
  const cls = (lock.value?.classes || []).find(c => c.name === klass);
  return !!cls && selectedCount(cls) === (cls.available || []).length;
}

function toggleBand(cls, id) {
  const list = lockSel[cls.name] || (lockSel[cls.name] = []);
  const i = list.indexOf(id);
  if (i >= 0)
    list.splice(i, 1);
  else
    list.push(id);
}

function askLock(cls) {
  if (!selectedCount(cls)) {
    props.host.notify?.('至少保留一个频段；全部频段即不限制', 'warning');
    return;
  }
  dialog.klass = cls.name;
  dialog.open = true;
}

async function applyLock() {
  const cls = (lock.value?.classes || []).find(c => c.name === dialog.klass);
  if (!cls)
    return;
  dialog.busy = true;
  lockBusy.value = true;
  try {
    // All bands selected = unrestricted. Sending an empty list lets the
    // adapter/vendor script use the modem's automatic band selection (0),
    // instead of listing every advertised band (some are not settable).
    const bands = allSelected(cls.name) ? [] : [...(lockSel[cls.name] || [])];
    await props.host.lockbandSet(props.modem.id, cls.name, bands);
    props.host.notify?.(`${cls.name} 频段配置已应用；连接可能短暂中断`, 'info');
    dialog.open = false;
    await loadLock();
    emit('refresh');
  } catch (e) {
    props.host.notify?.(e.message || String(e), 'error');
  } finally {
    dialog.busy = false;
    lockBusy.value = false;
  }
}
</script>

<template>
  <div class="qzm-stack">
    <div v-if="!signal" class="qzm-empty">
      <div class="qzm-empty-icon" aria-hidden="true">
        <svg class="qzm-icon" viewBox="0 0 24 24" style="width: 20px; height: 20px"><path d="M4.5 19.5v-4M9 19.5v-8M13.5 19.5V7.5M18 19.5V4.5"/></svg>
      </div>
      <h3>暂无信号数据</h3>
      <p>模组尚未上报 RSRP/SINR；请确认已插卡并注册网络。</p>
    </div>

    <template v-else>
      <div class="qzm-card qzm-deck">
        <div class="qzm-card-head">
          <div><div class="qzm-card-title">实时信号</div><div class="qzm-card-sub">原始测量值优先；5 格只是摘要</div></div>
          <div class="qzm-card-actions"><span class="qzm-tiny">{{ ageText(age) }}</span></div>
        </div>
        <div class="qzm-card-body">
          <div class="qzm-deck-body" style="margin-top: 0">
            <div class="qzm-hero-main">
              <div class="qzm-hero-top">
                <div class="qzm-hero-signal">
                  <div class="qzm-label">RSRP</div>
                  <div class="qzm-rsrp-line"><b>{{ signal.rsrp ?? '—' }}</b><span>dBm</span></div>
                  <div class="qzm-rsrp-quality">
                    <SignalBars :count="quality.bars" :tone="quality.key" large :label="`信号 ${quality.bars}/5，${quality.text}`" />
                    <span class="qzm-quality" :class="`qzm-quality-${quality.key}`">{{ quality.text }}</span>
                  </div>
                </div>
                <div class="qzm-chip-row" style="justify-content: flex-end">
                  <span class="qzm-chip qzm-chip-rat">{{ network }}</span>
                  <span class="qzm-chip qzm-mono">{{ band }}</span>
                  <span class="qzm-chip qzm-mono">PCI {{ pci }}</span>
                </div>
              </div>
              <div class="qzm-hero-metrics">
                <div class="qzm-hero-metric"><span>SINR</span><b>{{ signal.sinr ?? '—' }}<small v-if="signal.sinr != null">dB</small></b></div>
                <div class="qzm-hero-metric"><span>RSRQ</span><b>{{ signal.rsrq ?? '—' }}<small v-if="signal.rsrq != null">dB</small></b></div>
                <div class="qzm-hero-metric"><span>RSSI</span><b>{{ signal.rssi ?? '—' }}<small v-if="signal.rssi != null">dBm</small></b></div>
                <div class="qzm-hero-metric"><span>CQI</span><b>{{ cqi || '未上报' }}</b></div>
              </div>
              <div class="qzm-hero-foot">
                <span class="qzm-chip qzm-mono">DL {{ bandwidth(modem, 'dl') }}</span>
                <span class="qzm-chip qzm-mono">UL {{ bandwidth(modem, 'ul') }}</span>
                <span class="qzm-chip qzm-mono">SCS {{ cellInfo.scs || '—' }}</span>
                <span class="qzm-chip qzm-mono">TAC {{ cellInfo.tac || '—' }}</span>
              </div>
            </div>
            <div class="qzm-hero-chart">
              <div class="qzm-spark-head"><span>RSRP · 近 10 分钟</span><span class="qzm-mono">{{ sparkMeta(series) }}</span></div>
              <Sparkline :series="series" label="RSRP" />
            </div>
          </div>
        </div>
      </div>

      <div class="qzm-grid">
        <div class="qzm-col-8 qzm-card">
          <div class="qzm-card-head"><div><div class="qzm-card-title">服务小区</div><div class="qzm-card-sub">主小区与载波聚合</div></div><div class="qzm-card-actions"><span class="qzm-chip qzm-mono">{{ band }} · {{ bandwidth(modem, 'dl') }}</span></div></div>
          <div class="qzm-card-body">
            <div class="qzm-table-wrap">
              <table class="qzm-table qzm-table-cards">
                <thead><tr><th>RAT</th><th>Band</th><th>ARFCN</th><th class="qzm-num">PCI</th><th class="qzm-num">DL / UL</th><th>SCS</th><th>TAC</th><th>Cell ID</th></tr></thead>
                <tbody>
                  <tr v-for="cell in cells" :key="`${cell.role}-${cell.pci}-${cell.channel}`">
                    <td data-label="RAT">{{ cell.rat || '—' }}</td>
                    <td data-label="Band" class="qzm-mono">{{ cell.band || '—' }}</td>
                    <td data-label="ARFCN" class="qzm-mono">{{ cell.channel || '—' }}</td>
                    <td data-label="PCI" class="qzm-mono qzm-num">{{ cell.pci || '—' }}</td>
                    <td data-label="DL / UL" class="qzm-mono qzm-num">{{ (cell.dl_bandwidth || cellInfo.dl_bandwidth || '—') }} / {{ (cell.ul_bandwidth || cellInfo.ul_bandwidth || '—') }} MHz</td>
                    <td data-label="SCS" class="qzm-mono">{{ cell.scs || cellInfo.scs || '—' }}</td>
                    <td data-label="TAC" class="qzm-mono">{{ cellInfo.tac || '—' }}</td>
                    <td data-label="Cell ID" class="qzm-mono">{{ cellInfo.cell_id || '—' }}</td>
                  </tr>
                  <tr v-if="!cells.length"><td colspan="8" class="qzm-tiny">当前无服务小区数据</td></tr>
                </tbody>
              </table>
            </div>
          </div>
        </div>

        <div class="qzm-col-4 qzm-card">
          <div class="qzm-card-head"><div><div class="qzm-card-title">质量档位</div><div class="qzm-card-sub">参考 Teltonika 口径</div></div></div>
          <div class="qzm-card-body">
            <div class="qzm-table-wrap">
              <table class="qzm-table">
                <thead><tr><th>档位</th><th class="qzm-num">RSRP</th><th class="qzm-num">SINR</th></tr></thead>
                <tbody>
                  <tr v-for="level in levels" :key="level.name">
                    <td><span class="qzm-status" :class="`qzm-status-${level.key}`"><i class="qzm-dot" :class="`qzm-dot-${level.key}`" />{{ level.name }}</span></td>
                    <td class="qzm-mono qzm-num">{{ level.rsrp }}</td>
                    <td class="qzm-mono qzm-num">{{ level.sinr }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
            <p class="qzm-tiny" style="margin: 10px 0 0">档位为参考值，不同厂商/网络可能不同；排障时以原始值和运营商侧数据为准。</p>
          </div>
        </div>
      </div>

      <div id="qzm-neighbors" class="qzm-card">
        <div class="qzm-card-head">
          <div>
            <div class="qzm-card-title">邻区测量</div>
            <div class="qzm-card-sub">{{ neighborSubtitle }}</div>
          </div>
          <div class="qzm-card-actions">
            <button class="qzm-btn" :class="neighbor ? '' : 'qzm-btn-primary'" type="button" :disabled="neighborLoading" @click="scanNeighbors">
              <svg class="qzm-icon" :class="{ 'qzm-spin': neighborLoading }" viewBox="0 0 24 24"><path d="M20 12a8 8 0 1 1-2.34-5.66"/><path d="M20 4v4h-4"/></svg>
              {{ neighborLoading ? '扫描中…' : (neighbor ? '重新扫描' : '扫描邻区') }}
            </button>
          </div>
        </div>
        <div class="qzm-card-body">
          <div v-if="neighborLoading" class="qzm-stack">
            <div class="qzm-scan-progress"><i /></div>
            <div class="qzm-tiny">正在读取模组邻区测量结果，可能需要数秒…</div>
          </div>
          <div v-else-if="neighborError" class="qzm-banner qzm-banner-err">
            <span><strong>邻区扫描失败。</strong> {{ neighborError }}</span>
            <span class="qzm-spacer"></span>
            <button class="qzm-btn qzm-btn-ghost" type="button" @click="scanNeighbors">重试</button>
          </div>
          <div v-else-if="!neighbor" class="qzm-banner">
            <svg class="qzm-icon" viewBox="0 0 24 24"><circle cx="12" cy="12" r="8.5"/><path d="M12 11v5M12 8v.5"/></svg>
            <span>尚未扫描。点击「扫描邻区」读取模组测量结果；扫描会占用 AT 口，通常需要数秒。</span>
          </div>
          <div v-else-if="!neighbor.neighbors?.length" class="qzm-banner">
            <span>未发现邻区。FM150 手册明确当前不支持获取 SA 邻区；SA 网络下通常只显示服务小区，切换 LTE/NSA 后再扫描可看到邻区。</span>
          </div>
          <template v-else>
            <div v-if="legacyNeighbors" class="qzm-banner qzm-banner-warn" style="margin-bottom: 10px">
              <span><strong>邻区数值为近似换算。</strong> 当前 qmodem 的 Fibocom 邻区字段存在列偏移；升级 qmodem 后即为原始归一值。</span>
            </div>
            <div class="qzm-table-wrap">
              <table class="qzm-table qzm-table-cards">
                <thead><tr><th>RAT</th><th class="qzm-num">PCI</th><th class="qzm-num">ARFCN</th><th>Band</th><th class="qzm-num">RSRP</th><th class="qzm-num">RSRQ</th><th class="qzm-num">SINR</th><th>类型</th><th></th></tr></thead>
                <tbody>
                  <tr v-for="(n, i) in neighbor.neighbors" :key="`${n.rat}-${n.pci}-${n.arfcn}-${i}`">
                    <td data-label="RAT"><span class="qzm-chip qzm-chip-rat">{{ n.rat }}</span></td>
                    <td data-label="PCI" class="qzm-mono qzm-num">{{ n.pci || '—' }}</td>
                    <td data-label="ARFCN" class="qzm-mono qzm-num">{{ n.arfcn || '—' }}</td>
                    <td data-label="Band" class="qzm-mono">{{ cellBand(n) }}</td>
                    <td data-label="RSRP" class="qzm-mono qzm-num">{{ sigVal(n.rsrp, 'dBm') }}</td>
                    <td data-label="RSRQ" class="qzm-mono qzm-num">{{ sigVal(n.rsrq, 'dB') }}</td>
                    <td data-label="SINR" class="qzm-mono qzm-num">{{ sigVal(n.sinr, 'dB') }}</td>
                    <td data-label="类型"><span class="qzm-status" :class="isServing(n) ? 'qzm-status-ok' : ''">{{ relationOf(n) }}</span></td>
                    <td class="qzm-neighbor-action"><button class="qzm-btn qzm-btn-ghost" type="button" @click="pickCell(n)">锁定此小区</button></td>
                  </tr>
                </tbody>
              </table>
            </div>
            <p class="qzm-tiny" style="margin: 10px 0 0">「本区」是当前服务小区；邻区数量与类型由网络和模组测量策略决定。扫描只读，不会改变连接。</p>
          </template>
        </div>
      </div>

      <div class="qzm-grid">
        <div class="qzm-col-6 qzm-card">
          <div class="qzm-card-head">
            <div><div class="qzm-card-title">频段锁定</div><div class="qzm-card-sub">只勾选允许使用的频段；全选表示不限制</div></div>
            <div class="qzm-card-actions"><span class="qzm-tiny">写入后连接可能短暂中断</span></div>
          </div>
          <div class="qzm-card-body">
            <div v-if="lockLoading" class="qzm-skeleton qzm-sk-card"></div>
            <div v-else-if="lockError" class="qzm-banner qzm-banner-err">
              <span><strong>频段信息不可用。</strong> {{ lockError }}</span>
              <span class="qzm-spacer"></span>
              <button class="qzm-btn qzm-btn-ghost" type="button" @click="loadLock">重试</button>
            </div>
            <div v-else-if="!lock?.classes?.length" class="qzm-tiny">该模组未上报可锁定的频段。</div>
            <div v-else class="qzm-stack">
              <div v-for="cls in lock.classes" :key="cls.name" class="qzm-lock-class">
                <div class="qzm-lock-head">
                  <strong>{{ cls.name }}</strong>
                  <span class="qzm-chip qzm-mono">{{ selectedCount(cls) }} / {{ cls.available.length }}</span>
                  <span v-if="selectedCount(cls) === cls.available.length" class="qzm-quality">未限制</span>
                  <span v-else class="qzm-quality qzm-quality-warn">已限制</span>
                  <span class="qzm-spacer"></span>
                  <button class="qzm-btn qzm-btn-ghost" type="button" @click="selectAll(cls)">全选</button>
                  <button class="qzm-btn" type="button" :disabled="lockBusy || !selectedCount(cls)" @click="askLock(cls)">应用 {{ cls.name }}</button>
                </div>
                <div class="qzm-lock-grid">
                  <label v-for="item in cls.available" :key="item.id" class="qzm-check">
                    <input type="checkbox" :checked="(lockSel[cls.name] || []).includes(item.id)" @change="toggleBand(cls, item.id)" />
                    <span class="qzm-mono">{{ cls.name === 'NR' ? `n${item.id}` : cls.name === 'LTE' ? `B${item.id}` : item.id }}</span>
                  </label>
                </div>
              </div>
              <p class="qzm-tiny" style="margin: 0">频段能力与 AT 命令由厂商脚本决定；部分模组只支持整组频段。</p>
            </div>
          </div>
        </div>

        <div id="qzm-cell-lock" class="qzm-col-6 qzm-card">
          <div class="qzm-card-head">
            <div><div class="qzm-card-title">小区锁定</div><div class="qzm-card-sub">锁定指定 PCI/ARFCN；用于固定测试小区</div></div>
            <div class="qzm-card-actions">
              <span class="qzm-status" :class="lockStatusClass"><i class="qzm-dot" :class="lockDotClass" />{{ lockStatusText }}</span>
            </div>
          </div>
          <div class="qzm-card-body">
            <div class="qzm-banner qzm-banner-warn" style="margin-bottom: 12px">
              <svg class="qzm-icon" viewBox="0 0 24 24"><path d="M12 4 3.5 19h17L12 4z"/><path d="M12 10v4M12 17v.5"/></svg>
              <span><strong>可能无法注册。</strong> 锁定错误的小区会让模组长时间无服务；应用后会自动重新搜网。恢复方式：解除锁定或重启模组。</span>
            </div>
            <div v-if="neighbor && neighbor.supported === false" class="qzm-banner qzm-banner-err" style="margin-bottom: 12px">
              <span><strong>当前模组不支持小区锁定。</strong> {{ neighbor.unsupported_note || '厂商脚本未实现 set_neighborcell。' }}</span>
            </div>
            <div class="qzm-form">
              <div class="qzm-field">
                <label class="qzm-field-label" for="qzm-cell-rat">RAT</label>
                <select id="qzm-cell-rat" v-model="cell.rat" class="qzm-select" :disabled="!lockSupported || cellLockBusy">
                  <option value="NR">NR (5G)</option>
                  <option value="LTE">LTE (4G)</option>
                </select>
              </div>
              <div class="qzm-field">
                <label class="qzm-field-label" for="qzm-cell-pci">PCI（可选）</label>
                <input id="qzm-cell-pci" v-model="cell.pci" class="qzm-input qzm-mono" inputmode="numeric" placeholder="161" :disabled="!lockSupported || cellLockBusy" />
              </div>
              <div class="qzm-field">
                <label class="qzm-field-label" for="qzm-cell-arfcn">ARFCN</label>
                <input id="qzm-cell-arfcn" v-model="cell.arfcn" class="qzm-input qzm-mono" inputmode="numeric" placeholder="627264" :disabled="!lockSupported || cellLockBusy" />
              </div>
              <div class="qzm-field">
                <label class="qzm-field-label" for="qzm-cell-band">Band</label>
                <input id="qzm-cell-band" v-model="cell.band" class="qzm-input qzm-mono" placeholder="78" :disabled="!lockSupported || cellLockBusy" />
              </div>
              <div class="qzm-field">
                <label class="qzm-field-label" for="qzm-cell-scs">SCS</label>
                <select id="qzm-cell-scs" v-model="cell.scs" class="qzm-select" :disabled="!lockSupported || cellLockBusy || cell.rat === 'LTE'">
                  <option value="15">15 kHz</option>
                  <option value="30">30 kHz</option>
                  <option value="60">60 kHz</option>
                  <option value="120">120 kHz</option>
                </select>
              </div>
              <div class="qzm-field">
                <label class="qzm-check"><input v-model="cell.bootHook" type="checkbox" :disabled="!lockSupported || cellLockBusy" />开机自动锁定</label>
                <span class="qzm-tiny">重启模组后由 qmodem 重放 AT 命令；解除锁定时一并清除。</span>
              </div>
            </div>
            <div class="qzm-form-actions">
              <button class="qzm-btn qzm-btn-primary" type="button" :disabled="!lockSupported || cellLockBusy || !cell.arfcn.trim()" @click="askCellLock">锁定此小区</button>
              <button class="qzm-btn" type="button" :disabled="!lockSupported || cellLockBusy" @click="unlockDialog.open = true">解除锁定</button>
              <span class="qzm-spacer"></span>
              <span v-if="neighbor" class="qzm-tiny">{{ lockDetailText }}</span>
              <span v-else class="qzm-tiny">扫描邻区后可读取当前锁定状态</span>
            </div>
            <p v-if="isFm350" class="qzm-tiny" style="margin: 8px 0 0">FM350 使用 AT+EMMCHLCK 锁小区：锁定记录立即写入，但需重启模组（系统 → 模组操作 → 软重启）后才会驻留目标小区；解除锁定立即生效。PCI 留空表示只锁频点，应用后会自动校验。</p>
            <p v-else class="qzm-tiny" style="margin: 8px 0 0">Fibocom 的锁定/解除写入 EFS，需重启模组后生效（FM150 手册 V3.6.7 Note 3）；NR 参数化锁在 FM150 当前固件不生效，应用后会自动校验并回滚。PCI 留空表示只锁频点。</p>
          </div>
        </div>
      </div>

      <ConfirmDialog
        :open="dialog.open"
        title="应用频段配置"
        :message="`${dialog.klass} 频段配置会重启射频注册，当前连接可能短暂中断。`"
        :details="[`允许频段：${allSelected(dialog.klass) ? '全部（不限制）' : ((lockSel[dialog.klass] || []).join(', ') || '全部')}`]"
        confirm-text="应用"
        danger
        :busy="dialog.busy"
        @confirm="applyLock"
        @cancel="dialog.open = false"
      />
      <ConfirmDialog
        :open="cellDialog.open"
        title="锁定小区"
        message="模组会重新搜网并只驻留指定小区；参数错误时可能长时间无服务。请确认你知道恢复方式。"
        :details="cellDialogDetails"
        confirm-text="锁定此小区"
        danger
        :busy="cellDialog.busy"
        @confirm="applyCellLock"
        @cancel="cellDialog.open = false"
      />
      <ConfirmDialog
        :open="unlockDialog.open"
        title="解除小区锁定"
        message="模组会重新搜网；锁小区与开机自动锁定命令都会清除。"
        :details="unlockDetails"
        confirm-text="解除锁定"
        danger
        :busy="unlockDialog.busy"
        @confirm="applyUnlock"
        @cancel="unlockDialog.open = false"
      />
    </template>
  </div>
</template>
