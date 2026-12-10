<!-- ============================================================
     资产中转弹窗（GitHub 测速 · 本地缓存 · SSH 推送到 /usr/local/bin/）
     ============================================================ -->
<script setup>
import { computed, ref, watch } from 'vue'
import AppModal from '../ui/AppModal.vue'
import AsyncProgress from '../ui/AsyncProgress.vue'
import StatusBadge from '../ui/StatusBadge.vue'
import AppIcon from '../AppIcon.vue'
import { fmtBytes } from '../../utils/format'
import { clearDraft, loadDraft, saveDraft } from '../../composables/useDraft'

const DRAFT_KEY = 'mesh-asset-form'

const props = defineProps({
  open: { type: Boolean, default: false },
  assets: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
  serverPeers: { type: Array, default: () => [] },
  busy: { type: Boolean, default: false },
  error: { type: String, default: '' },
  probe: { type: Object, default: null },
})

const emit = defineEmits(['close', 'save', 'probe', 'fetch', 'push', 'delete'])

const targetServerId = ref(0)
const form = ref(null)
const restored = ref(false)

const formDirty = computed(() => {
  if (!form.value) return false
  return !!(form.value.name || form.value.version || form.value.sha256 || form.value.sources_text || form.value.note)
})

const canSubmitForm = computed(() => {
  if (!form.value || props.busy) return false
  return !!(form.value.name.trim() && form.value.sources_text.trim())
})

watch(
  () => [props.open, props.serverPeers],
  () => {
    if (props.open && !targetServerId.value && props.serverPeers.length) {
      targetServerId.value = props.serverPeers[0].server_id
    }
    if (props.open && !form.value) {
      const saved = loadDraft(DRAFT_KEY)?.data
      if (saved && (saved.name || saved.sources_text || saved.version)) {
        form.value = { name: '', version: '', sha256: '', sources_text: '', note: '', ...saved }
        restored.value = true
      }
    }
    if (!props.open) {
      form.value = null
      restored.value = false
    }
  },
  { immediate: true },
)

watch(
  form,
  (f) => {
    if (!f) return
    if (f.name || f.version || f.sha256 || f.sources_text || f.note) {
      saveDraft(DRAFT_KEY, f)
    }
  },
  { deep: true },
)

function openForm() {
  restored.value = false
  form.value = { name: '', version: '', sha256: '', sources_text: '', note: '' }
}

function cancelForm() {
  clearDraft(DRAFT_KEY)
  restored.value = false
  form.value = null
}

function submitForm() {
  if (!canSubmitForm.value) return
  const sources = (form.value.sources_text || '')
    .split('\n')
    .map((x) => x.trim())
    .filter(Boolean)
  clearDraft(DRAFT_KEY)
  emit('save', { ...form.value, sources })
  form.value = null
  restored.value = false
}

function shortUrl(u) {
  try {
    const x = new URL(u)
    return x.host.replace(/^www\./, '') + (x.pathname.length > 24 ? x.pathname.slice(0, 24) + '…' : x.pathname)
  } catch {
    return u.slice(0, 32)
  }
}

function probeTone(r) {
  if (!r.status) return { text: '不可用', tone: 'danger' }
  if (r.status === 200 || r.status === 206) return { text: `${r.latency_ms}ms`, tone: 'success' }
  return { text: `HTTP ${r.status}`, tone: 'warn' }
}
</script>

