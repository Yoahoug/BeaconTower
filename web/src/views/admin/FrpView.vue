<!-- ============================================================
     内网穿透工作台（Sky Glass v3.0 · 模块化重构）
     - 平台筛选页签 + 简洁平台指标卡 + 4 大清晰分区工作台（隧道/托管/节点域名/趋势）
     - 隧道搜索与在线筛选 + 悬浮弹出 ActionMenu（绝不在表格滚动容器内裁切）
     - 全弹窗动效化 & 统一分级 Toast 提醒
     ============================================================ -->
<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useAdminStore } from '../../stores/admin'
import { useUiStore } from '../../stores/ui'
import { clearDraft, loadDraft, saveDraft, snapshotJson } from '../../composables/useDraft'
import AppIcon from '../../components/AppIcon.vue'
import ActionMenu from '../../components/ui/ActionMenu.vue'
import ConfirmDialog from '../../components/ui/ConfirmDialog.vue'
import StatusBadge from '../../components/ui/StatusBadge.vue'
import StateEmpty from '../../components/ui/StateEmpty.vue'
import StateError from '../../components/ui/StateError.vue'
import StateSkeleton from '../../components/ui/StateSkeleton.vue'
import TrendChart from '../../components/charts/TrendChart.vue'
import FrpModals from '../../components/frp/FrpModals.vue'
import { fmtBytes } from '../../utils/format'
import { agoFromTs } from '../../api/auth'

const admin = useAdminStore()
const ui = useUiStore()

const DEVICE_POLL_MS = 3000
const kindLabel = { natfrp: 'Sakura', chmlfrp: 'ChmlFrp', cloudflared: 'Cloudflare' }
const protoLabel = { tcp: 'TCP', udp: 'UDP', http: 'HTTP', https: 'HTTPS' }
const subTTLs = ['1分钟', '2分钟', '5分钟', '10分钟', '15分钟', '30分钟', '1小时', '2小时', '5小时', '12小时', '1天']

const activeTab = ref('all') // all | natfrp | chmlfrp | cloudflared
const wsSection = ref('tunnels') // tunnels | deploy | nodes | flow
const tunnelQuery = ref('')
const tunnelFilter = ref('all') // all | online | offline
const idleExpanded = ref(false)

const TABS = [
  { key: 'all', label: '全部平台' },
  { key: 'natfrp', label: 'Sakura' },
  { key: 'chmlfrp', label: 'ChmlFrp' },
  { key: 'cloudflared', label: 'Cloudflare' },
]

const platforms = computed(() => admin.frpOverview?.platforms || [])
const detailsById = computed(() => admin.frpDetails || {})
const allNodes = computed(() => platforms.value.flatMap((p) => detailsById.value[p.id]?.nodes || []))
const allTunnels = computed(() => admin.frpOverview?.tunnels || [])

const tabPlatforms = computed(() =>
  activeTab.value === 'all' ? platforms.value : platforms.value.filter((p) => p.kind === activeTab.value),
)
const tabTunnels = computed(() =>
  activeTab.value === 'all' ? allTunnels.value : allTunnels.value.filter((t) => t.platform_kind === activeTab.value),
)
const filteredTunnels = computed(() => {
  const q = tunnelQuery.value.trim().toLowerCase()
  return tabTunnels.value.filter((t) => {
    if (tunnelFilter.value === 'online' && !t.online) return false
    if (tunnelFilter.value === 'offline' && t.online) return false
    if (!q) return true
    return `${t.name} ${t.remote} ${t.node_name} ${t.extra} ${t.local_ip}:${t.local_port}`.toLowerCase().includes(q)
  })
})

function nodePlatform(nodeId) {
  return platforms.value.find((p) => detailsById.value[p.id]?.nodes?.some((n) => n.id === nodeId)) || null
}

const tabNodes = computed(() => {
  if (activeTab.value === 'all') return allNodes.value
  const pid = platforms.value.find((p) => p.kind === activeTab.value)?.id
  return allNodes.value.filter((n) => nodePlatform(n.id)?.id === pid)
})
const inUseNodes = computed(() => tabNodes.value.filter((n) => n.in_use))
const idleNodes = computed(() => tabNodes.value.filter((n) => !n.in_use))

const chmlPlatform = computed(() => platforms.value.find((p) => p.kind === 'chmlfrp') || null)

function isCfReadonly(t) {
  return t.platform_kind === 'cloudflared' && (t.lock_edit || t.lock_delete)
}
function isCfContainerRow(t) {
  return t.platform_kind === 'cloudflared' && !t.remote && !t.local_ip && !t.local_port
}
function tunnelLocalText(t) {
  if (isCfContainerRow(t)) return ''
  return `${t.local_ip || '127.0.0.1'}:${t.local_port}`
}

function statusMeta(p) {
  if (p.status === 'ok') return { tone: 'success', text: '正常', pulse: true }
  if (p.status === 'unbound') return { tone: 'danger', text: '需重新授权', pulse: false }
  if (p.status === 'error') return { tone: 'warn', text: '同步异常', pulse: false }
  return { tone: 'info', text: '待同步', pulse: false }
}

function tunnelStatusMeta(t) {
  if (t.online) return { tone: 'success', text: '在线', pulse: true }
  if (t.status === 'banned') return { tone: 'danger', text: '封禁', pulse: false }
  if (t.status && t.status !== 'normal' && t.status !== 'unknown') return { tone: 'warn', text: t.status, pulse: false }
  return { tone: 'muted', text: '离线', pulse: false }
}

function kindIcon(kind) {
  if (kind === 'chmlfrp') return 'globe'
  if (kind === 'cloudflared') return 'shield'
  return 'tunnel'
}

// ---------- 数据加载与同步 ----------
const syncingId = ref(0)
let idleTimer = 0
let pollTimer = 0

async function loadDetails() {
  await Promise.all(platforms.value.map((p) => admin.loadFrpDetail(p.id)))
}

async function refresh() {
  await ui.withTask('同步全网穿透平台状态', async (step) => {
    step('正在拉取平台汇总数据…')
    await admin.frpRefreshLive()
    step('正在加载节点、域名与托管容器状态…')
    await loadDetails()
    await loadAllSubdomains()
    await loadDeployments()
  })
}

async function idleReload() {
  if (admin.frpSaving || document.hidden) return
  await admin.loadFrp()
  await loadDeployments()
}

async function syncOne(p) {
  syncingId.value = p.id
  try {
    await ui.withTask(`同步 ${p.name}`, async () => {
      await admin.frpSync(p.id, true)
    }, '远端节点与隧道状态拉取中…')
    ui.notify(`${p.name} 同步完成`, { tone: 'success' })
  } catch (e) {
    ui.notify(e?.message || '同步失败', { tone: 'error' })
  } finally {
    syncingId.value = 0
  }
}

