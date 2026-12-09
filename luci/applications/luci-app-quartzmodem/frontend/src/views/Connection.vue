<script setup>
import { computed, reactive, ref, watch } from 'vue';
import ConfirmDialog from '../components/ConfirmDialog.vue';
import { apnSuggestion } from '../lib/apn.js';
import { fmtRate, networkLabel, operatorLabel } from '../lib/format.js';

const props = defineProps({
  modem: { type: Object, default: null },
  host: { type: Object, required: true }
});
const emit = defineEmits(['refresh', 'navigate']);

const dial = computed(() => props.modem?.dial || null);
const settings = computed(() => props.modem?.settings || null);
const network = computed(() => networkLabel(props.modem));
const operator = computed(() => operatorLabel(props.modem));
const status = computed(() => props.modem?.dial?.running ? '已连接' : (props.modem?.registered ? '已注册' : '未连接'));

const cfg = ref(null);
const loading = ref(false);
const error = ref(null);
const busy = ref('');
const prefer = ref([]);
const preferOptions = ref([]);
// Fibocom FM350 activates PDP context 0 only with a real APN; an empty APN
// makes CGACT return +CME ERROR 5848 and the dial loop never gets an address.
const isFm350 = computed(() => /fm350/i.test(props.modem?.model || cfg.value?.model || ''));
const apnInfo = computed(() => apnSuggestion(props.modem));
const apnSuggested = ref(false);

const form = reactive({
  enabled: true,
  forceSetApn: false,
  useUbus: false,
  apn: '',
  pdpType: 'ipv4v6',
  pdpIndex: '',
  auth: 'none',
  username: '',
  password: '',
  pincode: '',
  dns: '',
  metric: '',
  clearPassword: false,
  clearPin: false
});

const apnRequired = computed(() => isFm350.value && !form.apn.trim());

const dialog = reactive({
  open: false,
  kind: '',
  title: '',
  message: '',
  details: [],
  confirmText: '',
  danger: false,
  busy: false
});

function applyConfig(data) {
  cfg.value = data;
  const d = data?.dial || {};
  form.enabled = !!d.enabled;
  form.forceSetApn = !!d.force_set_apn;
  form.useUbus = !!d.use_ubus;
  form.apn = d.apn || '';
  apnSuggested.value = false;
  // FM350 cannot dial with an empty APN; pre-fill the carrier default so the
  // first configuration only needs a Save. Other modems keep their empty APN
  // semantics and only see the suggestion button.
  if (!form.apn && isFm350.value && apnInfo.value) {
    form.apn = apnInfo.value.apn;
    apnSuggested.value = true;
  }
  form.pdpType = d.pdp_type || 'ipv4v6';
  form.pdpIndex = d.pdp_index || '';
  form.auth = d.auth || 'none';
  form.username = d.username || '';
  form.password = '';
  form.pincode = '';
  form.dns = (d.dns || []).join('\n');
  form.metric = d.metric || '';
  form.clearPassword = false;
  form.clearPin = false;
  prefer.value = [...(data?.network_prefer || [])];
  preferOptions.value = [...(data?.prefer_options || [])];
}

async function loadConfig() {
  if (!props.modem?.id || !props.host?.configGet)
    return;
  loading.value = true;
  error.value = null;
  try {
    applyConfig(await props.host.configGet(props.modem.id));
  } catch (e) {
    error.value = e.message || String(e);
    cfg.value = null;
  } finally {
    loading.value = false;
  }
}

watch(() => props.modem?.id, loadConfig, { immediate: true });

function parseDNS(text) {
  return String(text || '')
    .split(/[\s,;]+/)
    .map(v => v.trim())
    .filter(Boolean);
}

function buildPatch() {
  const patch = {
    enabled: form.enabled,
    force_set_apn: form.forceSetApn,
    use_ubus: form.useUbus,
    apn: form.apn,
    pdp_index: form.pdpIndex,
    pdp_type: form.pdpType,
    auth: form.auth,
    username: form.username,
    dns: parseDNS(form.dns),
    metric: form.metric
  };
  if (form.clearPassword)
    patch.password = '';
  else if (form.password)
    patch.password = form.password;
  if (form.clearPin)
    patch.pincode = '';
  else if (form.pincode)
    patch.pincode = form.pincode;
  return patch;
}

function fillApn() {
  if (!apnInfo.value)
    return;
  form.apn = apnInfo.value.apn;
  apnSuggested.value = true;
  props.host.notify?.(`已填入推荐 APN：${apnInfo.value.apn}（${apnInfo.value.name}）`, 'info');
}

function onApnInput() {
  apnSuggested.value = false;
}