<template>
  <AppModal
    :open="open"
    size="lg"
    title="组件分发中心"
    subtitle="自动测速优选下载源 · 本地校验缓存 · 一键分发至服务器"
    :closable="!busy"
    :dirty="formDirty"
    :draft-saved="true"
    @close="$emit('close')"
  >
    <div class="bt-form-stack">
      <div v-if="error" class="bt-alert bt-alert--error" role="alert">
        <AppIcon name="warn" />{{ error }}
      </div>

      <AsyncProgress
        v-if="busy"
        :active="busy"
        title="正在下载或分发组件"
        stage="正在测速优选源站并完成安全传输，请稍候…"
      />

      <div style="display:flex;align-items:center;justify-content:space-between;gap:10px;flex-wrap:wrap">
        <div style="display:flex;align-items:center;gap:8px;flex:1;min-width:220px;max-width:100%">
          <span class="bt-field__label" style="margin:0;white-space:nowrap">推送目标节点</span>
          <select v-model="targetServerId" class="bt-select" style="flex:1;min-width:120px" :disabled="busy || !serverPeers.length">
            <option v-if="!serverPeers.length" :value="0">暂无已入网服务器</option>
            <option v-for="p in serverPeers" :key="p.server_id" :value="p.server_id">{{ p.name }}</option>
          </select>
        </div>
        <button class="bt-btn bt-btn--primary bt-btn--sm" type="button" :disabled="busy" @click="openForm">
          <AppIcon name="plus" />登记新资产
        </button>
      </div>

      <div v-if="form" class="bt-card" style="padding: 14px; background: var(--bt-bg-subtle)">
        <div class="bt-form-stack">
          <div v-if="restored" class="bt-draft-banner">
            <span>已恢复上次填写但未保存的资产登记草稿</span>
            <button type="button" class="bt-btn bt-btn--ghost bt-btn--sm" @click="openForm">清空重填</button>
          </div>
          <div class="bt-form-grid">
            <label class="bt-field">
              <span class="bt-field__label">组件名称 <span class="bt-text-danger">*</span></span>
              <input v-model="form.name" class="bt-input" placeholder="如 wireguard-go" :disabled="busy" />
            </label>
            <label class="bt-field">
              <span class="bt-field__label">版本号</span>
              <input v-model="form.version" class="bt-input" placeholder="如 0.0.20230223" :disabled="busy" />
            </label>
          </div>
          <label class="bt-field">
            <span class="bt-field__label">文件校验码（可选）</span>
            <input v-model="form.sha256" class="bt-input mono" :disabled="busy" />
          </label>
          <label class="bt-field">
            <span class="bt-field__label">下载源 URL（每行一个） <span class="bt-text-danger">*</span></span>
            <textarea
              v-model="form.sources_text"
              class="bt-textarea mono"
              rows="3"
              placeholder="https://github.com/owner/repo/releases/download/..."
              :disabled="busy"
            />
          </label>
          <div style="display:flex;justify-content:flex-end;gap:8px;flex-wrap:wrap">
            <button class="bt-btn bt-btn--ghost bt-btn--sm" type="button" :disabled="busy" @click="cancelForm">取消</button>
            <button class="bt-btn bt-btn--primary bt-btn--sm" type="button" :disabled="!canSubmitForm" @click="submitForm">保存资产</button>
          </div>
        </div>
      </div>

      <div v-for="as in assets" :key="as.id" class="bt-card" style="padding: 12px 14px">
        <div style="display:flex;align-items:center;justify-content:space-between;gap:10px;flex-wrap:wrap">
          <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;min-width:0">
            <strong>{{ as.name }}</strong>
            <span class="mono" style="font-size:12px;color:var(--bt-text-3)">{{ as.version }}</span>
            <StatusBadge
              :tone="as.cached ? 'success' : 'warn'"
              :label="as.cached ? `已缓存 ${fmtBytes(as.size)}` : '未缓存'"
              :dot="false"
            />
          </div>
          <div style="display:flex;gap:6px;flex-wrap:wrap">
            <button class="bt-btn bt-btn--ghost bt-btn--sm" type="button" :disabled="busy" @click="$emit('probe', as.id)">测速</button>
            <button class="bt-btn bt-btn--ghost bt-btn--sm" type="button" :disabled="busy" @click="$emit('fetch', as.id)">
              {{ as.cached ? '重下缓存' : '下载缓存' }}
            </button>
            <button
              class="bt-btn bt-btn--default bt-btn--sm"
              type="button"
              :disabled="busy || !as.cached || !targetServerId"
              @click="$emit('push', { id: as.id, serverId: targetServerId })"
            >
              推送节点
            </button>
            <button class="bt-btn bt-btn--ghost bt-btn--sm bt-text-danger" type="button" :disabled="busy" @click="$emit('delete', as.id)">
              <AppIcon name="trash" />
            </button>
          </div>
        </div>

        <div v-if="probe && probe.id === as.id" style="display:flex;gap:6px;flex-wrap:wrap;margin-top:8px">
          <StatusBadge
            v-for="(r, idx) in (probe.results || []).slice(0, 6)"
            :key="idx"
            :tone="probeTone(r).tone"
            :label="`${shortUrl(r.url)} · ${probeTone(r).text}`"
            :dot="false"
          />
        </div>
      </div>

      <div v-if="loading && !assets.length" class="bt-text-muted" style="text-align:center;padding:16px">正在加载组件列表…</div>
      <div v-else-if="!assets.length && !form" class="bt-text-muted" style="text-align:center;padding:20px">
        暂无预缓存组件，点上方「登记新资产」添加工具下载源。
      </div>
    </div>
  </AppModal>
</template>