// ---------- 弹窗状态 ----------
const bindModal = ref(null)
const cfHelpModal = ref(false)
const deviceModal = ref(null)
const tunnelModal = ref(null)
const migrateModal = ref(null)
const lockModal = ref(null)
const subModal = ref(null)
const deployModal = ref(null)
const deployLogs = ref(null)
const confirmState = ref(null)

function closeModal() {
  if (pollTimer) {
    window.clearInterval(pollTimer)
    pollTimer = 0
  }
  bindModal.value = null
  deviceModal.value = null
  tunnelModal.value = null
  migrateModal.value = null
  lockModal.value = null
  subModal.value = null
  deployModal.value = null
  deployLogs.value = null
}

function openBind(kind = 'natfrp') {
  bindModal.value = {
    kind,
    name: kind === 'cloudflared' ? 'Cloudflare' : 'Sakura',
    token: '',
    busy: false,
    error: '',
  }
}

async function submitBind() {
  const m = bindModal.value
  if (!m) return
  if (!m.token.trim()) {
    m.error = m.kind === 'cloudflared' ? '请填写 API Token' : '请填写访问密钥'
    return
  }
  m.busy = true
  m.error = ''
  try {
    if (m.kind === 'cloudflared') {
      await admin.frpBindCloudflared({ name: m.name.trim() || 'Cloudflare', token: m.token.trim() })
      ui.notify('Cloudflare 绑定成功', { tone: 'success' })
    } else {
      await admin.frpBindNatfrp({ name: m.name.trim() || 'Sakura', token: m.token.trim() })
      ui.notify('Sakura 绑定成功', { tone: 'success' })
    }
    closeModal()
    await refresh()
  } catch (e) {
    m.error = e?.message || '绑定失败'
  } finally {
    if (bindModal.value) bindModal.value.busy = false
  }
}

async function openDevice(reuseId = 0) {
  deviceModal.value = { reuseId, status: 'starting', userCode: '', verifyUrl: '', error: '', secondsLeft: 0 }
  try {
    const r = await admin.deviceStart(reuseId)
    deviceModal.value.status = 'pending'
    deviceModal.value.userCode = r.user_code
    deviceModal.value.verifyUrl = r.verify_url
    deviceModal.value.secondsLeft = r.expires_in
    if (pollTimer) window.clearInterval(pollTimer)
    pollTimer = window.setInterval(async () => {
      const dm = deviceModal.value
      if (!dm) return
      if (dm.secondsLeft > 0) dm.secondsLeft -= DEVICE_POLL_MS / 1000
      try {
        const res = await admin.devicePoll(r.session_id)
        if (res.status === 'ok') {
          closeModal()
          await refresh()
          ui.notify(`ChmlFrp 授权成功${res.username ? `（${res.username}）` : ''}`, { tone: 'success' })
          return
        }
        if (res.status !== 'pending') {
          window.clearInterval(pollTimer)
          pollTimer = 0
          dm.status = res.status
          dm.error = res.error || '授权失败，请重新发起'
        }
      } catch (e) {
        window.clearInterval(pollTimer)
        pollTimer = 0
        dm.status = 'error'
        dm.error = e?.message || '获取授权状态失败，请重试'
      }
    }, DEVICE_POLL_MS)
  } catch (e) {
    if (deviceModal.value) {
      deviceModal.value.status = 'error'
      deviceModal.value.error = e?.message || '发起授权失败'
    }
  }
}

// ---------- 隧道 CRUD（草稿自动暂存 + 脏检查） ----------
function tunnelDraftKey(mode, id) {
  return mode === 'edit' ? `frp-tunnel-edit-${id}` : 'frp-tunnel-create'
}

function tunnelFormSnap(m) {
  return snapshotJson({
    platformId: m.platformId,
    name: m.name,
    proto: m.proto,
    nodeId: m.nodeId,
    localIp: m.localIp,
    localPort: m.localPort,
    remotePort: m.remotePort,
    domain: m.domain,
    note: m.note,
    extra: m.extra,
  })
}

function buildTunnelBase(mode, opts = {}) {
  const defaultPid = opts.platformId ?? ((activeTab.value !== 'all' ? tabPlatforms.value[0]?.id : platforms.value[0]?.id) || 0)
  return {
    mode,
    id: opts.id || 0,
    platformId: defaultPid,
    nodes: detailsById.value[defaultPid]?.nodes || (mode === 'create' ? allNodes.value : []),
    name: opts.name || '',
    proto: opts.proto || 'tcp',
    nodeId: opts.nodeId || '',
    localIp: opts.localIp || '127.0.0.1',
    localPort: opts.localPort || '',
    remotePort: opts.remotePort || '',
    domain: opts.domain || '',
    note: opts.note || '',
    extra: opts.extra || '',
    busy: false,
    error: '',
    dirty: false,
    restoredDraft: false,
    _orig: '',
  }
}

function openTunnelCreate() {
  const base = buildTunnelBase('create')
  base._orig = tunnelFormSnap(base)
  const saved = loadDraft(tunnelDraftKey('create', 0))?.data
  if (saved) {
    Object.assign(base, saved)
    base.nodes = detailsById.value[base.platformId]?.nodes || allNodes.value
    base.restoredDraft = true
    base.dirty = tunnelFormSnap(base) !== base._orig
  }
  tunnelModal.value = base
}

function onCreatePlatformChange() {
  const m = tunnelModal.value
  if (!m || m.mode !== 'create') return
  m.nodeId = ''
  m.nodes = detailsById.value[m.platformId]?.nodes || []
}

function openTunnelEdit(t) {
  const base = buildTunnelBase('edit', {
    id: t.id,
    platformId: t.platform_id,
    name: t.name,
    proto: t.proto,
    localIp: t.local_ip,
    localPort: String(t.local_port || ''),
    remotePort: /^\d+$/.test(t.remote) ? t.remote : '',
    domain: /^\d+$/.test(t.remote) ? '' : t.remote,
    note: t.extra || '',
  })
  base._orig = tunnelFormSnap(base)
  const saved = loadDraft(tunnelDraftKey('edit', t.id))?.data
  if (saved) {
    Object.assign(base, saved)
    base.restoredDraft = true
    base.dirty = tunnelFormSnap(base) !== base._orig
  }
  tunnelModal.value = base
}

function discardTunnelDraft() {
  const m = tunnelModal.value
  if (!m) return
  clearDraft(tunnelDraftKey(m.mode, m.id))
  if (m.mode === 'create') {
    const fresh = buildTunnelBase('create')
    fresh._orig = tunnelFormSnap(fresh)
    tunnelModal.value = fresh
  } else {
    const t = allTunnels.value.find((x) => x.id === m.id)
    if (t) openTunnelEdit(t)
  }
}