function openDialog(kind, opts) {
  Object.assign(dialog, {
    open: true,
    kind,
    busy: false,
    title: opts.title,
    message: opts.message || '',
    details: opts.details || [],
    confirmText: opts.confirmText || '确认',
    danger: !!opts.danger
  });
}

function closeDialog() {
  if (!dialog.busy)
    dialog.open = false;
}

function askSave() {
  openDialog('save', {
    title: '保存接入配置',
    message: '配置会写入 /etc/config/qmodem。保存本身不会断网，但 APN/PDP/认证等变更要重新拨号后才生效。',
    details: ['密码与 PIN 只写不读，保存后不会回显。', '如需立即生效，保存后在拨号卡点「重新拨号」。'],
    confirmText: '保存'
  });
}

function askDial(action) {
  if (action === 'dial') {
    openDialog('dial', {
      title: '发起拨号',
      message: '将立即尝试建立数据连接。',
      confirmText: '拨号'
    });
    return;
  }
  if (action === 'hang') {
    openDialog('hang', {
      title: '断开连接',
      message: '断开后，依赖该模组的设备将暂时无法上网。',
      details: ['频段锁定和接入配置不会被修改。'],
      confirmText: '断开',
      danger: true
    });
    return;
  }
  openDialog('redial', {
    title: '重新拨号',
    message: '当前数据连接会短暂中断，随后重新注册网络并拨号。',
    details: ['如果正在远程管理路由器，连接可能短暂丢失。'],
    confirmText: '重新拨号',
    danger: true
  });
}

function askPrefer() {
  if (!prefer.value.length) {
    props.host.notify?.('至少选择一个网络类型', 'warning');
    return;
  }
  openDialog('prefer', {
    title: '应用网络偏好',
    message: '模组会按所选网络类型重新选网，期间可能短暂失去服务。',
    details: [`已选择：${prefer.value.join(' / ')}`],
    confirmText: '应用',
    danger: true
  });
}

async function confirmDialog() {
  if (dialog.busy)
    return;
  dialog.busy = true;
  try {
    if (dialog.kind === 'save') {
      savingAction('save');
      await props.host.configSet(props.modem.id, buildPatch());
      props.host.notify?.('接入配置已保存；重新拨号后生效', 'info');
      dialog.open = false;
      await loadConfig();
      emit('refresh');
    } else if (dialog.kind === 'dial' || dialog.kind === 'hang' || dialog.kind === 'redial') {
      savingAction(dialog.kind);
      await props.host.dial(props.modem.id, dialog.kind);
      props.host.notify?.({ dial: '已发起拨号', hang: '已断开连接', redial: '已发起重新拨号' }[dialog.kind], 'info');
      dialog.open = false;
      emit('refresh');
      setTimeout(loadConfig, 1600);
    } else if (dialog.kind === 'prefer') {
      savingAction('prefer');
      await props.host.networkSet(props.modem.id, [...prefer.value]);
      props.host.notify?.(`网络偏好已应用：${prefer.value.join(' / ')}`, 'info');
      dialog.open = false;
      emit('refresh');
      setTimeout(loadConfig, 1600);
    }
  } catch (e) {
    props.host.notify?.(e.message || String(e), 'error');
  } finally {
    dialog.busy = false;
    busy.value = '';
  }
}

function savingAction(kind) {
  busy.value = kind;
}

function togglePrefer(value) {
  const i = prefer.value.indexOf(value);
  if (i >= 0)
    prefer.value.splice(i, 1);
  else
    prefer.value.push(value);
}
</script>

