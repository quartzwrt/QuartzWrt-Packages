<script setup>
import { computed, onMounted, reactive, ref } from 'vue';
import ConfirmDialog from '../components/ConfirmDialog.vue';
import { fmt } from '../lib/format.js';

const props = defineProps({
  modem: { type: Object, default: null },
  host: { type: Object, required: true }
});

const caps = computed(() => props.modem?.capabilities || {});
const usbText = computed(() => {
  const m = props.modem;
  if (!m?.usb_speed_mbps) return '—';
  return `USB ${m.usb_version || ''} · ${m.usb_speed_mbps} Mbps`.replace('USB  · ', 'USB · ');
});
const tempText = computed(() => props.modem?.temp_c != null ? `${fmt(props.modem.temp_c, 1)} °C` : '—');
const voltageText = computed(() => {
  const mv = props.modem?.voltage_mv;
  return mv ? `${fmt(mv / 1000, 2)} V` : '—';
});

const diag = ref(null);
const dialLog = ref(null);
const atCfg = ref(null);
const loading = ref(false);
const error = ref(null);
const atPort = ref('');
const atCommand = ref('AT+CGMM');
const atOutput = ref('');
const atRunning = ref(false);
const devices = ref([]);
const devicesLoading = ref(false);
const dialog = reactive({ open: false, kind: '', busy: false, requireText: '' });
const scanDialog = reactive({ open: false, type: 'all', busy: false });
const removeDialog = reactive({ open: false, busy: false });
const imeiInput = ref('');
const imeiBusy = ref(false);
const networkBusy = ref(false);
const imeiLast4 = computed(() => String(diag.value?.imei_masked || '').slice(-4));

const logText = computed(() => (dialLog.value?.lines || []).join('\n'));
const atPorts = computed(() => {
  const cfg = atCfg.value;
  if (!cfg) return [];
  return (cfg.valid_ports?.length ? cfg.valid_ports : cfg.ports) || [];
});

async function load() {
  if (!props.modem?.id || !props.host?.diagGet)
    return;
  loading.value = true;
  error.value = null;
  const [d, l, a, m] = await Promise.allSettled([
    props.host.diagGet(props.modem.id),
    props.host.dialLog(props.modem.id, 120),
    props.host.atCfg(props.modem.id),
    props.host.modemsAvailable?.() || Promise.resolve([])
  ]);
  if (d.status === 'fulfilled') diag.value = d.value;
  if (l.status === 'fulfilled') dialLog.value = l.value;
  if (a.status === 'fulfilled') {
    atCfg.value = a.value;
    if (!atPort.value)
      atPort.value = a.value?.using_port || atPorts.value[0] || '';
  }
  if (m.status === 'fulfilled')
    devices.value = m.value?.devices || [];
  if (d.status === 'rejected' && l.status === 'rejected' && a.status === 'rejected')
    error.value = d.reason?.message || String(d.reason);
  loading.value = false;
}

onMounted(load);

async function refreshLog() {
  try {
    dialLog.value = await props.host.dialLog(props.modem.id, 120);
  } catch (e) {
    props.host.notify?.(e.message || String(e), 'error');
  }
}

async function copyLog() {
  try {
    await navigator.clipboard.writeText(logText.value);
    props.host.notify?.('拨号日志已复制', 'info');
  } catch {
    props.host.notify?.('复制失败，请手动选择日志', 'warning');
  }
}

function askClearLog() {
  dialog.kind = 'clear';
  dialog.requireText = '';
  dialog.open = true;
}

function askScan(type) {
  scanDialog.type = type;
  scanDialog.open = true;
}

async function runScan() {
  scanDialog.busy = true;
  try {
    await props.host.modemsScan(scanDialog.type);
    props.host.notify?.('扫描已排队；qmodem 会自动发现并添加模组', 'info');
    scanDialog.open = false;
    setTimeout(loadDevices, 4000);
  } catch (e) {
    props.host.notify?.(e.message || String(e), 'error');
  } finally {
    scanDialog.busy = false;
  }
}