watch(
  tunnelModal,
  (m) => {
    if (!m || m.busy) return
    const cur = tunnelFormSnap(m)
    m.dirty = cur !== m._orig
    const key = tunnelDraftKey(m.mode, m.id)
    if (m.dirty) {
      saveDraft(key, {
        platformId: m.platformId,
        name: m.name,
        proto: m.proto,
        nodeId: m.nodeId,
        localIp: m.localIp,
        localPort: m.localPort,
        remotePort: m.remotePort,
        domain: m.domain,
        note: m.note,
        extra: m.extra,
      })
    }
  },
  { deep: true },
)

async function submitTunnel() {
  const m = tunnelModal.value
  const kind = platforms.value.find((p) => p.id === m.platformId)?.kind || ''
  const isCf = kind === 'cloudflared'
  const payload = {
    name: m.name.trim(),
    proto: m.proto,
    node_id: m.nodeId,
    local_ip: m.localIp.trim(),
    local_port: Number(m.localPort) || 0,
    remote_port: Number(m.remotePort) || 0,
    domain: m.domain.trim(),
    note: m.note.trim(),
    extra: m.extra.trim(),
  }
  if (!payload.name) { m.error = '请填写名称/域名'; return }
  if (!payload.local_port) { m.error = '请填写本地端口'; return }
  if (!isCf && (m.proto === 'http' || m.proto === 'https') && !payload.domain) {
    m.error = 'HTTP(S) 隧道须填写绑定域名'
    return
  }
  if (isCf && !payload.name.includes('.')) {
    m.error = 'Cloudflare 须填写完整域名'
    return
  }
  if (m.mode === 'create' && !isCf && !payload.node_id) {
    m.error = '请选择节点'
    return
  }
  m.busy = true
  m.error = ''
  try {
    await ui.withTask(m.mode === 'create' ? '创建穿透隧道' : '更新隧道配置', async () => {
      if (m.mode === 'create') {
        await admin.frpTunnelCreate(m.platformId, payload)
      } else {
        await admin.frpTunnelUpdate(m.id, payload, m.platformId)
      }
    })
    clearDraft(tunnelDraftKey(m.mode, m.id))
    ui.notify(m.mode === 'create' ? '隧道已创建' : '隧道已更新', { tone: 'success' })
    closeModal()
  } catch (e) {
    m.error = e?.message || '提交失败'
  } finally {
    if (tunnelModal.value) tunnelModal.value.busy = false
  }
}

function openMigrate(t) {
  migrateModal.value = {
    id: t.id,
    platformId: t.platform_id,
    name: t.name,
    nodes: detailsById.value[t.platform_id]?.nodes || [],
    nodeId: '',
    origNodeId: '',
    busy: false,
    error: '',
  }
}

async function submitMigrate() {
  const m = migrateModal.value
  if (!m.nodeId) { m.error = '请选择目标节点'; return }
  m.busy = true
  m.error = ''
  try {
    await ui.withTask(`迁移隧道 ${m.name}`, () => admin.frpTunnelMigrate(m.id, m.nodeId, m.platformId))
    closeModal()
    ui.notify('迁移已提交', { tone: 'success' })
  } catch (e) {
    m.error = e?.message || '迁移失败'
  } finally {
    if (migrateModal.value) migrateModal.value.busy = false
  }
}

function openLock(t) {
  lockModal.value = {
    id: t.id,
    platformId: t.platform_id,
    name: t.name,
    edit: t.lock_edit,
    del: t.lock_delete,
    migrate: t.lock_migrate,
    orig: `${t.lock_edit}:${t.lock_delete}:${t.lock_migrate}`,
    dirty: false,
    busy: false,
    error: '',
  }
}

watch(
  lockModal,
  (m) => {
    if (!m) return
    m.dirty = `${m.edit}:${m.del}:${m.migrate}` !== m.orig
  },
  { deep: true },
)

async function submitLock() {
  const m = lockModal.value
  m.busy = true
  m.error = ''
  try {
    await admin.frpTunnelLock(m.id, { edit: m.edit, delete: m.del, migrate: m.migrate }, m.platformId)
    closeModal()
    ui.notify('锁定设置已更新', { tone: 'success' })
  } catch (e) {
    m.error = e?.message || '操作失败'
  } finally {
    if (lockModal.value) lockModal.value.busy = false
  }
}

async function offlineTunnel(t) {
  try {
    await admin.frpTunnelOffline(t.id, t.platform_id)
    ui.notify('已发送下线指令', { tone: 'success' })
  } catch (e) {
    ui.notify(e?.message || '操作失败', { tone: 'error' })
  }
}

async function authTunnel(t) {
  try {
    const r = await admin.frpTunnelAuth(t.id, '', t.platform_id)
    ui.notify(`已授权当前访问：${r.ip || '来源 IP'}`, { tone: 'success' })
  } catch (e) {
    ui.notify(e?.message || '操作失败', { tone: 'error' })
  }
}

const downloadingId = ref(0)
async function downloadConfig(t) {
  downloadingId.value = t.id
  try {
    const resp = await fetch(`/api/v1/admin/frp/tunnels/${t.id}/config`, { credentials: 'same-origin' })
    if (!resp.ok) throw new Error(`HTTP ${resp.status}`)
    const blob = await resp.blob()
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `${t.platform_kind}-${t.name}.conf`
    a.click()
    URL.revokeObjectURL(url)
    ui.notify('配置已导出', { tone: 'success' })
  } catch (e) {
    ui.notify(e?.message || '下载失败', { tone: 'error' })
  } finally {
    downloadingId.value = 0
  }
}

// ---------- 客户端托管 ----------
const deployments = ref([])
const deployLoading = ref(false)
const deployOpsId = ref(0)
const deployServers = ref([])

const deployByTunnel = computed(() => {
  const m = {}
  for (const d of deployments.value) {
    for (const id of d.tunnel_ids || []) m[id] = d
  }
  return m
})

const deployTakenIds = computed(() => {
  const m = deployModal.value
  if (!m) return []
  return deployments.value.filter((d) => d.platform_id === m.platformId && d.id !== m.editId).map((d) => d.server_id)
})

function deployStatusMeta(d) {
  if (d.dirty) return { tone: 'warn', text: '待同步', pulse: false }
  if (d.status === 'running') return { tone: 'success', text: '运行中', pulse: true }
  if (d.status === 'stopped') return { tone: 'info', text: '已停止', pulse: false }
  if (d.status === 'missing') return { tone: 'warn', text: '容器丢失', pulse: false }
  if (d.status === 'error') return { tone: 'danger', text: '异常', pulse: false }
  return { tone: 'muted', text: '待部署', pulse: false }
}

async function loadDeployments(refreshLive = false) {
  deployLoading.value = true
  try {
    deployments.value = (await admin.frpDeployments(refreshLive)).deployments || []
  } catch (e) {
    ui.notify(e?.message || '托管列表加载失败', { tone: 'error' })
  } finally {
    deployLoading.value = false
  }
}

