<script setup>
import { computed, reactive, ref, watch } from 'vue';
import ConfirmDialog from '../components/ConfirmDialog.vue';

const props = defineProps({
  modem: { type: Object, default: null },
  host: { type: Object, required: true }
});

const messages = ref([]);
const loading = ref(false);
const syncing = ref(false);
const error = ref(null);
const mode = ref('');
const selectedKey = ref('');
const composing = ref(false);
const storage = ref(null);
const smsConfig = ref(null);
const busy = ref(false);

const compose = reactive({ recipient: '', content: '' });
const dialog = reactive({ open: false, busy: false });
const deleteDialog = reactive({ open: false, busy: false, ids: [], label: '' });

function normAddress(value) {
  const s = String(value || '').replace(/[\s()\-]/g, '');
  return s || String(value || '');
}

function addressOf(m) {
  return m.type === 'sent' ? (m.recipient || m.conversation_contact || '') : (m.sender || m.conversation_contact || '');
}

function groupKey(m) {
  return normAddress(m.conversation_contact || addressOf(m));
}

const conversations = computed(() => {
  const groups = new Map();
  for (const m of messages.value) {
    const key = groupKey(m);
    if (!key)
      continue;
    let g = groups.get(key);
    if (!g) {
      g = { key, contact: m.conversation_contact || addressOf(m), messages: [], last: 0, unread: 0 };
      groups.set(key, g);
    }
    g.messages.push(m);
    g.last = Math.max(g.last, Number(m.timestamp) || 0);
    if (m.type === 'received' && !m.is_read)
      g.unread++;
    if (m.conversation_contact && m.type === 'sent')
      g.contact = m.conversation_contact;
  }
  return [...groups.values()]
    .map(g => ({ ...g, messages: g.messages.sort((a, b) => (a.timestamp || 0) - (b.timestamp || 0)) }))
    .sort((a, b) => b.last - a.last);
});

const selected = computed(() => conversations.value.find(c => c.key === selectedKey.value) || null);

const storageText = computed(() => {
  if (!storage.value)
    return '—';
  const parts = [];
  for (const name of ['SM', 'ME', 'MT']) {
    const slot = storage.value.slots?.[name];
    if (slot) parts.push(`${name} ${slot.used}/${slot.total}`);
  }
  return parts.length ? parts.join(' · ') : (storage.value.configured || '—');
});