async function loadDevices() {
  devicesLoading.value = true;
  try {
    const res = await props.host.modemsAvailable?.();
    devices.value = res?.devices || [];
  } catch {
    devices.value = [];
  } finally {
    devicesLoading.value = false;
  }
}

async function removeModem() {
  removeDialog.busy = true;
  try {
    await props.host.modemRemove(props.modem.id);
    props.host.notify?.('模组已移除；当前页面可能失去连接', 'info');
    removeDialog.open = false;
  } catch (e) {
    props.host.notify?.(e.message || String(e), 'error');
  } finally {
    removeDialog.busy = false;
  }
}

async function recoverNetwork(auto = false) {
  networkBusy.value = true;
  try {
    await props.host.networkRestart(props.modem.id);
    props.host.notify?.('网络服务已恢复', 'info');
    await load();
  } catch (e) {
    props.host.notify?.(`网络恢复失败：${e.message || e}`, 'error');
  } finally {
    networkBusy.value = false;
  }
}

function askNetworkRestart() {
  dialog.kind = 'network-restart';
  dialog.requireText = '';
  dialog.open = true;
}

function askReboot(method) {
  dialog.kind = method === 'hard' ? 'reboot-hard' : 'reboot-soft';
  dialog.requireText = method === 'hard' ? 'REBOOT' : '';
  dialog.open = true;
}

function askIMEI() {
  const value = imeiInput.value.trim();
  if (!/^[0-9]{15}$/.test(value)) {
    props.host.notify?.('IMEI 必须是 15 位数字', 'warning');
    return;
  }
  if (!imeiLast4.value) {
    props.host.notify?.('当前 IMEI 不可用，无法确认', 'error');
    return;
  }
  dialog.kind = 'imei';
  dialog.requireText = imeiLast4.value;
  dialog.open = true;
}

function askAT() {
  dialog.requireText = '';
  if (!atCommand.value.trim()) {
    props.host.notify?.('请输入 AT 查询命令', 'warning');
    return;
  }
  dialog.open = true;
  dialog.kind = 'at';
}

async function confirmDialog() {
  if (dialog.busy)
    return;
  dialog.busy = true;
  try {
    if (dialog.kind === 'clear') {
      await props.host.dialLogClear(props.modem.id);
      props.host.notify?.('拨号日志已清空', 'info');
      dialog.open = false;
      await refreshLog();
    } else if (dialog.kind === 'at') {
      atRunning.value = true;
      const res = await props.host.atSend(props.modem.id, atPort.value, atCommand.value.trim());
      atOutput.value = res.output || '(空响应)';
      dialog.open = false;
    } else if (dialog.kind === 'reboot-soft' || dialog.kind === 'reboot-hard') {
      const method = dialog.kind === 'reboot-hard' ? 'hard' : 'soft';
      let rebootError = null;
      try {
        await props.host.reboot(props.modem.id, method);
      } catch (e) {
        rebootError = e;
      }
      dialog.open = false;
      if (method === 'soft') {
        props.host.notify?.(rebootError ? '重启响应丢失，45 秒后自动恢复网络服务' : '已发起软重启，45 秒后自动恢复网络服务', 'warning');
        setTimeout(() => recoverNetwork(true), 45000);
      } else {
        props.host.notify?.('已发起硬重启', 'info');
      }
    } else if (dialog.kind === 'network-restart') {
      dialog.open = false;
      await recoverNetwork(true);
    } else if (dialog.kind === 'imei') {
      imeiBusy.value = true;
      const res = await props.host.imeiSet(props.modem.id, imeiInput.value.trim(), imeiLast4.value);
      if (res?.imei_masked)
        diag.value = { ...(diag.value || {}), imei_masked: res.imei_masked };
      imeiInput.value = '';
      props.host.notify?.('IMEI 已写入；需要重启模组后生效', 'info');
      dialog.open = false;
    }
  } catch (e) {
    props.host.notify?.(e.message || String(e), 'error');
  } finally {
    dialog.busy = false;
    atRunning.value = false;
    imeiBusy.value = false;
  }
}
</script>