const DEPLOY_DRAFT_KEY = 'frp-deploy-create'

function deployFormSnap(m) {
  return snapshotJson({
    platformId: m.platformId,
    serverId: m.serverId,
    tunnelIds: [...(m.tunnelIds || [])].sort(),
    installDocker: !!m.installDocker,
  })
}

async function openDeploy(t = null) {
  const platformId = t?.platform_id || platforms.value[0]?.id || 0
  const base = {
    editId: 0,
    platformId,
    serverId: '',
    tunnelIds: t ? [t.id] : [],
    installDocker: false,
    docker: null,
    probing: false,
    busy: false,
    elapsed: 0,
    error: '',
    dirty: false,
    restoredDraft: false,
    _orig: '',
  }
  base._orig = deployFormSnap(base)
  if (!t) {
    const saved = loadDraft(DEPLOY_DRAFT_KEY)?.data
    if (saved) {
      Object.assign(base, saved)
      base.restoredDraft = true
      base.dirty = deployFormSnap(base) !== base._orig
    }
  }
  deployModal.value = base
  if (!deployServers.value.length) {
    await admin.loadServers()
    deployServers.value = admin.servers || []
  }
}

function openDeployEdit(d) {
  const base = {
    editId: d.id,
    platformId: d.platform_id,
    serverId: String(d.server_id),
    tunnelIds: [...d.tunnel_ids],
    installDocker: false,
    docker: { present: true, version: d.docker_ver, daemon_ok: true },
    probing: false,
    busy: false,
    elapsed: 0,
    error: '',
    dirty: false,
    restoredDraft: false,
    _orig: '',
  }
  base._orig = deployFormSnap(base)
  deployModal.value = base
}

function discardDeployDraft() {
  clearDraft(DEPLOY_DRAFT_KEY)
  openDeploy(null)
}

watch(
  deployModal,
  (m) => {
    if (!m || m.busy || m.probing) return
    const cur = deployFormSnap(m)
    m.dirty = cur !== m._orig
    if (!m.editId && m.dirty) {
      saveDraft(DEPLOY_DRAFT_KEY, {
        platformId: m.platformId,
        serverId: m.serverId,
        tunnelIds: m.tunnelIds,
        installDocker: m.installDocker,
      })
    }
  },
  { deep: true },
)

function onDeployPlatformChange() {
  if (!deployModal.value) return
  deployModal.value.tunnelIds = []
  deployModal.value.docker = null
}

async function probeDocker() {
  const m = deployModal.value
  if (!m?.serverId) return
  m.probing = true
  m.error = ''
  try {
    m.docker = await ui.withTask('检测目标机 Docker 环境', async () => {
      return (await admin.frpServerDocker(Number(m.serverId), false)).docker
    })
  } catch (e) {
    m.docker = { present: false, err: e?.message || '检测失败' }
  } finally {
    m.probing = false
  }
}

async function submitDeploy() {
  const m = deployModal.value
  if (!m?.serverId) { m.error = '请选择节点'; return }
  if (!m.tunnelIds.length) { m.error = '请至少勾选一条隧道'; return }
  m.busy = true
  m.error = ''
  const t0 = Date.now()
  const tick = window.setInterval(() => {
    if (deployModal.value) deployModal.value.elapsed = Math.round((Date.now() - t0) / 1000)
  }, 1000)
  try {
    await ui.withTask(m.editId ? '同步客户端托管配置' : 'SSH 部署客户端容器', () =>
      admin.frpDeployCreate({
        platform_id: m.platformId,
        server_id: Number(m.serverId),
        tunnel_ids: m.tunnelIds,
        install_docker: m.installDocker,
      }),
    )
    if (!m.editId) clearDraft(DEPLOY_DRAFT_KEY)
    ui.notify(m.editId ? '已同步客户端承载隧道' : '客户端已在目标节点部署运行', { tone: 'success' })
    closeModal()
    await loadDeployments(true)
  } catch (e) {
    m.error = e?.message || '部署失败'
  } finally {
    window.clearInterval(tick)
    if (deployModal.value) deployModal.value.busy = false
  }
}

async function runDeployOp(d, fn, okText) {
  deployOpsId.value = d.id
  try {
    await ui.withTask(`操作容器 ${d.container || d.server_name}`, fn)
    if (okText) ui.notify(okText, { tone: 'success' })
  } catch (e) {
    ui.notify(e?.message || '操作失败', { tone: 'error' })
  } finally {
    deployOpsId.value = 0
  }
}

function deploySync(d) {
  return runDeployOp(d, async () => {
    const r = await admin.frpDeploySync(d.id)
    await loadDeployments(true)
    ui.notify(r?.log_tail ? '配置已同步（可查看运行日志确认状态）' : '配置已同步', { tone: 'success' })
  })
}

function deployAction(d, action) {
  const text = { restart: '容器已重启', stop: '容器已停止', start: '容器已启动' }[action] || '操作已完成'
  return runDeployOp(d, async () => {
    await admin.frpDeployAction(d.id, action)
    await loadDeployments(true)
  }, text)
}

async function openDeployLogs(d) {
  deployLogs.value = { id: d.id, title: `${d.container} · ${d.server_name}`, loading: true, text: '', error: '' }
  try {
    const r = await admin.frpDeployLogs(d.id, 200)
    if (deployLogs.value) deployLogs.value.text = r?.logs || ''
  } catch (e) {
    if (deployLogs.value) deployLogs.value.error = e?.message || '日志读取失败'
  } finally {
    if (deployLogs.value) deployLogs.value.loading = false
  }
}

// ---------- ChmlFrp 二级域名 & 趋势 ----------
const subs = ref({ loading: false, list: [], domains: [], error: '' })
const trend = ref({ loading: false })
const trendSeries = ref([])
const trendLabels = ref([])
const TREND_COLORS = { natfrp: '#0ea5e9', chmlfrp: '#8b5cf6' }

async function loadAllSubdomains() {
  if (!chmlPlatform.value) {
    subs.value = { loading: false, list: [], domains: [], error: '' }
    return
  }
  subs.value.loading = true
  try {
    const [a, b] = await Promise.all([admin.subdomains(chmlPlatform.value.id), admin.availableDomains(chmlPlatform.value.id)])
    subs.value = { loading: false, list: a.subdomains || [], domains: b.domains || [], error: '' }
  } catch (e) {
    subs.value = { ...subs.value, loading: false, error: e?.message || '域名信息加载失败' }
  }
}

function openSubCreate() {
  const base = {
    platformId: chmlPlatform.value?.id || 0,
    mode: 'create',
    domain: subs.value.domains[0]?.domain || '',
    record: '',
    type: 'A',
    target: '',
    ttl: '10分钟',
    remarks: '',
    busy: false,
    error: '',
    dirty: false,
    _orig: '',
  }
  base._orig = snapshotJson({ domain: base.domain, record: base.record, type: base.type, target: base.target, ttl: base.ttl, remarks: base.remarks })
  subModal.value = base
}

