<!-- ============================================================
     中心节点管理抽屉（AppDrawer 侧滑面板）
     - 子标签分区：概览与探测 / 使用端与成员凭证同步
     - 使用 ActionMenu & StatusBadge，消除超宽表单嵌套与脉冲标签错位 bug
     ============================================================ -->
<script setup>
import { ref, watch } from 'vue'
import AppDrawer from '../ui/AppDrawer.vue'
import ActionMenu from '../ui/ActionMenu.vue'
import AsyncProgress from '../ui/AsyncProgress.vue'
import StatusBadge from '../ui/StatusBadge.vue'
import StateSkeleton from '../ui/StateSkeleton.vue'
import AppIcon from '../AppIcon.vue'
import { agoFromTs } from '../../api/auth'
import { fmtBytes } from '../../utils/format'

const props = defineProps({
  open: { type: Boolean, default: false },
  hubId: { type: Number, default: 0 },
  data: { type: Object, default: null },
  loading: { type: Boolean, default: false },
  error: { type: String, default: '' },
  probing: { type: Boolean, default: false },
  probe: { type: Object, default: null },
  runningTask: { type: Boolean, default: false },
  provisioning: { type: Boolean, default: false },
  reissuing: { type: Boolean, default: false },
  syncingId: { type: Number, default: 0 },
  takeoverTargets: { type: Array, default: () => [] },
  servers: { type: Array, default: () => [] },
})

const emit = defineEmits([
  'close',
  'reload',
  'probe',
  'open-switch',
  'open-takeover',
  'provision',
  'add-device',
  'download-zip',
  'open-conf',
  'download-peer-conf',
  'reissue',
  'rename',
  'sync-hubs',
  'delete-peer',
])

const tab = ref('info') // info | creds | servers
const renamingId = ref(0)
const renameText = ref('')

watch(
  () => props.hubId,
  () => {
    tab.value = 'info'
    renamingId.value = 0
  },
)

function serverById(id) {
  return (props.servers || []).find((x) => x.id === id) || null
}

function statusMeta(s) {
  switch (s) {
    case 'online': return { label: '在线', tone: 'success', pulse: true }
    case 'offline': return { label: '离线', tone: 'warn', pulse: false }
    case 'joining': return { label: '接入中', tone: 'info', pulse: true }
    case 'error': return { label: '异常', tone: 'danger', pulse: false }
    default: return { label: s || '待接入', tone: 'muted', pulse: false }
  }
}

function startRename(p) {
  renamingId.value = p.id
  renameText.value = p.name
}

function submitRename(p) {
  const next = (renameText.value || '').trim()
  if (!next || next === p.name) {
    renamingId.value = 0
    return
  }
  renamingId.value = 0
  emit('rename', { peer: p, name: next })
}

function credMenuItems(p) {
  return [
    {
      label: p.can_export ? '凭证 / 二维码' : '重新签发生成二维码',
      icon: 'key',
      disabled: !p.can_export && props.reissuing,
      action: () => (p.can_export ? emit('open-conf', { peer: p, hubId: props.hubId }) : emit('reissue', p)),
    },
    { label: '重命名', icon: 'edit', action: () => startRename(p) },
    {
      label: props.syncingId === p.id ? '下发中…' : '同步到所有中心',
      icon: 'refresh',
      disabled: props.syncingId === p.id,
      action: () => emit('sync-hubs', p),
    },
    { divider: true },
    { label: '移出网络', icon: 'trash', danger: true, action: () => emit('delete-peer', p) },
  ]
}
</script>

