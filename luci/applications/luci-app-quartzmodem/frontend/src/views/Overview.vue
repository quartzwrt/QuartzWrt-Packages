<script setup>
import { computed } from 'vue';
import Sparkline from '../components/Sparkline.vue';
import SignalBars from '../components/SignalBars.vue';
import { bandwidth, firstBand, firstChannel, firstPCI, fmt, fmtRate, fmtBytes, networkLabel, operatorLabel, qualityOf, shortBand, simStatusText, sparkMeta } from '../lib/format.js';
import { operatorMeta } from '@shared/operators.js';

const props = defineProps({
  modem: { type: Object, default: null },
  series: { type: Array, default: () => [] },
  updated: { type: Number, default: 0 },
  errors: { type: Array, default: () => [] }
});
defineEmits(['navigate']);

const signal = computed(() => props.modem?.signal || null);
const quality = computed(() => qualityOf(signal.value?.rsrp));
const operator = computed(() => operatorLabel(props.modem));
const op = computed(() => operatorMeta(props.modem?.sim?.plmn || props.modem?.sim?.isp, operator.value));
const network = computed(() => networkLabel(props.modem));
const band = computed(() => firstBand(props.modem));
const arfcn = computed(() => firstChannel(props.modem));
const pci = computed(() => firstPCI(props.modem));
const cells = computed(() => props.modem?.serving_cells || []);
const cellInfo = computed(() => props.modem?.cell_info || {});
const traffic = computed(() => props.modem?.traffic || null);
const sim = computed(() => props.modem?.sim || null);
const dial = computed(() => props.modem?.dial || null);
const cqi = computed(() => props.modem?.cqi_dl || props.modem?.cqi_ul || 0);
const trafficAvailable = computed(() => !!traffic.value?.available);
const rx = computed(() => fmtBytes(traffic.value?.rx_bytes));
const tx = computed(() => fmtBytes(traffic.value?.tx_bytes));
const total = computed(() => fmtBytes((traffic.value?.rx_bytes || 0) + (traffic.value?.tx_bytes || 0)));
const resetText = computed(() => {
  const r = traffic.value?.reset;
  if (!r || !r.enabled) return '未设置重置计划';
  if (r.type === 'monthly') return `每月 ${r.day || 1} 日 ${String(r.hour || 0).padStart(2, '0')}:00`;
  if (r.type === 'daily') return `每天 ${String(r.hour || 0).padStart(2, '0')}:00`;
  return r.type || '已启用';
});

const simStatus = computed(() => simStatusText(sim.value?.status));
const simIspText = computed(() => {
  const isp = sim.value?.isp || '';
  const plmn = sim.value?.plmn || '';
  if (isp && plmn && isp !== plmn)
    return `${isp} · ${plmn}`;
  return isp || plmn || '—';
});
const simOk = computed(() => String(sim.value?.status || '').toLowerCase().includes('ready'));
const usbText = computed(() => {
  const m = props.modem;
  if (!m?.usb_speed_mbps) return '—';
  return `USB ${m.usb_version || ''} · ${m.usb_speed_mbps} Mbps`.replace('USB  · ', 'USB · ');
});
const voltageText = computed(() => {
  const mv = props.modem?.voltage_mv;
  return mv ? `${fmt(mv / 1000, 2)} V` : '—';
});
const tempText = computed(() => props.modem?.temp_c != null ? `${fmt(props.modem.temp_c, 1)} °C` : '—');
const trafficRatio = computed(() => {
  if (!trafficAvailable.value) return 0;
  const all = (traffic.value?.rx_bytes || 0) + (traffic.value?.tx_bytes || 0);
  return all ? Math.round((traffic.value.rx_bytes / all) * 100) : 0;
});
const chipList = computed(() => {
  const out = [];
  if (band.value !== '—') out.push(band.value);
  const dl = bandwidth(props.modem, 'dl');
  if (dl !== '—') out.push(dl);
  if (pci.value !== '—') out.push(`PCI ${pci.value}`);
  if (arfcn.value !== '—') out.push(`ARFCN ${arfcn.value}`);
  if (cellInfo.value.scs) out.push(`SCS ${cellInfo.value.scs}`);
  return out;
});
function caLabel(cell) {
  const role = (cell.role || 'scc').toUpperCase();
  const bw = cell.dl_bandwidth || cellInfo.value.dl_bandwidth || '—';
  return `${role} · ${cell.rat || '—'} ${shortBand(cell.band)} · ${bw} MHz · PCI ${cell.pci || '—'}`;
}
</script>

