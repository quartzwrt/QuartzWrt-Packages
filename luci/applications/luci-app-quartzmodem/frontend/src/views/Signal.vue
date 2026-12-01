<script setup>
import { computed, onMounted, reactive, ref } from 'vue';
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
    await props.host.lockbandSet(props.modem.id, cls.name, [...(lockSel[cls.name] || [])]);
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

      <div class="qzm-card">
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
            <p class="qzm-tiny" style="margin: 0">频段能力与 AT 命令由厂商脚本决定；部分模组只支持整组频段。小区锁定依赖厂商能力，后续版本接入。</p>
          </div>
        </div>
      </div>

      <div class="qzm-banner">
        <svg class="qzm-icon" viewBox="0 0 24 24"><circle cx="12" cy="12" r="8.5"/><path d="M12 11v5M12 8v.5"/></svg>
        <span>邻区测量与小区锁定将在后续版本接入；频段锁定已可用。</span>
      </div>

      <ConfirmDialog
        :open="dialog.open"
        title="应用频段配置"
        :message="`${dialog.klass} 频段配置会重启射频注册，当前连接可能短暂中断。`"
        :details="[`允许频段：${(lockSel[dialog.klass] || []).join(', ') || '全部'}`]"
        confirm-text="应用"
        danger
        :busy="dialog.busy"
        @confirm="applyLock"
        @cancel="dialog.open = false"
      />
    </template>
  </div>
</template>
