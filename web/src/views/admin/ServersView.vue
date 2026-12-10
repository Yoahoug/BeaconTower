<!-- ============================================================
     节点管理（v2.0）：工具条 + 玻璃行列表（画像/功耗能力/最近采集）
     + 展开详情。编辑器与删除确认带 spring 弹窗转场。
     ============================================================ -->
<script setup>
import { ref, computed, onMounted } from 'vue'
import AppIcon from '../../components/AppIcon.vue'
import AppModal from '../../components/ui/AppModal.vue'
import AsyncProgress from '../../components/ui/AsyncProgress.vue'
import StateEmpty from '../../components/ui/StateEmpty.vue'
import StateError from '../../components/ui/StateError.vue'
import StateSkeleton from '../../components/ui/StateSkeleton.vue'
import ServerEditorModal from './ServerEditorModal.vue'
import ConfirmDialog from '../../components/ui/ConfirmDialog.vue'
import { adminClient } from '../../api/admin'
import { agoFromTs, fmtTs } from '../../api/auth'
import { useAdminStore } from '../../stores/admin'
import { useUiStore } from '../../stores/ui'
import { fmtWatts, fmtSizeShort } from '../../utils/format'

const admin = useAdminStore()
const ui = useUiStore()

const showEditor = ref(false)
const editing = ref(null)
const confirmDelete = ref(null)
const deleting = ref(false)
const expandedId = ref(0)
const relocatingId = ref(0)
// 密钥失联修复（v2.7）：密钥登录节点采集失败时，重输一次性密码重建面板代管密钥
const repairTarget = ref(null)
const repairPassword = ref('')
const repairing = ref(false)
const repairError = ref('')

// 可修复 = 密钥登录且有 SSH 凭据，且满足其一：
// ① 最近采集失败（远端节点，密钥可能失联）；② ssh_ready=false（本机节点或
// 引导期事故遗留的「key 认证 + 私钥缺失」——采集不走 SSH 不会有采集错误，按凭据形态判定）
function repairable(s) {
  if (s.ssh?.auth_type !== 'key') return false
  return !!s.power?.last_error || !s.ssh?.ssh_ready
}

function openRepair(s) {
  repairTarget.value = s
  repairPassword.value = ''
  repairError.value = ''
}

async function doRepair() {
  if (!repairTarget.value || !repairPassword.value) return
  repairing.value = true
  repairError.value = ''
  try {
    await ui.withTask(`重建密钥 · ${repairTarget.value.name}`, () =>
      adminClient.rotateServerKey(repairTarget.value.id, repairPassword.value),
    )
    ui.notify('密钥已重建并验证通过，节点将恢复采集', { tone: 'success' })
    repairTarget.value = null
    await admin.loadServers()
  } catch (e) {
    repairError.value = e?.message || '修复失败，请确认密码正确'
  } finally {
    repairing.value = false
  }
}

const sorted = computed(() =>
  [...admin.servers].sort((a, b) => (a.sort_order ?? 0) - (b.sort_order ?? 0)),
)

function powerBadge(s) {
  if (!s.profile) return { cls: 'bt-tag--outline', text: '未试连' }
  const p = s.power
  if (!p?.rapl) return { cls: 'bt-tag--outline', text: '不支持功耗监测' }
  const src =
    p.base_load_source === 'calibration' ? '电池校准' : p.base_load_source === 'manual' ? '人工设定' : '默认'
  return { cls: 'bt-tag--info', text: `基础功耗 ${fmtWatts(p.base_load_w)} · ${src}` }
}

function openCreate() {
  editing.value = null
  showEditor.value = true
}

function openEdit(s) {
  editing.value = s
  showEditor.value = true
}

function onSaved() {
  showEditor.value = false
  ui.notify('节点已保存')
  admin.loadServers()
}

async function remove() {
  if (!confirmDelete.value) return
  deleting.value = true
  try {
    await adminClient.deleteServer(confirmDelete.value.id)
    confirmDelete.value = null
    ui.notify('节点已删除')
    await admin.loadServers()
  } catch (e) {
    ui.notify(e?.message || '删除失败')
  } finally {
    deleting.value = false
  }
}