function fmtTime(ts) {
  if (!ts)
    return '';
  const d = new Date(ts * 1000);
  const now = new Date();
  const sameDay = d.toDateString() === now.toDateString();
  if (sameDay)
    return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
  return `${d.getMonth() + 1}-${String(d.getDate()).padStart(2, '0')} ${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
}

function preview(text) {
  const s = String(text || '').replace(/\s+/g, ' ').trim();
  return s.length > 42 ? `${s.slice(0, 42)}…` : s;
}

function selectConversation(conv) {
  selectedKey.value = conv.key;
  const unread = conv.messages.filter(m => m.type === 'received' && !m.is_read).map(m => m.id);
  if (!unread.length)
    return;
  props.host.smsMarkRead?.(props.modem.id, unread)
    .then(() => {
      for (const m of messages.value) {
        if (unread.includes(m.id))
          m.is_read = true;
      }
    })
    .catch(() => {});
}

async function loadSMS(syncFirst = false) {
  if (!props.modem?.id || !props.host?.smsList)
    return;
  loading.value = true;
  error.value = null;
  syncing.value = syncFirst;
  try {
    if (syncFirst) {
      await props.host.smsSync(props.modem.id);
      syncing.value = false;
    }
    const data = await props.host.smsList(props.modem.id, 500, 0);
    messages.value = Array.isArray(data?.messages) ? data.messages : [];
    mode.value = data?.mode || '';
    if (!selectedKey.value && conversations.value.length)
      selectedKey.value = conversations.value[0].key;
    props.host.smsStorage?.(props.modem.id).then(v => { storage.value = v; }).catch(() => {});
    props.host.smsConfig?.(props.modem.id).then(v => { smsConfig.value = v; }).catch(() => {});
  } catch (e) {
    error.value = e.message || String(e);
  } finally {
    loading.value = false;
    syncing.value = false;
  }
}

watch(() => props.modem?.id, () => loadSMS(false), { immediate: true });

function askDeleteMessage(m) {
  deleteDialog.ids = [m.id];
  deleteDialog.label = '删除这条短信？删除后无法恢复。';
  deleteDialog.open = true;
}

function askDeleteConversation() {
  if (!selected.value)
    return;
  deleteDialog.ids = selected.value.messages.map(m => m.id);
  deleteDialog.label = `删除与 ${selected.value.contact || '该号码'} 的全部 ${deleteDialog.ids.length} 条短信？`;
  deleteDialog.open = true;
}

async function deleteMessages() {
  deleteDialog.busy = true;
  try {
    await props.host.smsDelete(props.modem.id, deleteDialog.ids);
    props.host.notify?.('短信已删除', 'info');
    deleteDialog.open = false;
    await loadSMS(false);
  } catch (e) {
    props.host.notify?.(e.message || String(e), 'error');
  } finally {
    deleteDialog.busy = false;
  }
}

function startCompose() {
  compose.recipient = selected.value?.contact || '';
  compose.content = '';
  composing.value = true;
}

function askSend() {
  if (!compose.recipient.trim()) {
    props.host.notify?.('请填写收件号码', 'warning');
    return;
  }
  if (!compose.content.trim()) {
    props.host.notify?.('短信内容不能为空', 'warning');
    return;
  }
  dialog.open = true;
}

async function send() {
  dialog.busy = true;
  busy.value = true;
  try {
    await props.host.smsSend(props.modem.id, compose.recipient.trim(), compose.content, selected.value?.contact || '');
    props.host.notify?.('短信已发送', 'info');
    dialog.open = false;
    composing.value = false;
    await loadSMS(false);
  } catch (e) {
    props.host.notify?.(e.message || String(e), 'error');
  } finally {
    dialog.busy = false;
    busy.value = false;
  }
}
</script>

<template>
  <div class="qzm-stack">
    <div v-if="error" class="qzm-banner qzm-banner-err">
      <svg class="qzm-icon" viewBox="0 0 24 24"><path d="M12 4 21 20H3z"/><path d="M12 9v5M12 17.5v.5"/></svg>
      <span><strong>短信读取失败。</strong> {{ error }}</span>
      <span class="qzm-spacer"></span>
      <button class="qzm-btn qzm-btn-ghost" type="button" @click="loadSMS(false)">重试</button>
    </div>

    <div class="qzm-card">
      <div class="qzm-card-head">
        <div>
          <div class="qzm-card-title">短信</div>
          <div class="qzm-card-sub">
            {{ mode ? `存储模式 ${mode}` : '会话与收发' }}
            <span v-if="smsConfig?.poll_interval"> · 轮询 {{ smsConfig.poll_interval }}s</span>
          </div>
        </div>
        <div class="qzm-card-actions">
          <span class="qzm-chip qzm-mono">{{ storageText }}</span>
          <button class="qzm-btn qzm-btn-ghost" type="button" :disabled="loading || syncing" @click="loadSMS(true)">{{ syncing ? '同步中…' : '同步' }}</button>
          <button class="qzm-btn qzm-btn-primary" type="button" :disabled="loading" @click="startCompose">写信</button>
        </div>
      </div>
    </div>

    <div v-if="loading && !messages.length" class="qzm-card" style="padding: 16px">
      <div class="qzm-skeleton qzm-sk-title"></div>
      <div class="qzm-skeleton qzm-sk-card"></div>
    </div>

    <div v-else-if="!conversations.length" class="qzm-empty">
      <div class="qzm-empty-icon" aria-hidden="true">
        <svg class="qzm-icon" viewBox="0 0 24 24" style="width: 20px; height: 20px"><path d="M4 5.5h16v11H9l-5 3.5z"/><path d="M8 9.5h8M8 13h5"/></svg>
      </div>
      <h3>暂无短信</h3>
      <p>收到短信或发送第一条消息后会在这里显示。若刚插卡，可点「同步」从 SIM 拉取。</p>
    </div>

    <div v-else class="qzm-sms-layout" :class="{ 'qzm-sms-thread-open': selectedKey }">
      <div class="qzm-card qzm-sms-list">
        <div class="qzm-sms-list-head">
          <span>会话</span>
          <span class="qzm-tiny">{{ conversations.length }} 个</span>
        </div>
        <button
          v-for="conv in conversations"
          :key="conv.key"
          class="qzm-sms-conv"
          :class="{ 'qzm-sms-conv-active': conv.key === selectedKey }"
          type="button"
          @click="selectConversation(conv)"
        >
          <span class="qzm-sms-avatar">{{ (conv.contact || '?').replace(/\D/g, '').slice(0, 2) || '?' }}</span>
          <span class="qzm-sms-conv-main">
            <span class="qzm-sms-conv-top">
              <strong>{{ conv.contact || '未知号码' }}</strong>
              <span class="qzm-tiny">{{ fmtTime(conv.last) }}</span>
            </span>
            <span class="qzm-sms-conv-preview">{{ preview(conv.messages[conv.messages.length - 1]?.content) }}</span>
          </span>
          <span v-if="conv.unread" class="qzm-sms-unread">{{ conv.unread }}</span>
        </button>
      </div>

      <div class="qzm-card qzm-sms-thread">
        <div class="qzm-sms-thread-head">
          <button class="qzm-btn qzm-btn-ghost qzm-sms-back" type="button" @click="selectedKey = ''">返回</button>
          <div>
            <div class="qzm-card-title">{{ selected?.contact || '选择会话' }}</div>
            <div class="qzm-card-sub">{{ selected ? `${selected.messages.length} 条消息` : '从左侧选择会话' }}</div>
          </div>
          <span class="qzm-spacer"></span>
          <button class="qzm-btn qzm-btn-ghost" type="button" :disabled="!selected" @click="askDeleteConversation">删除会话</button>
          <button class="qzm-btn qzm-btn-ghost" type="button" @click="startCompose">回复</button>
        </div>
        <div v-if="selected" class="qzm-msg-list">
          <div v-for="m in selected.messages" :key="m.id" class="qzm-msg" :class="m.type === 'sent' ? 'qzm-msg-sent' : 'qzm-msg-recv'">
            <div class="qzm-msg-bubble">
              <div class="qzm-msg-content">{{ m.content }}</div>
              <div class="qzm-msg-meta">
                <span>{{ fmtTime(m.timestamp) }}</span>
                <span v-if="m.type === 'sent' && m.success === false" class="qzm-msg-fail">发送失败</span>
                <button class="qzm-msg-del" type="button" @click="askDeleteMessage(m)">删除</button>
              </div>
            </div>
          </div>
        </div>
        <div v-else class="qzm-empty" style="border: 0; padding: 32px 16px">
          <p>选择左侧会话查看短信内容。</p>
        </div>
        <div class="qzm-sms-compose">
          <button class="qzm-btn qzm-btn-primary" type="button" @click="startCompose">写短信</button>
          <span class="qzm-tiny">发送前会二次确认；长短信可能按多条计费。</span>
        </div>
      </div>
    </div>

    <div v-if="composing && !dialog.open" class="qzm-modal" role="dialog" aria-modal="true" aria-label="写短信" @click.self="!busy && (composing = false)">
      <div class="qzm-modal-card qzm-compose-card">
        <h3>写短信</h3>
        <div class="qzm-field" style="margin-top: 12px">
          <label for="qzm-sms-to">收件号码</label>
          <input id="qzm-sms-to" v-model="compose.recipient" class="qzm-input" inputmode="tel" autocomplete="off" placeholder="+8613800138000 或本地号码" />
        </div>
        <div class="qzm-field" style="margin-top: 12px">
          <label for="qzm-sms-body">内容</label>
          <textarea id="qzm-sms-body" v-model="compose.content" class="qzm-input" style="min-height: 120px" placeholder="短信内容"></textarea>
          <span class="qzm-help">{{ [...compose.content].length }} 字符</span>
        </div>
        <div class="qzm-modal-actions">
          <button class="qzm-btn qzm-btn-ghost" type="button" :disabled="busy" @click="composing = false">取消</button>
          <button class="qzm-btn qzm-btn-primary" type="button" :disabled="busy" @click="askSend">发送</button>
        </div>
      </div>
    </div>

    <ConfirmDialog
      :open="deleteDialog.open"
      title="删除短信"
      :message="deleteDialog.label"
      :details="['删除仅影响本地短信数据库/存储，不影响运营商侧记录。']"
      confirm-text="删除"
      danger
      :busy="deleteDialog.busy"
      @confirm="deleteMessages"
      @cancel="deleteDialog.open = false"
    />

    <ConfirmDialog
      :open="dialog.open"
      title="确认发送短信"
      :message="`收件人：${compose.recipient}`"
      :details="[preview(compose.content), '短信发送后无法撤回；可能产生运营商费用。']"
      confirm-text="发送"
      :busy="dialog.busy"
      @confirm="send"
      @cancel="dialog.open = false"
    />
  </div>
</template>