<template>
  <div class="qzm-stack">
    <div v-if="error" class="qzm-banner qzm-banner-err">
      <svg class="qzm-icon" viewBox="0 0 24 24"><path d="M12 4 21 20H3z"/><path d="M12 9v5M12 17.5v.5"/></svg>
      <span><strong>接入配置读取失败。</strong> {{ error }}。拨号控制仍可使用。</span>
      <span class="qzm-spacer"></span>
      <button class="qzm-btn qzm-btn-ghost" type="button" @click="loadConfig">重试</button>
    </div>

    <div class="qzm-card">
      <div class="qzm-card-head">
        <div><div class="qzm-card-title">拨号状态</div><div class="qzm-card-sub">当前连接的实时状态与拨号控制</div></div>
        <div class="qzm-card-actions">
          <span class="qzm-status" :class="dial?.running ? 'qzm-status-ok' : 'qzm-status-warn'">
            <i class="qzm-dot" :class="dial?.running ? 'qzm-dot-ok' : 'qzm-dot-warn'" />{{ status }}
          </span>
        </div>
      </div>
      <div class="qzm-card-body">
        <dl class="qzm-kv">
          <div class="qzm-kv-row"><dt>IPv4</dt><dd class="qzm-mono">{{ dial?.ipv4 || '—' }}</dd></div>
          <div class="qzm-kv-row"><dt>运营商</dt><dd>{{ operator }}</dd></div>
          <div class="qzm-kv-row"><dt>网络模式</dt><dd>{{ network }}</dd></div>
          <div class="qzm-kv-row"><dt>拨号方式</dt><dd class="qzm-mono">{{ settings?.usb_mode ? settings.usb_mode.toUpperCase() : '—' }}</dd></div>
          <div class="qzm-kv-row"><dt>下行速率</dt><dd class="qzm-mono">{{ fmtRate(dial?.rx_bps) }}</dd></div>
          <div class="qzm-kv-row"><dt>上行速率</dt><dd class="qzm-mono">{{ fmtRate(dial?.tx_bps) }}</dd></div>
        </dl>
        <div class="qzm-form-actions">
          <button v-if="!dial?.running" class="qzm-btn qzm-btn-primary" type="button" :disabled="!!busy" @click="askDial('dial')">连接</button>
          <button v-else class="qzm-btn qzm-btn-danger" type="button" :disabled="!!busy" @click="askDial('hang')">断开</button>
          <button class="qzm-btn" type="button" :disabled="!!busy" @click="askDial('redial')">重新拨号</button>
          <span class="qzm-spacer"></span>
          <span class="qzm-tiny">重新拨号会短暂断网</span>
        </div>
      </div>
    </div>

    <div class="qzm-grid">
      <div class="qzm-col-8 qzm-card">
        <div class="qzm-card-head">
          <div><div class="qzm-card-title">接入配置</div><div class="qzm-card-sub">APN / PDP / 认证 / DNS；密码与 PIN 只写不回显</div></div>
          <div class="qzm-card-actions"><span v-if="cfg" class="qzm-chip qzm-mono">{{ modem?.model || cfg.model || '—' }}</span></div>
        </div>
        <div class="qzm-card-body">
          <div v-if="loading && !cfg" class="qzm-skeleton qzm-sk-card"></div>
          <template v-else-if="cfg">
            <div class="qzm-form">
              <div class="qzm-field qzm-field-wide">
                <label class="qzm-check"><input v-model="form.enabled" type="checkbox" />启用拨号</label>
                <span class="qzm-help">关闭后 qmodem 不会为该模组发起数据拨号。</span>
              </div>

              <div class="qzm-field">
                <label for="qzm-apn">APN</label>
                <input id="qzm-apn" v-model="form.apn" class="qzm-input" list="qzm-apn-candidates" :placeholder="isFm350 ? '必填，如 3gnet / cmnet / ctnet' : '留空自动选择'" autocomplete="off" @input="onApnInput" />
                <datalist v-if="apnInfo" id="qzm-apn-candidates">
                  <option v-for="item in apnInfo.candidates" :key="item" :value="item" />
                </datalist>
                <div v-if="apnInfo" class="qzm-apn-hint">
                  <span>推荐：<span class="qzm-mono">{{ apnInfo.apn }}</span>（{{ apnInfo.name }}）</span>
                  <button v-if="form.apn !== apnInfo.apn" class="qzm-btn qzm-btn-ghost qzm-btn-inline" type="button" @click="fillApn">填入</button>
                </div>
                <span v-if="apnSuggested" class="qzm-help">已按运营商填入推荐 APN；保存并重新拨号后生效。如运营商另有专用 APN，请手动修改。</span>
                <span v-if="apnRequired" class="qzm-help qzm-help-warn">FM350 必须填写运营商 APN；留空时 PDP 激活会返回 <span class="qzm-mono">+CME ERROR 5848</span>，无法拨号。</span>
              </div>
              <div class="qzm-field">
                <label for="qzm-pdp-type">PDP 类型</label>
                <select id="qzm-pdp-type" v-model="form.pdpType" class="qzm-select">
                  <option value="ip">IPv4</option>
                  <option value="ipv6">IPv6</option>
                  <option value="ipv4v6">IPv4/IPv6</option>
                  <option value="ethernet">Ethernet</option>
                </select>
              </div>
              <div class="qzm-field">
                <label for="qzm-pdp-index">PDP 上下文索引</label>
                <input id="qzm-pdp-index" v-model="form.pdpIndex" class="qzm-input" inputmode="numeric" placeholder="留空默认" autocomplete="off" />
              </div>
              <div class="qzm-field">
                <label for="qzm-metric">路由 metric</label>
                <input id="qzm-metric" v-model="form.metric" class="qzm-input" inputmode="numeric" placeholder="留空默认" autocomplete="off" />
              </div>
              <div class="qzm-field">
                <label for="qzm-auth">认证方式</label>
                <select id="qzm-auth" v-model="form.auth" class="qzm-select">
                  <option value="none">NONE</option>
                  <option value="pap">PAP</option>
                  <option value="chap">CHAP</option>
                  <option value="MsChapV2">MSCHAPv2</option>
                </select>
              </div>
              <div class="qzm-field">
                <label for="qzm-username">认证用户名</label>
                <input id="qzm-username" v-model="form.username" class="qzm-input" autocomplete="off" />
              </div>
              <div class="qzm-field">
                <label for="qzm-password">认证密码</label>
                <input id="qzm-password" v-model="form.password" class="qzm-input" type="password" autocomplete="new-password" :placeholder="cfg.dial.password_set ? '已设置，留空不修改' : '未设置'" />
                <label v-if="cfg.dial.password_set" class="qzm-check"><input v-model="form.clearPassword" type="checkbox" />清除已保存密码</label>
              </div>
              <div class="qzm-field">
                <label for="qzm-pin">SIM PIN</label>
                <input id="qzm-pin" v-model="form.pincode" class="qzm-input" type="password" inputmode="numeric" autocomplete="new-password" :placeholder="cfg.dial.pin_set ? '已设置，留空不修改' : '未设置'">
                <label v-if="cfg.dial.pin_set" class="qzm-check"><input v-model="form.clearPin" type="checkbox" />清除已保存 PIN</label>
              </div>
              <div class="qzm-field qzm-field-wide">
                <label for="qzm-dns">DNS 服务器</label>
                <textarea id="qzm-dns" v-model="form.dns" class="qzm-input" placeholder="每行一个，留空使用运营商 DNS"></textarea>
                <span class="qzm-help">最多 4 个 IPv4/IPv6 地址。</span>
              </div>
              <div class="qzm-field">
                <label class="qzm-check"><input v-model="form.forceSetApn" type="checkbox" />强制设置 APN</label>
              </div>
              <div class="qzm-field">
                <label class="qzm-check"><input v-model="form.useUbus" type="checkbox" />使用 ubus 拨号</label>
              </div>
            </div>
            <div class="qzm-form-actions">
              <button class="qzm-btn qzm-btn-primary" type="button" :disabled="!!busy" @click="askSave">{{ busy === 'save' ? '保存中…' : '保存配置' }}</button>
              <span class="qzm-spacer"></span>
              <span class="qzm-tiny">保存后需重新拨号生效</span>
            </div>
          </template>
          <p v-else class="qzm-tiny">接入配置不可用；请确认 qmodem 的 UCI section 存在。</p>
        </div>
      </div>

      <div class="qzm-col-4 qzm-card">
        <div class="qzm-card-head"><div><div class="qzm-card-title">网络偏好</div><div class="qzm-card-sub">按网络类型重新选网</div></div></div>
        <div class="qzm-card-body">
          <div v-if="preferOptions.length" class="qzm-pref-list">
            <label v-for="item in preferOptions" :key="item" class="qzm-check">
              <input type="checkbox" :checked="prefer.includes(item)" @change="togglePrefer(item)" />
              {{ item }}
            </label>
          </div>
          <p v-else class="qzm-tiny">模组未上报可选的网络类型。</p>
          <p class="qzm-tiny" style="margin: 12px 0 0">修改网络偏好会触发模组重新选网，期间可能短暂失去服务。</p>
          <div class="qzm-form-actions">
            <button class="qzm-btn" type="button" :disabled="!!busy || !preferOptions.length" @click="askPrefer">{{ busy === 'prefer' ? '应用中…' : '应用偏好' }}</button>
          </div>
          <div class="qzm-banner" style="margin-top: 12px">
            <svg class="qzm-icon" viewBox="0 0 24 24"><circle cx="12" cy="12" r="8.5"/><path d="M12 11v5M12 8v.5"/></svg>
            <span>频段锁定已移到「信号」页，与实时小区信息放在一起。</span>
          </div>
          <button class="qzm-btn qzm-btn-ghost" type="button" style="margin-top: 6px" @click="$emit('navigate', 'signal')">打开信号页</button>
        </div>
      </div>
    </div>

    <ConfirmDialog
      :open="dialog.open"
      :title="dialog.title"
      :message="dialog.message"
      :details="dialog.details"
      :confirm-text="dialog.confirmText"
      :danger="dialog.danger"
      :busy="dialog.busy"
      @confirm="confirmDialog"
      @cancel="closeDialog"
    />
  </div>
</template>