function openSubEdit(sd) {
  const base = { platformId: chmlPlatform.value?.id || 0, mode: 'edit', ...sd, busy: false, error: '', dirty: false, _orig: '' }
  base._orig = snapshotJson({ domain: base.domain, record: base.record, type: base.type, target: base.target, ttl: base.ttl, remarks: base.remarks })
  subModal.value = base
}

watch(
  subModal,
  (m) => {
    if (!m || m.busy) return
    m.dirty = snapshotJson({ domain: m.domain, record: m.record, type: m.type, target: m.target, ttl: m.ttl, remarks: m.remarks }) !== m._orig
  },
  { deep: true },
)

async function submitSub() {
  const m = subModal.value
  if (!m.domain || !m.record.trim() || !m.target.trim()) {
    m.error = '主域名、主机记录、目标地址均为必填'
    return
  }
  m.busy = true
  m.error = ''
  const payload = {
    domain: m.domain,
    record: m.record.trim(),
    type: m.type,
    target: m.target.trim(),
    ttl: m.ttl,
    remarks: m.remarks || '',
  }
  try {
    if (m.mode === 'create') await admin.createSubdomain(m.platformId, payload)
    else await admin.updateSubdomain(m.platformId, payload)
    closeModal()
    await loadAllSubdomains()
    ui.notify(m.mode === 'create' ? '域名解析已创建' : '域名解析已更新', { tone: 'success' })
  } catch (e) {
    m.error = e?.message || '提交失败'
  } finally {
    if (subModal.value) subModal.value.busy = false
  }
}

async function loadTrend() {
  if (!platforms.value.length) return
  trend.value.loading = true
  try {
    const results = await Promise.all(
      platforms.value.map(async (p) => {
        try {
          const r = await admin.frpFlow(p.id, 'day')
          return { p, points: r.points || [] }
        } catch {
          return { p, points: [] }
        }
      }),
    )
    const withData = results.filter((r) => r.points.length)
    const base = withData.reduce((best, r) => (r.points.length > best.length ? r.points : best), [])
    trendLabels.value = base.map((x) => x.label)
    trendSeries.value = withData.map((r) => ({
      name: r.p.name,
      color: TREND_COLORS[r.p.kind] || '#0ea5e9',
      data: trendLabels.value.map((l) => Number(r.points.find((x) => x.label === l)?.used) || 0),
      fill: true,
    }))
  } finally {
    trend.value.loading = false
  }
}

// ---------- 删除/解绑/释放确认 ----------
function askDeleteTunnel(t) {
  confirmState.value = {
    title: '删除隧道',
    message: `确认从 ${kindLabel[t.platform_kind] || t.platform_kind} 平台永久删除隧道「${t.name}」？`,
    confirmText: '确认删除',
    danger: true,
    busy: false,
    run: async () => {
      await admin.frpTunnelDelete(t.id, t.platform_id)
      ui.notify('隧道已删除', { tone: 'success' })
    },
  }
}

function askDeletePlatform(p) {
  confirmState.value = {
    title: '解绑平台',
    message: `确认解绑「${p.name}」？将清除面板本地镜像记录（不会删除平台侧已有隧道）。`,
    confirmText: '解绑',
    danger: true,
    busy: false,
    run: async () => {
      await admin.frpDeletePlatform(p.id)
      ui.notify('已解绑平台', { tone: 'success' })
    },
  }
}

function askDeleteSubdomain(sd) {
  confirmState.value = {
    title: '删除解析记录',
    message: `确认删除 ${sd.record}.${sd.domain}？`,
    confirmText: '删除',
    danger: true,
    busy: false,
    run: async () => {
      await admin.deleteSubdomain(chmlPlatform.value.id, sd.domain, sd.record)
      await loadAllSubdomains()
      ui.notify('解析已删除', { tone: 'success' })
    },
  }
}

function askDeleteDeploy(d) {
  confirmState.value = {
    title: '移除托管客户端',
    message: `确认移除节点「${d.server_name}」上的 ${d.container} 容器与配置？`,
    confirmText: '移除托管',
    danger: true,
    busy: false,
    run: async () => {
      await admin.frpDeployDelete(d.id)
      await loadDeployments()
      ui.notify('已移除托管', { tone: 'success' })
    },
  }
}

function askReleaseTunnel(t) {
  const d = deployByTunnel.value[t.id]
  if (!d) return
  confirmState.value = {
    title: '释放隧道占用',
    message: `将停止「${d.server_name}」上运行的容器，使隧道「${t.name}」可由其他机器或客户端接管。`,
    confirmText: '停止占用',
    danger: false,
    busy: false,
    run: async () => {
      await admin.frpDeployAction(d.id, 'stop')
      await loadDeployments(true)
      ui.notify('已释放占用', { tone: 'success' })
    },
  }
}

async function runConfirm() {
  const c = confirmState.value
  if (!c) return
  c.busy = true
  try {
    await c.run()
    confirmState.value = null
  } catch (e) {
    ui.notify(e?.message || '操作失败', { tone: 'error' })
    c.busy = false
  }
}

// ---------- ActionMenu 构建 ----------
function tunnelMenuItems(t) {
  const items = [
    { label: '编辑配置', icon: 'edit', disabled: isCfReadonly(t), action: () => openTunnelEdit(t) },
    {
      label: downloadingId.value === t.id ? '导出中…' : '下载客户端配置',
      icon: 'download',
      disabled: downloadingId.value === t.id,
      action: () => downloadConfig(t),
    },
    { label: '部署 / 托管到节点', icon: 'terminal', disabled: isCfReadonly(t), action: () => openDeploy(t) },
  ]
  if (deployByTunnel.value[t.id]?.status === 'running') {
    items.push({ label: '停止占用（释放隧道）', icon: 'pause', action: () => askReleaseTunnel(t) })
  }
  if (t.platform_kind === 'natfrp') {
    items.push({ divider: true })
    items.push({ label: '锁定保护', icon: 'lock', action: () => openLock(t) })
    items.push({ label: '迁移节点', icon: 'transfer', action: () => openMigrate(t) })
    items.push({ label: 'IP 访问认证', icon: 'shield', action: () => authTunnel(t) })
  } else if (t.platform_kind === 'chmlfrp') {
    items.push({ divider: true })
    items.push({ label: '强制下线客户端', icon: 'pause', action: () => offlineTunnel(t) })
  }
  items.push({ divider: true })
  items.push({ label: '删除隧道', icon: 'trash', danger: true, disabled: isCfReadonly(t), action: () => askDeleteTunnel(t) })
  return items
}