<template>
  <AppDrawer
    :open="open"
    width="680px"
    :title="`中心节点 · ${data?.hub?.name || ''}`"
    :subtitle="data?.hub ? `${data.hub.is_active ? 'A · 现役中心' : 'B · 备援中心'} · UDP ${data.hub.listen_port}` : ''"
    @close="$emit('close')"
  >
    <StateSkeleton v-if="loading" :rows="4" />
    <div v-else-if="!data" class="bt-alert bt-alert--error" role="alert">
      <AppIcon name="warn" aria-hidden="true" />{{ error || '加载失败' }}
    </div>

    <template v-else>
      <div class="ws-tabs" style="margin-bottom: 16px" role="tablist">
        <button
          type="button"
          class="ws-tab"
          :class="{ 'is-active': tab === 'info' }"
          @click="tab = 'info'"
        >
          概览与实测
        </button>
        <button
          type="button"
          class="ws-tab"
          :class="{ 'is-active': tab === 'creds' }"
          @click="tab = 'creds'"
        >
          使用端凭证 ({{ (data.creds || []).length }})
        </button>
        <button
          type="button"
          class="ws-tab"
          :class="{ 'is-active': tab === 'servers' }"
          @click="tab = 'servers'"
        >
          服务器成员 ({{ (data.servers || []).length }})
        </button>
      </div>

      <!-- 概览与就绪度 -->
      <div v-if="tab === 'info'" class="bt-form-stack">
        <div class="hub-kv-grid">
          <div class="bt-def"><dt>端点</dt><dd class="mono">{{ data.hub.endpoint || '未知' }}</dd></div>
          <div class="bt-def"><dt>监听端口</dt><dd class="mono">UDP {{ data.hub.listen_port }}</dd></div>
          <div class="bt-def"><dt>公钥指纹</dt><dd class="mono" :title="data.hub.public_key">{{ data.hub.key_fp || '—' }}</dd></div>
          <div class="bt-def">
            <dt>本月计费出向</dt>
            <dd class="tnum">
              {{ fmtBytes(data.hub.month_billed) }}
              <span v-if="data.hub.quota_gb" style="color:var(--bt-text-3)">/ {{ data.hub.quota_gb }} GB</span>
            </dd>
          </div>
          <div class="bt-def"><dt>最近巡检</dt><dd class="tnum">{{ data.hub.checked_at ? agoFromTs(data.hub.checked_at) : '未巡检' }}</dd></div>
          <div class="bt-def"><dt>私钥托管</dt><dd>{{ data.hub.can_render ? '已托管（可重渲染）' : '只读导入' }}</dd></div>
        </div>

        <div v-if="data.hub.quota_gb" class="mesh-quota">
          <div
            class="mesh-quota__bar"
            :class="{
              'is-warn': data.hub.month_billed / (data.hub.quota_gb * 1e9) > 0.8,
              'is-full': data.hub.month_billed / (data.hub.quota_gb * 1e9) >= 1,
            }"
            :style="{ width: Math.min(100, (data.hub.month_billed / (data.hub.quota_gb * 1e9)) * 100) + '%' }"
          />
        </div>

        <AsyncProgress
          v-if="probing"
          :active="probing"
          title="正在实测中心节点 UDP 端口与握手可达性"
          stage="等待远端服务器回应实时握手状态…"
        />

        <div class="hub-btn-row">
          <button class="bt-btn bt-btn--primary bt-btn--sm" type="button" :disabled="probing || loading" @click="$emit('probe')">
            <AppIcon name="pulse" :class="{ 'is-spin': probing }" />
            {{ probing ? '握手中…' : '实测 UDP 端口可达' }}
          </button>
          <button class="bt-btn bt-btn--ghost bt-btn--sm" type="button" :disabled="probing || loading" @click="$emit('reload')">
            <AppIcon name="refresh" />刷新
          </button>
          <button
            v-if="data.hub.is_active"
            class="bt-btn bt-btn--default bt-btn--sm"
            type="button"
            :disabled="runningTask || !takeoverTargets.length"
            @click="$emit('open-takeover')"
          >
            <AppIcon name="transfer" />新机接管身份
          </button>
          <button
            v-else
            class="bt-btn bt-btn--default bt-btn--sm"
            type="button"
            :disabled="runningTask"
            @click="$emit('open-switch', data.hub)"
          >
            <AppIcon name="transfer" />切换为现役
          </button>
        </div>

        <div v-if="probe" class="bt-alert" :class="probe.ok ? 'bt-alert--success' : 'bt-alert--error'" role="status">
          <AppIcon :name="probe.ok ? 'check' : 'warn'" />
          <span v-if="probe.mode === 'handshake'">
            <template v-if="probe.ok">
              UDP {{ data.hub.listen_port }} 可达：面板侧握手成功（{{ probe.rtt_ms }}ms，探针 {{ probe.peer }}）
            </template>
            <template v-else>{{ probe.hint || '握手无回应' }}</template>
          </span>
          <span v-else>
            {{ probe.hint || `粗判：${probe.reach}` }}
            <span class="bt-text-muted">（{{ probe.reason || '无托管私钥' }}）</span>
          </span>
        </div>

        <div v-if="(data.hubs_readiness || []).length > 1" style="margin-top: 8px">
          <h4 style="margin: 0 0 8px; font-size: 13px">主备中心就绪度</h4>
          <div class="bt-step-list">
            <div v-for="r in data.hubs_readiness" :key="r.server_id" class="bt-step-item" style="justify-content: space-between; align-items: center">
              <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap">
                <StatusBadge :tone="r.is_active ? 'success' : 'info'" :label="r.is_active ? 'A·现役' : 'B·备援'" :dot="false" />
                <strong>{{ r.name }}</strong>
                <span class="mono" style="font-size:12px;color:var(--bt-text-3)">{{ r.endpoint || '端点未知' }}</span>
                <StatusBadge :tone="r.ready ? 'success' : 'warn'" :label="r.ready ? '已就绪' : r.missing" :dot="false" />
              </div>
              <button
                class="bt-btn bt-btn--ghost bt-btn--sm"
                type="button"
                :disabled="runningTask || provisioning || !serverById(r.server_id)?.ssh_ready"
                @click="$emit('provision', serverById(r.server_id) || { id: r.server_id, name: r.name })"
              >
                <AppIcon name="shield" />{{ r.ready ? '重推配置' : '一键配置' }}
              </button>
            </div>
          </div>
          <p class="bt-modal__desc" style="margin-top: 8px; font-size: 12px">
            主备同时就绪后可导出一键打包的 A/B 双份凭证。确保云安全组放行对应 UDP 端口。
          </p>
        </div>
      </div>

      <!-- 使用端凭证 -->
      <div v-else-if="tab === 'creds'">
        <div class="hub-btn-row" style="margin-bottom: 12px; justify-content: space-between">
          <span class="bt-text-muted" style="font-size: 12px">手机 / 电脑扫码即用，支持切换 A/B 中心节点</span>
          <div class="hub-btn-row">
            <button class="bt-btn bt-btn--ghost bt-btn--sm" type="button" @click="$emit('download-zip')">
              <AppIcon name="download" />打包下载 (zip)
            </button>
            <button class="bt-btn bt-btn--primary bt-btn--sm" type="button" :disabled="runningTask" @click="$emit('add-device')">
              <AppIcon name="plus" />新增设备
            </button>
          </div>
        </div>

        <div class="bt-table-wrap">
          <table class="bt-table tnum">
            <thead>
              <tr>
                <th>名称</th>
                <th>WG IP</th>
                <th>状态</th>
                <th>最近握手</th>
                <th class="num">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="p in data.creds || []" :key="'c-' + p.id">
                <td>
                  <template v-if="renamingId === p.id">
                    <input v-model="renameText" class="bt-input" style="max-width: 140px" @keydown.enter="submitRename(p)" />
                  </template>
                  <template v-else>
                    <strong>{{ p.name }}</strong>
                    <span v-if="!p.can_export" class="bt-tag" style="margin-left:4px" title="导入成员无法导出私钥">导入</span>
                  </template>
                </td>
                <td class="mono">{{ p.wg_ip }}</td>
                <td>
                  <StatusBadge :tone="statusMeta(p.status).tone" :label="statusMeta(p.status).label" :pulse="statusMeta(p.status).pulse" />
                </td>
                <td>{{ p.last_handshake ? agoFromTs(p.last_handshake) : '从未' }}</td>
                <td class="num">
                  <template v-if="renamingId === p.id">
                    <button class="bt-btn bt-btn--primary bt-btn--sm" type="button" @click="submitRename(p)">保存</button>
                    <button class="bt-btn bt-btn--ghost bt-btn--sm" type="button" @click="renamingId = 0">取消</button>
                  </template>
                  <ActionMenu v-else :items="credMenuItems(p)" />
                </td>
              </tr>
              <tr v-if="!(data.creds || []).length">
                <td colspan="5" class="bt-text-muted" style="text-align:center; padding: 24px">暂无终端设备凭证</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <!-- 服务器成员 -->
      <div v-else-if="tab === 'servers'">
        <div class="bt-table-wrap">
          <table class="bt-table tnum">
            <thead>
              <tr>
                <th>节点</th>
                <th>WG IP</th>
                <th>状态</th>
                <th>流量 (↓ / ↑)</th>
                <th class="num">配置</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="p in data.servers || []" :key="'s-' + p.id">
                <td><strong>{{ p.name }}</strong></td>
                <td class="mono">{{ p.wg_ip }}</td>
                <td>
                  <StatusBadge :tone="statusMeta(p.status).tone" :label="statusMeta(p.status).label" :pulse="statusMeta(p.status).pulse" />
                </td>
                <td>{{ fmtBytes(p.rx_bytes) }} / {{ fmtBytes(p.tx_bytes) }}</td>
                <td class="num">
                  <button
                    v-if="p.can_export"
                    class="bt-btn bt-btn--ghost bt-btn--sm"
                    type="button"
                    @click="$emit('download-peer-conf', { peer: p, hubId })"
                  >
                    <AppIcon name="download" />.conf
                  </button>
                  <span v-else class="bt-text-muted">—</span>
                </td>
              </tr>
              <tr v-if="!(data.servers || []).length">
                <td colspan="5" class="bt-text-muted" style="text-align:center; padding: 24px">暂无服务器成员</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </template>
  </AppDrawer>
</template>

<style scoped>
.hub-kv-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px 16px;
  padding: 12px 14px;
  border-radius: var(--bt-radius-md);
  background: var(--bt-bg-subtle);
}
.hub-btn-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.mesh-quota {
  height: 6px;
  border-radius: var(--bt-radius-pill);
  background: var(--bt-border);
  overflow: hidden;
}
.mesh-quota__bar {
  height: 100%;
  border-radius: var(--bt-radius-pill);
  background: var(--bt-brand-gradient);
}
.mesh-quota__bar.is-warn { background: var(--bt-warning-500); }
.mesh-quota__bar.is-full { background: var(--bt-danger-500); }
@media (max-width: 600px) {
  .hub-kv-grid { grid-template-columns: 1fr; }
}
</style>