const togglingId = ref(0)
async function toggleEnabled(s) {
  if (togglingId.value === s.id) return
  togglingId.value = s.id
  try {
    await adminClient.updateServer(s.id, { enabled: !s.enabled })
    ui.notify(s.enabled ? '节点已暂停' : '节点已启用', { tone: 'success' })
    await admin.loadServers()
  } catch (e) {
    ui.notify(e?.message || '操作失败', { tone: 'error' })
  } finally {
    togglingId.value = 0
  }
}

async function move(s, dir) {
  const ids = sorted.value.map((x) => x.id)
  const i = ids.indexOf(s.id)
  const j = i + dir
  if (j < 0 || j >= ids.length) return
  ;[ids[i], ids[j]] = [ids[j], ids[i]]
  try {
    await adminClient.reorder(ids)
    await admin.loadServers()
  } catch (e) {
    ui.notify(e?.message || '排序失败')
  }
}

async function relocate(s) {
  if (relocatingId.value) return
  relocatingId.value = s.id
  try {
    const r = await ui.withTask(`重新定位 · ${s.name}`, () => adminClient.relocate(s.id))
    ui.notify(`已重新定位：${r?.region || s.region || '—'}`, { tone: 'success' })
    await admin.loadServers()
  } catch (e) {
    ui.notify(e?.message || '重新定位失败', { tone: 'error' })
  } finally {
    relocatingId.value = 0
  }
}

onMounted(() => {
  admin.loadServers()
})
</script>