<template>
  <div class="qzm-stack">
    <div v-if="error" class="qzm-banner qzm-banner-err">
      <span><strong>诊断信息读取失败。</strong> {{ error }}</span>
      <span class="qzm-spacer"></span>
      <button class="qzm-btn qzm-btn-ghost" type="button" @click="load">重试</button>
    </div>

    <div class="qzm-banner">
      <svg class="qzm-icon" viewBox="0 0 24 24"><circle cx="12" cy="12" r="8.5"/><path d="M12 11v5M12 8v.5"/></svg>
      <span><strong>M4 诊断与工具。</strong> AT 控制台可执行任意 AT 命令（含写入）；重启、IMEI 与模组扫描/移除均需二次确认。</span>
    </div>

    <div class="qzm-card">
      <div class="qzm-card-head">
        <div><div class="qzm-card-title">设备信息</div><div class="qzm-card-sub">模组、固件与链路</div></div>
        <div class="qzm-card-actions">
          <span class="qzm-status" :class="modem?.registered ? 'qzm-status-ok' : 'qzm-status-warn'">
            <i class="qzm-dot" :class="modem?.registered ? 'qzm-dot-ok' : 'qzm-dot-warn'" />{{ modem?.registered ? '已注册' : '未注册' }}
          </span>
        </div>
      </div>
      <div class="qzm-card-body">
        <dl class="qzm-kv">
          <div class="qzm-kv-row"><dt>型号</dt><dd>{{ modem?.model || '—' }}</dd></div>
          <div class="qzm-kv-row"><dt>厂商</dt><dd>{{ modem?.vendor || '—' }}</dd></div>
          <div class="qzm-kv-row"><dt>固件</dt><dd class="qzm-mono">{{ modem?.firmware || '—' }}</dd></div>
          <div class="qzm-kv-row"><dt>AT 端口</dt><dd class="qzm-mono">{{ modem?.at_port || '—' }}</dd></div>
          <div class="qzm-kv-row"><dt>IMEI</dt><dd class="qzm-mono">{{ diag?.imei_masked || '—' }}</dd></div>
          <div class="qzm-kv-row"><dt>USB</dt><dd>{{ usbText }}</dd></div>
          <div class="qzm-kv-row"><dt>温度 / 电压</dt><dd class="qzm-mono">{{ tempText }} / {{ voltageText }}</dd></div>
          <div class="qzm-kv-row"><dt>连接状态</dt><dd>{{ modem?.connect_status || '—' }}</dd></div>
        </dl>
        <div class="qzm-chip-row" style="margin-top: 10px">
          <span class="qzm-chip">短信 {{ caps.sms ? '支持' : '不支持' }}</span>
          <span class="qzm-chip">SIM 切换 {{ caps.sim_switch ? '支持' : '不支持' }}</span>
          <span class="qzm-chip">流量统计 {{ caps.stats ? '支持' : '不支持' }}</span>
          <span class="qzm-chip">当前频段 {{ caps.current_band ? '支持' : '不支持' }}</span>
        </div>
      </div>
    </div>

    <div class="qzm-grid">
      <div class="qzm-col-6 qzm-card">
        <div class="qzm-card-head">
          <div><div class="qzm-card-title">网络与能力</div><div class="qzm-card-sub">DNS、禁用功能、重启能力</div></div>
        </div>
        <div class="qzm-card-body">
          <dl class="qzm-kv">
            <div class="qzm-kv-row"><dt>IPv4 DNS</dt><dd class="qzm-mono">{{ diag?.dns?.ipv4?.join(' · ') || '—' }}</dd></div>
            <div class="qzm-kv-row"><dt>IPv6 DNS</dt><dd class="qzm-mono">{{ diag?.dns?.ipv6?.join(' · ') || '—' }}</dd></div>
            <div class="qzm-kv-row"><dt>软重启</dt><dd>{{ diag?.reboot_caps?.soft ? '支持' : '不支持' }}</dd></div>
            <div class="qzm-kv-row"><dt>硬重启</dt><dd>{{ diag?.reboot_caps?.hard ? '支持' : '不支持' }}</dd></div>
          </dl>
          <div class="qzm-chip-row" style="margin-top: 10px">
            <span v-for="f in diag?.disabled_features || []" :key="f" class="qzm-chip">{{ f }}</span>
            <span v-if="!(diag?.disabled_features || []).length" class="qzm-tiny">未上报禁用功能</span>
          </div>
          <p v-if="diag?.errors?.length" class="qzm-tiny" style="margin: 10px 0 0">{{ diag.errors.join('；') }}</p>
        </div>
      </div>

      <div class="qzm-col-6 qzm-card">
        <div class="qzm-card-head">
          <div><div class="qzm-card-title">AT 控制台</div><div class="qzm-card-sub">任意 AT 命令；写入可能改变配置或断网</div></div>
          <div class="qzm-card-actions"><span class="qzm-chip qzm-mono">{{ atPort || '—' }}</span></div>
        </div>
        <div class="qzm-card-body">
          <div class="qzm-at-row">
            <div class="qzm-field">
              <label for="qzm-at-port">端口</label>
              <select id="qzm-at-port" v-model="atPort" class="qzm-select">
                <option v-for="p in atPorts" :key="p" :value="p">{{ p }}</option>
              </select>
            </div>
            <div class="qzm-field" style="flex: 1 1 260px">
              <label for="qzm-at-cmd">命令</label>
              <input id="qzm-at-cmd" v-model="atCommand" class="qzm-input qzm-mono" list="qzm-at-cmds" autocomplete="off" />
              <datalist id="qzm-at-cmds">
                <option v-for="cmd in atCfg?.commands || []" :key="cmd.value" :value="cmd.value">{{ cmd.name }}</option>
              </datalist>
            </div>
            <button class="qzm-btn qzm-btn-primary" type="button" :disabled="atRunning || !atPort" @click="askAT">{{ atRunning ? '查询中…' : '运行' }}</button>
          </div>
          <pre class="qzm-at-output">{{ atOutput || 'AT 输出会显示在这里。' }}</pre>
          <p class="qzm-tiny" style="margin: 8px 0 0">AT 命令直接作用于模组；CFUN、CGDCONT、锁频、IMEI 等操作可能改变配置或断开网络，执行前请确认。</p>
        </div>
      </div>

      <div class="qzm-col-12 qzm-card">
        <div class="qzm-card-head">
          <div><div class="qzm-card-title">模组管理</div><div class="qzm-card-sub">扫描由 qmodem 自动发现并添加；移除当前模组会断网</div></div>
          <div class="qzm-card-actions">
            <button class="qzm-btn qzm-btn-ghost" type="button" @click="askScan('usb')">扫描 USB</button>
            <button class="qzm-btn qzm-btn-ghost" type="button" @click="askScan('pcie')">扫描 PCIe</button>
            <button class="qzm-btn" type="button" @click="askScan('all')">全量扫描</button>
          </div>
        </div>
        <div class="qzm-card-body">
          <div class="qzm-row" style="justify-content: space-between; margin-bottom: 10px">
            <span class="qzm-tiny">可用设备 {{ devices.length }} 个{{ devicesLoading ? ' · 读取中…' : '' }}</span>
            <button class="qzm-btn qzm-btn-ghost" type="button" @click="loadDevices">刷新列表</button>
          </div>
          <div v-if="devices.length" class="qzm-device-list">
            <div v-for="device in devices.slice(0, 12)" :key="device.id" class="qzm-device-row">
              <span class="qzm-chip qzm-mono">{{ device.type || '—' }}</span>
              <span class="qzm-device-label">{{ device.label || device.id }}</span>
              <span class="qzm-tiny qzm-mono">{{ device.path || '' }}</span>
            </div>
            <p v-if="devices.length > 12" class="qzm-tiny" style="margin: 8px 0 0">仅显示前 12 个；共 {{ devices.length }} 个。</p>
          </div>
          <p v-else class="qzm-tiny" style="margin: 0">暂无扫描结果。扫描会排队执行，完成后列表自动刷新。</p>
          <div class="qzm-form-actions">
            <button class="qzm-btn qzm-btn-danger" type="button" @click="removeDialog.open = true">移除当前模组</button>
            <span class="qzm-tiny">会删除 qmodem 配置并停止该实例；仅在准备拔卡/换模组时使用。</span>
          </div>
        </div>
      </div>

      <div class="qzm-col-12 qzm-card">
        <div class="qzm-card-head">
          <div><div class="qzm-card-title">模组操作</div><div class="qzm-card-sub">重启与 IMEI；均需二次确认</div></div>
        </div>
        <div class="qzm-card-body">
          <div class="qzm-form">
            <div class="qzm-field qzm-field-wide">
              <span class="qzm-field-label">重启模组</span>
              <div class="qzm-row">
                <button class="qzm-btn" type="button" :disabled="!diag?.reboot_caps?.soft" @click="askReboot('soft')">软重启</button>
                <button class="qzm-btn qzm-btn-danger" type="button" :disabled="!diag?.reboot_caps?.hard" @click="askReboot('hard')">硬重启</button>
                <button class="qzm-btn qzm-btn-ghost" type="button" :disabled="networkBusy" @click="askNetworkRestart">{{ networkBusy ? '恢复中…' : '恢复网络服务' }}</button>
              </div>
              <span class="qzm-help">软重启会重新初始化模组；硬重启会断电重启，断网时间更长。硬重启需输入 <span class="qzm-mono">REBOOT</span> 确认。</span>
            </div>
            <div class="qzm-field">
              <span class="qzm-field-label">当前 IMEI</span>
              <span class="qzm-mono">{{ diag?.imei_masked || '—' }}</span>
            </div>
            <div class="qzm-field">
              <label for="qzm-new-imei">新 IMEI（15 位数字）</label>
              <input id="qzm-new-imei" v-model="imeiInput" class="qzm-input qzm-mono" inputmode="numeric" maxlength="15" autocomplete="off" placeholder="000000000000000" />
            </div>
            <div class="qzm-field qzm-field-wide">
              <div class="qzm-row">
                <button class="qzm-btn qzm-btn-danger" type="button" :disabled="imeiBusy || !diag?.imei_masked" @click="askIMEI">{{ imeiBusy ? '写入中…' : '修改 IMEI' }}</button>
                <span class="qzm-help">需要输入当前 IMEI 末 4 位确认；修改后需重启模组生效。部分地区对改 IMEI 有法律限制，请自行确认。</span>
              </div>
            </div>
          </div>
        </div>
      </div>

      <div class="qzm-col-12 qzm-card">
        <div class="qzm-card-head">
          <div><div class="qzm-card-title">拨号日志</div><div class="qzm-card-sub">最近 {{ dialLog?.lines?.length || 0 }} / {{ dialLog?.total || 0 }} 行</div></div>
          <div class="qzm-card-actions">
            <button class="qzm-btn qzm-btn-ghost" type="button" @click="refreshLog">刷新</button>
            <button class="qzm-btn qzm-btn-ghost" type="button" @click="copyLog">复制</button>
            <button class="qzm-btn qzm-btn-danger" type="button" @click="askClearLog">清空</button>
          </div>
        </div>
        <div class="qzm-card-body">
          <div v-if="loading && !dialLog" class="qzm-skeleton qzm-sk-card"></div>
          <pre v-else class="qzm-log">{{ logText || '暂无拨号日志。' }}</pre>
        </div>
      </div>
    </div>

    <ConfirmDialog
      :open="dialog.open && dialog.kind === 'clear'"
      title="清空拨号日志"
      message="只会删除 qmodem 的拨号日志文件，不会断开或重拨当前连接。"
      confirm-text="清空"
      danger
      :busy="dialog.busy"
      @confirm="confirmDialog"
      @cancel="dialog.open = false"
    />
    <ConfirmDialog
      :open="dialog.open && dialog.kind === 'at'"
      title="执行 AT 命令"
      :message="`端口：${atPort}`"
      :details="[atCommand, 'AT 命令直接作用于模组；可能断网、锁频或修改 IMEI。']"
      confirm-text="执行"
      danger
      :busy="dialog.busy"
      @confirm="confirmDialog"
      @cancel="dialog.open = false"
    />
    <ConfirmDialog
      :open="dialog.open && dialog.kind === 'reboot-soft'"
      title="软重启模组"
      message="模组会重新初始化，当前数据连接会短暂中断。"
      confirm-text="软重启"
      danger
      :busy="dialog.busy"
      @confirm="confirmDialog"
      @cancel="dialog.open = false"
    />
    <ConfirmDialog
      :open="dialog.open && dialog.kind === 'reboot-hard'"
      title="硬重启模组"
      message="硬重启会断电重启模组，断网时间更长；正在进行的 AT/短消息操作也会中断。"
      :details="['输入 REBOOT 以确认这是有意操作。']"
      confirm-text="硬重启"
      require-text="REBOOT"
      danger
      :busy="dialog.busy"
      @confirm="confirmDialog"
      @cancel="dialog.open = false"
    />
    <ConfirmDialog
      :open="scanDialog.open"
      title="扫描模组"
      :message="`将执行 ${scanDialog.type === 'all' ? '全量' : scanDialog.type.toUpperCase()} 扫描。`"
      :details="['扫描可能新增或移除 qmodem 模组实例，并触发重新拨号。', '扫描完成后列表会自动刷新。']"
      confirm-text="开始扫描"
      danger
      :busy="scanDialog.busy"
      @confirm="runScan"
      @cancel="scanDialog.open = false"
    />
    <ConfirmDialog
      :open="removeDialog.open"
      title="移除当前模组"
      :message="`将从 qmodem 配置中删除 ${modem?.model || modem?.id} 并停止其实例。`"
      :details="['当前模组的数据连接会立即中断。', '仅在准备拔卡/换模组时使用；重新插入后需要重新扫描/配置。']"
      confirm-text="移除模组"
      :require-text="modem?.model || modem?.id || ''"
      danger
      :busy="removeDialog.busy"
      @confirm="removeModem"
      @cancel="removeDialog.open = false"
    />
    <ConfirmDialog
      :open="dialog.open && dialog.kind === 'network-restart'"
      title="恢复网络服务"
      message="将重启 qmodem_network 并等待模组重新拨号；网络会短暂中断。"
      confirm-text="恢复"
      danger
      :busy="dialog.busy"
      @confirm="confirmDialog"
      @cancel="dialog.open = false"
    />
    <ConfirmDialog
      :open="dialog.open && dialog.kind === 'imei'"
      title="修改 IMEI"
      :message="`新 IMEI：${imeiInput}`"
      :details="['需要输入当前 IMEI 末 4 位确认。', '写入后需重启模组生效；部分地区对改 IMEI 有法律限制。']"
      confirm-text="写入 IMEI"
      :require-text="dialog.requireText"
      danger
      :busy="dialog.busy"
      @confirm="confirmDialog"
      @cancel="dialog.open = false"
    />
  </div>
</template>