<template>
  <div class="qzm-stack">
    <div v-if="errors.length" class="qzm-banner qzm-banner-warn">
      <svg class="qzm-icon" viewBox="0 0 24 24"><path d="M12 4 21 20H3z"/><path d="M12 9v5M12 17.5v.5"/></svg>
      <span><strong>部分数据不可用。</strong> {{ errors.slice(0, 2).join('；') }}</span>
    </div>

    <div class="qzm-card qzm-deck">
      <div class="qzm-deck-top">
        <div class="qzm-deck-op">
          <span>
            <span class="qzm-op-name qzm-op-name-logo">
              <span v-if="op.logo" class="qzm-op-logo" :title="op.name" v-html="op.logo"></span>
              {{ op.name }}
            </span>
            <span class="qzm-op-meta">{{ sim?.plmn ? `PLMN ${sim.plmn}` : (sim?.isp ? sim.isp : (modem?.registered ? '已注册' : '未注册')) }}</span>
          </span>
        </div>
        <div class="qzm-deck-status">
          <span class="qzm-chip qzm-chip-rat">{{ network }}</span>
          <span class="qzm-status" :class="modem?.dial?.running ? 'qzm-status-ok' : 'qzm-status-warn'">
            <i class="qzm-dot" :class="modem?.dial?.running ? 'qzm-dot-ok' : 'qzm-dot-warn'" />
            {{ modem?.dial?.running ? '已连接' : '未连接' }}
          </span>
          <span v-if="modem?.settings?.usb_mode" class="qzm-chip qzm-mono">{{ modem.settings.usb_mode.toUpperCase() }}</span>
        </div>
      </div>

      <div v-if="signal" class="qzm-deck-body">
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
            <div class="qzm-hero-rates">
              <div class="qzm-rate"><span>↓</span><b>{{ fmtRate(dial?.rx_bps) }}</b></div>
              <div class="qzm-rate"><span>↑</span><b>{{ fmtRate(dial?.tx_bps) }}</b></div>
            </div>
          </div>
          <div class="qzm-hero-metrics">
            <div class="qzm-hero-metric"><span>SINR</span><b>{{ signal.sinr ?? '—' }}<small v-if="signal.sinr != null">dB</small></b></div>
            <div class="qzm-hero-metric"><span>RSRQ</span><b>{{ signal.rsrq ?? '—' }}<small v-if="signal.rsrq != null">dB</small></b></div>
            <div class="qzm-hero-metric"><span>RSSI</span><b>{{ signal.rssi ?? '—' }}<small v-if="signal.rssi != null">dBm</small></b></div>
            <div class="qzm-hero-metric"><span>CQI / AMBR</span><b>{{ cqi ? `${cqi} · ${modem?.ambr_dl || '—'}/${modem?.ambr_ul || '—'}` : '未上报' }}</b></div>
          </div>
          <div class="qzm-hero-foot">
            <div class="qzm-chip-row">
              <span v-for="chip in chipList" :key="chip" class="qzm-chip qzm-mono">{{ chip }}</span>
              <span v-if="!chipList.length" class="qzm-tiny">暂无服务小区</span>
            </div>
            <div class="qzm-actions">
              <button class="qzm-btn qzm-btn-ghost" type="button" @click="$emit('navigate', 'signal')">查看信号详情</button>
            </div>
          </div>
        </div>
        <div class="qzm-hero-chart">
          <div class="qzm-spark-head"><span>RSRP · 近 10 分钟</span><span class="qzm-mono">{{ sparkMeta(series) }}</span></div>
          <Sparkline :series="series" label="RSRP" />
        </div>
      </div>
      <div v-else class="qzm-empty" style="margin-top: 14px">
        <div class="qzm-empty-icon" aria-hidden="true">
          <svg class="qzm-icon" viewBox="0 0 24 24" style="width: 20px; height: 20px"><path d="M4.5 19.5v-4M9 19.5v-8M13.5 19.5V7.5M18 19.5V4.5"/></svg>
        </div>
        <h3>暂无信号数据</h3>
        <p>模组尚未上报 RSRP/SINR；请确认已插卡并注册网络。</p>
      </div>
    </div>

    <div class="qzm-kpi-grid">
      <div class="qzm-kpi">
        <div class="qzm-kpi-label">下行流量</div>
        <div class="qzm-kpi-value">{{ rx.value }}<small v-if="rx.unit">{{ rx.unit }}</small></div>
        <div class="qzm-kpi-meta">{{ trafficAvailable ? '来自模组统计，非运营商账单' : '该模组不支持流量统计' }}</div>
      </div>
      <div class="qzm-kpi">
        <div class="qzm-kpi-label">上行流量</div>
        <div class="qzm-kpi-value">{{ tx.value }}<small v-if="tx.unit">{{ tx.unit }}</small></div>
        <div class="qzm-kpi-meta">{{ trafficAvailable ? resetText : '—' }}</div>
      </div>
      <div class="qzm-kpi">
        <div class="qzm-kpi-label">信号 CQI</div>
        <div class="qzm-kpi-value">{{ cqi || '—' }}</div>
        <div class="qzm-kpi-meta">{{ signal ? (cqi ? `SINR ${signal.sinr ?? '—'} dB · ${quality.bars}/5 格` : `CQI 未上报 · SINR ${signal.sinr ?? '—'} dB`) : '暂无信号数据' }}</div>
        <div v-if="cqi" class="qzm-kpi-bar"><i :style="{ width: `${quality.bars * 20}%` }"></i></div>
      </div>
      <div class="qzm-kpi">
        <div class="qzm-kpi-label">服务小区</div>
        <div class="qzm-kpi-value">{{ band }}</div>
        <div class="qzm-kpi-meta">PCI {{ pci }} · ARFCN {{ arfcn }}</div>
      </div>
    </div>

    <div class="qzm-grid">
      <div class="qzm-col-6 qzm-card">
        <div class="qzm-card-head">
          <div><div class="qzm-card-title">服务小区与载波聚合</div><div class="qzm-card-sub">当前注册的主小区与辅载波</div></div>
          <div class="qzm-card-actions"><button class="qzm-btn qzm-btn-ghost" type="button" @click="$emit('navigate', 'signal')">查看全部</button></div>
        </div>
        <div class="qzm-card-body">
          <dl class="qzm-kv">
            <div class="qzm-kv-row"><dt>RAT / Band</dt><dd>{{ network }} · <span class="qzm-mono">{{ band }}</span></dd></div>
            <div class="qzm-kv-row"><dt>ARFCN / PCI</dt><dd class="qzm-mono">{{ arfcn }} / {{ pci }}</dd></div>
            <div class="qzm-kv-row"><dt>下行带宽</dt><dd class="qzm-mono">{{ bandwidth(modem, 'dl') }}</dd></div>
            <div class="qzm-kv-row"><dt>上行带宽</dt><dd class="qzm-mono">{{ bandwidth(modem, 'ul') }}</dd></div>
            <div class="qzm-kv-row"><dt>SCS / TAC</dt><dd class="qzm-mono">{{ cellInfo.scs || '—' }} / {{ cellInfo.tac || '—' }}</dd></div>
            <div class="qzm-kv-row"><dt>Cell ID</dt><dd class="qzm-mono">{{ cellInfo.cell_id || '—' }}</dd></div>
          </dl>
          <div class="qzm-chip-row" style="margin-top: 10px">
            <span v-for="cell in cells" :key="`${cell.role}-${cell.pci}-${cell.channel}`" class="qzm-chip qzm-mono">{{ caLabel(cell) }}</span>
            <span v-if="!cells.length" class="qzm-tiny">当前无服务小区/载波聚合</span>
          </div>
        </div>
      </div>

      <div class="qzm-col-3 qzm-card">
        <div class="qzm-card-head"><div><div class="qzm-card-title">流量统计</div><div class="qzm-card-sub">模组累计</div></div></div>
        <div class="qzm-card-body">
          <div class="qzm-kpi-value" style="font-size: 25px">{{ total.value }}<small v-if="total.unit">{{ total.unit }}</small></div>
          <div class="qzm-tiny" style="margin-top: 4px">下行 {{ rx.value }}{{ rx.unit }} · 上行 {{ tx.value }}{{ tx.unit }}</div>
          <div class="qzm-tiny" style="margin-top: 10px">{{ trafficAvailable ? `下行占比 ${trafficRatio}%` : '该模组不支持统计' }}</div>
          <div class="qzm-kpi-bar" style="margin-top: 5px"><i :style="{ width: `${trafficRatio}%` }"></i></div>
          <div class="qzm-tiny" style="margin-top: 8px">重置计划：{{ resetText }}</div>
        </div>
      </div>

      <div class="qzm-col-3 qzm-card">
        <div class="qzm-card-head"><div><div class="qzm-card-title">SIM</div><div class="qzm-card-sub">卡槽与状态</div></div></div>
        <div class="qzm-card-body">
          <div class="qzm-between" style="margin-bottom: 8px">
            <span class="qzm-status" :class="simOk ? 'qzm-status-ok' : 'qzm-status-warn'">
              <i class="qzm-dot" :class="simOk ? 'qzm-dot-ok' : 'qzm-dot-warn'" />{{ simStatus }}
            </span>
            <span class="qzm-chip">{{ sim?.slot ? `槽位 ${sim.slot} / ${sim.slots || '—'}` : '槽位 —' }}</span>
          </div>
          <dl class="qzm-kv" style="grid-template-columns: 1fr">
            <div class="qzm-kv-row"><dt>运营商</dt><dd>{{ operator }}</dd></div>
            <div class="qzm-kv-row"><dt>ISP / PLMN</dt><dd class="qzm-mono">{{ simIspText }}</dd></div>
            <div class="qzm-kv-row"><dt>槽位切换</dt><dd>{{ sim?.switchable ? '支持' : '不支持' }}</dd></div>
          </dl>
        </div>
      </div>

      <div class="qzm-col-12 qzm-card">
        <div class="qzm-card-head"><div><div class="qzm-card-title">设备</div><div class="qzm-card-sub">模组硬件与 USB 链路</div></div></div>
        <div class="qzm-card-body">
          <dl class="qzm-kv">
            <div class="qzm-kv-row"><dt>型号</dt><dd>{{ modem?.model || '—' }}</dd></div>
            <div class="qzm-kv-row"><dt>厂商</dt><dd>{{ modem?.vendor || '—' }}</dd></div>
            <div class="qzm-kv-row"><dt>固件</dt><dd class="qzm-mono">{{ modem?.firmware || '—' }}</dd></div>
            <div class="qzm-kv-row"><dt>AT 端口</dt><dd class="qzm-mono">{{ modem?.at_port || '—' }}</dd></div>
            <div class="qzm-kv-row"><dt>USB</dt><dd>{{ usbText }}</dd></div>
            <div class="qzm-kv-row"><dt>温度</dt><dd class="qzm-mono">{{ tempText }}</dd></div>
            <div class="qzm-kv-row"><dt>电压</dt><dd class="qzm-mono">{{ voltageText }}</dd></div>
            <div class="qzm-kv-row"><dt>连接状态</dt><dd>{{ modem?.connect_status || '—' }}</dd></div>
          </dl>
        </div>
      </div>
    </div>
  </div>
</template>