<template>
  <div>
    <div class="page-head">
      <div>
        <h1>节点管理</h1>
        <p class="page-head__desc">SSH 凭据与采集节点</p>
      </div>
    </div>

    <div class="bt-toolbar">
      <div class="bt-toolbar__info">
        共 {{ admin.servers.length }} 个节点 · 连接测试成功后自动获取系统信息、地区归属及功耗支持情况（IP 地址仅管理员可见）
      </div>
      <div class="bt-toolbar__actions">
        <button class="bt-btn bt-btn--primary" type="button" @click="openCreate">
          <AppIcon name="plus" aria-hidden="true" />添加节点
        </button>
      </div>
    </div>

    <StateSkeleton v-if="admin.serversLoading" :rows="4" />
    <StateError v-else-if="admin.serversError" :message="admin.serversError" @retry="admin.loadServers()" />
    <div v-else-if="!admin.servers.length" class="bt-card">
      <StateEmpty title="还没有节点" desc="点击右上角「添加节点」开始 —— 只需填 SSH 地址与账号，其余自动回读。">
        <button class="bt-btn bt-btn--primary bt-btn--sm" type="button" @click="openCreate">
          <AppIcon name="plus" aria-hidden="true" />添加节点
        </button>
      </StateEmpty>
    </div>

    <TransitionGroup v-else name="list" tag="div" class="server-rows">
      <section v-for="(s, idx) in sorted" :key="s.id" class="server-row" :class="{ 'is-disabled': !s.enabled }" :aria-label="`节点 ${s.name}`">
        <div class="server-row__main">
          <div class="server-row__move" aria-label="调整排序">
            <button type="button" title="上移" aria-label="上移" :disabled="idx === 0" @click="move(s, -1)">▲</button>
            <button type="button" title="下移" aria-label="下移" :disabled="idx === sorted.length - 1" @click="move(s, 1)">▼</button>
          </div>
          <span class="server-row__icon" aria-hidden="true"><AppIcon name="server" /></span>

          <div class="server-row__titles">
            <div class="server-row__name">
              {{ s.name }}
              <span v-if="s.is_self && !s.name.includes('本机')" class="bt-tag bt-tag--info">本机</span>
              <span v-if="s.is_self && s.ssh?.ssh_ready" class="bt-tag bt-tag--success">可入网</span>
              <span v-else-if="s.is_self" class="bt-tag bt-tag--warning">未录宿主 SSH</span>
              <span v-if="s.hidden" class="bt-tag">隐藏</span>
              <span v-if="!s.enabled" class="bt-tag bt-tag--warning">已暂停</span>
            </div>
            <div class="server-row__sub">
              <span class="mono">{{ s.is_self ? (s.ssh?.ssh_ready ? `本机直接采集 · 宿主 ${s.ssh.username}@${s.ssh.host}:${s.ssh.port}` : '本机直接采集 · 未配置宿主 SSH') : `${s.ssh.username}@${s.ssh.host}:${s.ssh.port}` }}</span>
              <span aria-hidden="true">·</span>
              <template v-if="!s.is_self || s.ssh?.ssh_ready">
                <span>{{ s.ssh.auth_type === 'key' ? '密钥登录' : '密码登录' }}</span>
                <span aria-hidden="true">·</span>
              </template>
              <span>{{ s.profile ? `${s.profile.os_name} ${s.profile.os_version} · ${s.profile.arch} · ${s.profile.cpu_cores}核` : '待获取系统信息' }}</span>
            </div>
          </div>

          <div class="server-row__power" :title="s.power?.last_error || ''">
            <AppIcon name="bolt" aria-hidden="true" />
            <span class="bt-tag" :class="powerBadge(s).cls">{{ powerBadge(s).text }}</span>
          </div>

          <div class="server-row__collect">
            <small>最近成功采集</small>
            <span :class="s.power?.last_error ? 'bt-text-danger' : 'bt-text-ok'" class="tnum" :title="s.power?.last_error || ''">
              {{ agoFromTs(s.last_success_at) }}
            </span>
            <small v-if="s.power?.last_error" class="bt-text-danger" style="max-width: 150px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap" :title="s.power.last_error">
              {{ s.power.last_error }}
            </small>
          </div>

          <div class="server-row__actions">
            <button class="bt-btn bt-btn--ghost bt-btn--sm" type="button" :aria-expanded="expandedId === s.id" @click="expandedId = expandedId === s.id ? 0 : s.id">
              {{ expandedId === s.id ? '收起' : '详情' }}
            </button>
            <button class="bt-btn bt-btn--ghost bt-btn--sm" type="button" @click="openEdit(s)">
              <AppIcon name="edit" aria-hidden="true" />{{ s.is_self && !s.ssh?.ssh_ready ? '录宿主 SSH' : '编辑' }}
            </button>
            <button v-if="!s.is_self" class="bt-btn bt-btn--ghost bt-btn--sm" type="button" :disabled="relocatingId === s.id" @click="relocate(s)">
              <AppIcon name="refresh" :class="{ 'is-spin': relocatingId === s.id }" aria-hidden="true" />{{ relocatingId === s.id ? '定位中…' : '重定位' }}
            </button>
            <button
              class="bt-btn bt-btn--ghost bt-btn--sm"
              type="button"
              :class="{ 'bt-text-danger': s.enabled }"
              :disabled="togglingId === s.id || relocatingId === s.id"
              @click="toggleEnabled(s)"
            >
              {{ togglingId === s.id ? '处理中…' : s.enabled ? '暂停' : '启用' }}
            </button>
            <button v-if="!s.is_self" class="bt-btn bt-btn--ghost bt-btn--sm bt-text-danger" type="button" :disabled="togglingId === s.id || relocatingId === s.id" @click="confirmDelete = s">
              <AppIcon name="trash" aria-hidden="true" />删除
            </button>
          </div>
        </div>

        <Transition name="page-sub">
          <div v-if="expandedId === s.id" class="server-row__detail">
            <dl class="bt-def-grid">
              <div class="bt-def"><dt>主机名（私有）</dt><dd class="mono">{{ s.profile?.hostname || '—' }}</dd></div>
              <div class="bt-def"><dt>公网 IP（私有）</dt><dd class="mono">{{ s.profile?.public_ip || '—' }}</dd></div>
              <div class="bt-def"><dt>地区来源</dt><dd>{{ s.region_source === 'auto' ? 'IP 自动定位' : '管理员指定' }} · {{ s.region || '未定位' }}</dd></div>
              <div class="bt-def"><dt>内核</dt><dd class="mono">{{ s.profile?.kernel || '—' }}</dd></div>
              <div class="bt-def"><dt>CPU</dt><dd>{{ s.profile?.cpu_model || '—' }}</dd></div>
              <div class="bt-def">
                <dt>内存 / 磁盘</dt>
                <dd>{{ s.profile ? `${fmtSizeShort(s.profile.mem_total / 1024 ** 3)} / ${fmtSizeShort(s.profile.disk_total / 1024 ** 3)}` : '—' }}</dd>
              </div>
              <div class="bt-def"><dt>服务器指纹</dt><dd class="mono">{{ s.ssh.host_key_fp || '首次连接时自动记录' }}</dd></div>
              <div class="bt-def"><dt>添加时间</dt><dd class="tnum">{{ fmtTs(s.created_at) }}</dd></div>
            </dl>
            <div v-if="s.power?.last_error" class="detail-error" role="alert">
              <AppIcon name="warn" aria-hidden="true" />最近采集失败：{{ s.power.last_error }}
              <button v-if="repairable(s)" class="bt-btn bt-btn--ghost bt-btn--sm" type="button" style="margin-left: 8px" @click="openRepair(s)">
                修复密钥
              </button>
            </div>
            <!-- 本机/引导事故：key 认证但私钥缺失（ssh_ready=false），采集无错误可挂，
                 独立于 last_error 展示修复入口 -->
            <div v-if="!s.power?.last_error && repairable(s)" class="detail-error" role="alert">
              <AppIcon name="warn" aria-hidden="true" />尚未配置登录密钥，组网与穿透托管将无法连接此节点
              <button class="bt-btn bt-btn--ghost bt-btn--sm" type="button" style="margin-left: 8px" @click="openRepair(s)">
                修复密钥
              </button>
            </div>
            <div v-if="s.note_private" class="detail-note">
              <span class="bt-text-muted" style="font-size: 12px">私有备注（访客不可见）</span>
              <p>{{ s.note_private }}</p>
            </div>
          </div>
        </Transition>
      </section>
    </TransitionGroup>

    <Transition name="modal">
      <ServerEditorModal v-if="showEditor" :server="editing" @close="showEditor = false" @saved="onSaved" />
    </Transition>

    <ConfirmDialog
      :open="!!confirmDelete"
      title="删除节点"
      :message="`确认删除「${confirmDelete?.name || ''}」？将同时清除其连接凭据与全部历史监测数据，此操作不可恢复。`"
      confirm-text="确认删除"
      :busy="deleting"
      danger
      @cancel="confirmDelete = null"
      @confirm="remove"
    />

    <AppModal
      :open="!!repairTarget"
      :title="`修复密钥 · ${repairTarget?.name || ''}`"
      :closable="!repairing"
      :dirty="!!repairPassword"
      @close="repairTarget = null"
    >
      <div class="bt-form-stack">
        <div class="bt-alert bt-alert--info" role="note">
          <AppIcon name="warn" aria-hidden="true" />
          节点以密钥登录但最近采集失败（可能是系统重装或 authorized_keys 被清理）。
          输入一次 SSH 密码，面板会重建密钥装到节点并验证，之后继续密钥登录——
          密码本身不会被存储。若密码也失效，请到机器上恢复访问后再试。
        </div>
        <label class="bt-field">
          <span class="bt-field__label">SSH 密码<i class="req">*</i></span>
          <input
            v-model="repairPassword"
            class="bt-input"
            type="password"
            autocomplete="new-password"
            placeholder="••••••••"
            :disabled="repairing"
            @keyup.enter="doRepair"
          />
        </label>
        <AsyncProgress
          v-if="repairing"
          :active="repairing"
          title="正在通过 SSH 重建并部署公钥"
          stage="校验新凭据与写入节点 ~/.ssh/authorized_keys 中…"
        />
        <div v-if="repairError" class="bt-alert bt-alert--error" role="alert">
          <AppIcon name="warn" aria-hidden="true" />{{ repairError }}
        </div>
      </div>
      <template #footer>
        <button class="bt-btn bt-btn--ghost" type="button" :disabled="repairing" @click="repairTarget = null">取消</button>
        <button class="bt-btn bt-btn--primary" type="button" :disabled="repairing || !repairPassword" @click="doRepair">
          <AppIcon v-if="repairing" name="refresh" class="is-spin" aria-hidden="true" />
          {{ repairing ? '重建中…' : '重建密钥' }}
        </button>
      </template>
    </AppModal>
  </div>
</template>