function deployMenuItems(d) {
  const busy = deployOpsId.value === d.id
  return [
    { label: '查看实时日志', icon: 'terminal', action: () => openDeployLogs(d) },
    { label: '调整承载隧道', icon: 'edit', action: () => openDeployEdit(d) },
    { label: '重启容器', icon: 'refresh', disabled: busy, action: () => deployAction(d, 'restart') },
    d.status === 'running'
      ? { label: '停止容器', icon: 'pause', disabled: busy, action: () => deployAction(d, 'stop') }
      : { label: '启动容器', icon: 'play', disabled: busy, action: () => deployAction(d, 'start') },
    { divider: true },
    { label: '移除托管容器', icon: 'trash', danger: true, action: () => askDeleteDeploy(d) },
  ]
}

onMounted(async () => {
  await refresh()
  await loadTrend()
  idleTimer = window.setInterval(idleReload, 60000)
})

onBeforeUnmount(() => {
  closeModal()
  if (idleTimer) window.clearInterval(idleTimer)
})
</script>

<template>
  <div>
    <div class="page-head">
      <div>
        <h1>内网穿透</h1>
        <p class="page-head__desc">Sakura / ChmlFrp / Cloudflare 统一接入 · 一键 SSH 容器托管 · 平台实时指标</p>
      </div>
      <div class="page-head__actions">
        <button class="bt-btn bt-btn--ghost bt-btn--sm" type="button" :disabled="admin.frpSaving" @click="refresh">
          <AppIcon name="refresh" :class="{ 'is-spin': admin.frpSaving }" />{{ admin.frpSaving ? '同步中…' : '立即同步' }}
        </button>
        <button class="bt-btn bt-btn--default bt-btn--sm" type="button" @click="openDevice(0)">
          <AppIcon name="plus" />授权 ChmlFrp
        </button>
        <button class="bt-btn bt-btn--default bt-btn--sm" type="button" @click="openBind('cloudflared')">
          <AppIcon name="plus" />绑定 Cloudflare
        </button>
        <button class="bt-btn bt-btn--primary bt-btn--sm" type="button" @click="openBind('natfrp')">
          <AppIcon name="plus" />绑定 Sakura
        </button>
      </div>
    </div>

    <StateError v-if="admin.frpError" style="margin-bottom: 14px" :message="admin.frpError" @retry="refresh" />
    <StateSkeleton v-if="admin.frpLoading && !platforms.length" :rows="4" />

    <StateEmpty
      v-if="!admin.frpLoading && !platforms.length && !admin.frpError"
      title="尚未接入内网穿透平台"
      desc="绑定 Sakura 访问密钥、授权 ChmlFrp 账号或绑定 Cloudflare API Token 即可开始集中管理。"
      icon="tunnel"
    >
      <div style="display:flex;gap:10px;justify-content:center;margin-top:12px;flex-wrap:wrap">
        <button class="bt-btn bt-btn--primary bt-btn--sm" type="button" @click="openBind('natfrp')">绑定 Sakura</button>
        <button class="bt-btn bt-btn--default bt-btn--sm" type="button" @click="openDevice(0)">授权 ChmlFrp</button>
        <button class="bt-btn bt-btn--default bt-btn--sm" type="button" @click="openBind('cloudflared')">绑定 Cloudflare</button>
      </div>
    </StateEmpty>

    <template v-if="platforms.length">
      <!-- 顶部平台切换 + 工作区分区栏 -->
      <div style="display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:12px;margin-bottom:14px">
        <div class="ws-tabs" role="tablist">
          <button
            v-for="t in TABS"
            :key="t.key"
            type="button"
            class="ws-tab"
            :class="{ 'is-active': activeTab === t.key }"
            @click="activeTab = t.key"
          >
            {{ t.label }}
            <span class="tnum" style="opacity:0.7">
              ({{ t.key === 'all' ? allTunnels.length : allTunnels.filter((x) => x.platform_kind === t.key).length }})
            </span>
          </button>
        </div>

        <div class="ws-tabs" role="tablist">
          <button type="button" class="ws-tab" :class="{ 'is-active': wsSection === 'tunnels' }" @click="wsSection = 'tunnels'">
            隧道列表 ({{ tabTunnels.length }})
          </button>
          <button type="button" class="ws-tab" :class="{ 'is-active': wsSection === 'deploy' }" @click="wsSection = 'deploy'">
            客户端托管 ({{ deployments.length }})
          </button>
          <button type="button" class="ws-tab" :class="{ 'is-active': wsSection === 'nodes' }" @click="wsSection = 'nodes'">
            节点与域名
          </button>
          <button type="button" class="ws-tab" :class="{ 'is-active': wsSection === 'flow' }" @click="wsSection = 'flow'">
            7日用量趋势
          </button>
        </div>
      </div>

      <!-- 平台凭据卡片条 -->
      <div class="frp-plat-grid" style="margin-bottom: 16px">
        <article v-for="p in tabPlatforms" :key="p.id" class="frp-plat-card">
          <div style="display:flex;align-items:center;justify-content:space-between;gap:8px">
            <div style="display:flex;align-items:center;gap:8px">
              <AppIcon :name="kindIcon(p.kind)" style="color:var(--bt-brand-500)" />
              <strong>{{ p.name }}</strong>
              <span class="bt-tag bt-tag--outline">{{ kindLabel[p.kind] || p.kind }}</span>
            </div>
            <StatusBadge :tone="statusMeta(p).tone" :label="statusMeta(p).text" :pulse="statusMeta(p).pulse" />
          </div>

          <div class="tnum" style="display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:8px;padding:10px;border-radius:var(--bt-radius-md);background:var(--bt-bg-subtle);font-size:12px">
            <div>
              <div style="color:var(--bt-text-3);font-size:11px">在线隧道</div>
              <strong style="font-size:15px">{{ p.tunnel_online }} / {{ p.tunnel_total }}</strong>
            </div>
            <div>
              <div style="color:var(--bt-text-3);font-size:11px">配额</div>
              <strong style="font-size:15px">{{ p.tunnel_quota > 0 ? `${p.tunnel_used}/${p.tunnel_quota}` : p.tunnel_quota < 0 ? '不限' : p.tunnel_used }}</strong>
            </div>
            <div>
              <div style="color:var(--bt-text-3);font-size:11px">{{ p.kind === 'natfrp' ? '剩余流量' : p.kind === 'cloudflared' ? '连接器' : '累计上传' }}</div>
              <strong style="font-size:15px">
                {{ p.kind === 'natfrp' ? (p.traffic_remain ? fmtBytes(p.traffic_remain) : '—') : p.kind === 'cloudflared' ? (p.conns || '—') : fmtBytes(p.traffic_up) }}
              </strong>
            </div>
          </div>

          <div v-if="p.last_error" class="bt-alert bt-alert--error" style="padding:6px 10px;font-size:12px">
            {{ p.last_error }}
          </div>

          <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;margin-top:auto;font-size:12px;color:var(--bt-text-3)">
            <span class="tnum">{{ p.last_sync_at ? `同步于 ${agoFromTs(p.last_sync_at)}` : '尚未同步' }}</span>
            <div style="display:flex;gap:6px">
              <button class="bt-btn bt-btn--ghost bt-btn--sm" type="button" :disabled="syncingId === p.id" @click="syncOne(p)">
                {{ syncingId === p.id ? '同步中…' : '同步' }}
              </button>
              <button v-if="p.kind === 'chmlfrp'" class="bt-btn bt-btn--ghost bt-btn--sm" type="button" @click="openDevice(p.id)">重授权</button>
              <button v-else class="bt-btn bt-btn--ghost bt-btn--sm" type="button" @click="openBind(p.kind)">换密钥</button>
              <button class="bt-btn bt-btn--ghost bt-btn--sm bt-text-danger" type="button" @click="askDeletePlatform(p)">解绑</button>
            </div>
          </div>
        </article>
      </div>

      <!-- SECTION 1：隧道管理 -->
      <section v-if="wsSection === 'tunnels'" class="bt-card">
        <div class="bt-card__head">
          <div class="bt-card__title">隧道列表 ({{ filteredTunnels.length }})</div>
          <div style="display:flex;flex-wrap:wrap;align-items:center;gap:8px">
            <input v-model="tunnelQuery" type="search" class="bt-input" style="width:200px" placeholder="搜索名称 / 域名 / 节点" />
            <div class="bt-seg" role="group">
              <button type="button" class="bt-seg__item" :aria-pressed="tunnelFilter === 'all'" @click="tunnelFilter = 'all'">全部</button>
              <button type="button" class="bt-seg__item" :aria-pressed="tunnelFilter === 'online'" @click="tunnelFilter = 'online'">在线</button>
              <button type="button" class="bt-seg__item" :aria-pressed="tunnelFilter === 'offline'" @click="tunnelFilter = 'offline'">离线</button>
            </div>
            <button class="bt-btn bt-btn--primary bt-btn--sm" type="button" @click="openTunnelCreate">
              <AppIcon name="plus" />新建隧道
            </button>
          </div>
        </div>
        <div class="bt-card__body" style="padding:0">
          <StateEmpty v-if="!filteredTunnels.length" title="无符合条件的隧道" desc="点右上角「新建隧道」或切换过滤条件" />
          <div v-else class="bt-table-wrap" style="border:0;box-shadow:none">
            <table class="bt-table tnum">
              <thead>
                <tr>
                  <th>状态</th>
                  <th>隧道 / 域名</th>
                  <th v-if="activeTab === 'all'">平台</th>
                  <th>节点</th>
                  <th>本地地址</th>
                  <th>公网入口</th>
                  <th class="num">连接 / 流量</th>
                  <th class="num">操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="t in filteredTunnels" :key="t.id">
                  <td>
                    <StatusBadge :tone="tunnelStatusMeta(t).tone" :label="tunnelStatusMeta(t).text" :pulse="tunnelStatusMeta(t).pulse" />
                  </td>
                  <td>
                    <div style="display:flex;align-items:center;gap:6px;flex-wrap:wrap">
                      <span class="bt-tag bt-tag--outline">{{ protoLabel[t.proto] || t.proto }}</span>
                      <strong>{{ t.name }}</strong>
                      <StatusBadge v-if="deployByTunnel[t.id]" tone="info" :label="`托管·${deployByTunnel[t.id].server_name}`" :dot="false" />
                    </div>
                    <div v-if="t.extra" style="font-size:11px;color:var(--bt-text-3)">{{ t.extra }}</div>
                  </td>
                  <td v-if="activeTab === 'all'">{{ kindLabel[t.platform_kind] || t.platform_kind }}</td>
                  <td>{{ t.node_name || t.node_id || '—' }}</td>
                  <td class="mono">{{ tunnelLocalText(t) || '—' }}</td>
                  <td class="mono">{{ t.remote || '—' }}</td>
                  <td class="num">
                    <div>{{ (t.conns || t.local_conns || 0) > 0 ? `${t.conns || t.local_conns} 连接` : '—' }}</div>
                    <div style="font-size:11px;color:var(--bt-text-3)">
                      {{ ((t.today_up || 0) + (t.today_down || 0)) > 0 ? `今日 ${fmtBytes((t.today_up || 0) + (t.today_down || 0))}` : '' }}
                    </div>
                  </td>
                  <td class="num">
                    <ActionMenu :items="tunnelMenuItems(t)" />
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </section>

      <!-- SECTION 2：客户端托管容器 -->
      <section v-else-if="wsSection === 'deploy'" class="bt-card">
        <div class="bt-card__head">
          <div>
            <div class="bt-card__title">面板托管客户端容器 ({{ deployments.length }})</div>
            <div style="font-size:12px;color:var(--bt-text-3)">面板自动通过 SSH 在目标节点拉起 Docker frpc 容器并持续守护</div>
          </div>
          <div style="display:flex;gap:8px">
            <button class="bt-btn bt-btn--ghost bt-btn--sm" type="button" :disabled="deployLoading" @click="loadDeployments(true)">
              <AppIcon name="refresh" :class="{ 'is-spin': deployLoading }" />刷新状态
            </button>
            <button class="bt-btn bt-btn--primary bt-btn--sm" type="button" @click="openDeploy(null)">
              <AppIcon name="plus" />一键部署
            </button>
          </div>
        </div>
        <div class="bt-card__body" style="padding:0">
          <StateEmpty v-if="!deployments.length" title="尚未部署托管客户端" desc="点击右上角「一键部署」，选择一台可用 SSH 节点即可下发容器" />
          <div v-else class="bt-table-wrap" style="border:0;box-shadow:none">
            <table class="bt-table tnum">
              <thead>
                <tr>
                  <th>状态</th>
                  <th>宿主机</th>
                  <th>平台</th>
                  <th>承载隧道</th>
                  <th>容器 / 同步时间</th>
                  <th class="num">操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="d in deployments" :key="d.id">
                  <td>
                    <StatusBadge :tone="deployStatusMeta(d).tone" :label="deployStatusMeta(d).text" :pulse="deployStatusMeta(d).pulse" />
                  </td>
                  <td>
                    <strong>{{ d.server_name || `#${d.server_id}` }}</strong>
                    <div v-if="d.docker_ver" style="font-size:11px;color:var(--bt-text-3)">Docker {{ d.docker_ver }}</div>
                  </td>
                  <td>{{ kindLabel[d.platform_kind] || d.platform_kind }}</td>
                  <td>
                    <div style="display:flex;flex-wrap:wrap;gap:4px">
                      <span v-for="t in d.tunnels" :key="t.id" class="bt-tag bt-tag--outline">
                        {{ protoLabel[t.proto] || 'TCP' }} · {{ t.name }}
                      </span>
                    </div>
                  </td>
                  <td>
                    <div class="mono" style="font-size:12px">{{ d.container }}</div>
                    <div style="font-size:11px;color:var(--bt-text-3)">{{ d.last_sync_at ? agoFromTs(d.last_sync_at) : '—' }}</div>
                  </td>
                  <td class="num">
                    <div style="display:inline-flex;align-items:center;gap:4px">
                      <button class="bt-btn bt-btn--ghost bt-btn--sm" type="button" :disabled="deployOpsId === d.id" @click="deploySync(d)">
                        {{ deployOpsId === d.id ? '…' : '同步' }}
                      </button>
                      <ActionMenu :items="deployMenuItems(d)" />
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </section>

      <!-- SECTION 3：节点负载 & ChmlFrp 二级域名 -->
      <template v-else-if="wsSection === 'nodes'">
        <section class="bt-card" style="margin-bottom: 16px">
          <div class="bt-card__head">
            <div class="bt-card__title">在用穿透节点 ({{ inUseNodes.length }})</div>
            <button v-if="idleNodes.length" type="button" class="bt-btn bt-btn--ghost bt-btn--sm" @click="idleExpanded = !idleExpanded">
              {{ idleExpanded ? '隐藏空闲节点' : `展开空闲节点 (${idleNodes.length})` }}
            </button>
          </div>
          <div class="bt-card__body" style="padding:0">
            <StateEmpty v-if="!inUseNodes.length && !idleExpanded" title="暂无在用节点" desc="创建隧道并关联节点后自动显示在此处" />
            <div v-else class="bt-table-wrap" style="border:0;box-shadow:none">
              <table class="bt-table tnum">
                <thead>
                  <tr>
                    <th>状态</th>
                    <th>节点名</th>
                    <th>平台</th>
                    <th>分组</th>
                    <th class="num">负载</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="n in (idleExpanded ? [...inUseNodes, ...idleNodes] : inUseNodes)" :key="`${nodePlatform(n.id)?.id}-${n.id}`">
                    <td><StatusBadge :tone="n.online ? 'success' : 'muted'" :label="n.online ? '在线' : '离线'" :pulse="n.online" /></td>
                    <td>
                      <strong>{{ n.name }}</strong>
                      <div v-if="n.host" class="mono" style="font-size:11px;color:var(--bt-text-3)">{{ n.host }}</div>
                    </td>
                    <td>{{ kindLabel[nodePlatform(n.id)?.kind] || '—' }}</td>
                    <td>{{ n.group_name || '—' }}</td>
                    <td class="num">{{ n.load ? `${Number(n.load).toFixed(1)}%` : '—' }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </section>

        <section v-if="chmlPlatform" class="bt-card">
          <div class="bt-card__head">
            <div class="bt-card__title">ChmlFrp 免费二级域名 ({{ subs.list.length }})</div>
            <button class="bt-btn bt-btn--primary bt-btn--sm" type="button" @click="openSubCreate">
              <AppIcon name="plus" />新建解析
            </button>
          </div>
          <div class="bt-card__body" style="padding:0">
            <StateEmpty v-if="!subs.list.length" title="暂无域名解析" desc="可为 ChmlFrp 隧道绑定免费二级域名" />
            <div v-else class="bt-table-wrap" style="border:0;box-shadow:none">
              <table class="bt-table">
                <thead>
                  <tr>
                    <th>域名记录</th>
                    <th>类型</th>
                    <th>目标值</th>
                    <th>TTL</th>
                    <th class="num">操作</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="sd in subs.list" :key="`${sd.record}.${sd.domain}`">
                    <td class="mono"><strong>{{ sd.record }}.{{ sd.domain }}</strong></td>
                    <td>{{ sd.type }}</td>
                    <td class="mono">{{ sd.target }}</td>
                    <td>{{ sd.ttl }}</td>
                    <td class="num">
                      <button class="bt-btn bt-btn--ghost bt-btn--sm" type="button" @click="openSubEdit(sd)">编辑</button>
                      <button class="bt-btn bt-btn--ghost bt-btn--sm bt-text-danger" type="button" @click="askDeleteSubdomain(sd)">删除</button>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </section>
      </template>

      <!-- SECTION 4：7日流量趋势 -->
      <section v-else-if="wsSection === 'flow'" class="bt-card">
        <div class="bt-card__head">
          <div class="bt-card__title">跨平台近 7 日用量对比</div>
          <button class="bt-btn bt-btn--ghost bt-btn--sm" type="button" @click="loadTrend">
            <AppIcon name="refresh" />刷新曲线
          </button>
        </div>
        <div class="bt-card__body">
          <StateSkeleton v-if="trend.loading" :rows="3" />
          <StateEmpty v-else-if="!trendSeries.length" title="暂无流量历史" desc="点击右上角「刷新曲线」向各平台拉取近期日用量" />
          <TrendChart v-else :series="trendSeries" :x-labels="trendLabels" :height="260" :y-formatter="fmtBytes" label="平台流量历史" />
        </div>
      </section>
    </template>

    <FrpModals
      :platforms="platforms"
      :all-tunnels="allTunnels"
      :deploy-by-tunnel="deployByTunnel"
      :deploy-servers="deployServers"
      :deploy-taken-ids="deployTakenIds"
      :sub-t-t-ls="subTTLs"
      :sub-domains="subs.domains"
      :bind-modal="bindModal"
      :cf-help-modal="cfHelpModal"
      :device-modal="deviceModal"
      :tunnel-modal="tunnelModal"
      :migrate-modal="migrateModal"
      :lock-modal="lockModal"
      :sub-modal="subModal"
      :deploy-modal="deployModal"
      :deploy-logs="deployLogs"
      @close="closeModal"
      @close-cf-help="cfHelpModal = false"
      @open-cf-help="cfHelpModal = true"
      @submit-bind="submitBind"
      @platform-change-tunnel="onCreatePlatformChange"
      @submit-tunnel="submitTunnel"
      @discard-tunnel-draft="discardTunnelDraft"
      @submit-migrate="submitMigrate"
      @submit-lock="submitLock"
      @submit-sub="submitSub"
      @deploy-platform-change="onDeployPlatformChange"
      @probe-docker="probeDocker"
      @submit-deploy="submitDeploy"
      @discard-deploy-draft="discardDeployDraft"
    />

    <ConfirmDialog
      :open="!!confirmState"
      :title="confirmState?.title || '确认操作'"
      :message="confirmState?.message || ''"
      :confirm-text="confirmState?.confirmText || '确认'"
      :danger="!!confirmState?.danger"
      :busy="!!confirmState?.busy"
      @cancel="confirmState = null"
      @confirm="runConfirm"
    />
  </div>
</template>
