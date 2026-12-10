<!-- ============================================================
     WG 组网工作台（Sky Glass v3.0 · 模块化重构）
     - 确定性交互星型拓扑（MeshTopology）+ 侧滑中心抽屉（MeshHubDrawer）
     - 分区工作台（总览与拓扑 / 中心与未纳管 / 成员与设备）+ 实时搜索过滤
     - 统一 AppModal + StatusBadge + ActionMenu，彻底消除旧版标签错位与菜单截断
     ============================================================ -->
<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import QRCode from 'qrcode'
import AppIcon from '../../components/AppIcon.vue'
import AppModal from '../../components/ui/AppModal.vue'
import AsyncProgress from '../../components/ui/AsyncProgress.vue'
import ActionMenu from '../../components/ui/ActionMenu.vue'
import ConfirmDialog from '../../components/ui/ConfirmDialog.vue'
import StatusBadge from '../../components/ui/StatusBadge.vue'
import StateError from '../../components/ui/StateError.vue'
import StateSkeleton from '../../components/ui/StateSkeleton.vue'
import MeshTopology from '../../components/mesh/MeshTopology.vue'
import MeshHubDrawer from '../../components/mesh/MeshHubDrawer.vue'
import MeshAssetsModal from '../../components/mesh/MeshAssetsModal.vue'
import MeshTaskModal from '../../components/mesh/MeshTaskModal.vue'
import { clearDraft, loadDraft, saveDraft, snapshotJson } from '../../composables/useDraft'
import { agoFromTs } from '../../api/auth'
import { fmtBytes } from '../../utils/format'
import { API_BASE } from '../../api/http'
import { useAdminStore } from '../../stores/admin'
import { useUiStore } from '../../stores/ui'

const admin = useAdminStore()
const ui = useUiStore()

const wsTab = ref('overview') // overview | hubs | peers
const peerQuery = ref('')
const peerKindFilter = ref('all') // all | server | device

const overview = computed(() => admin.wgOverview)
const network = computed(() => overview.value?.network || null)
const hubs = computed(() => overview.value?.hubs || [])
const peers = computed(() => overview.value?.peers || [])
const servers = computed(() => overview.value?.servers || [])
const retiredHubs = computed(() => overview.value?.retired_hubs || [])
const runningTask = computed(() => !!overview.value?.running_task)
const runningTaskId = computed(() => {
  const rt = overview.value?.running_task
  if (!rt) return 0
  return typeof rt === 'object' ? Number(rt.id || 0) : Number(rt) || 0
})

const activeHub = computed(() => hubs.value.find((h) => h.is_active) || null)
const standbyHubs = computed(() => hubs.value.filter((h) => !h.is_active))
const orderedHubs = computed(() => [...hubs.value].sort((a, b) => Number(b.is_active) - Number(a.is_active)))
const unmanagedServers = computed(() => servers.value.filter((s) => !s.in_network))
const serverPeers = computed(() => peers.value.filter((p) => p.kind === 'server'))

const filteredPeers = computed(() => {
  const q = peerQuery.value.trim().toLowerCase()
  return peers.value.filter((p) => {
    if (peerKindFilter.value !== 'all' && p.kind !== peerKindFilter.value) return false
    if (!q) return true
    return `${p.name} ${p.wg_ip}`.toLowerCase().includes(q)
  })
})

function statusMeta(s) {
  switch (s) {
    case 'online': return { label: '在线', tone: 'success', pulse: true }
    case 'offline': return { label: '离线', tone: 'warn', pulse: false }
    case 'joining': return { label: '接入中', tone: 'info', pulse: true }
    case 'error': return { label: '异常', tone: 'danger', pulse: false }
    default: return { label: s || '待接入', tone: 'muted', pulse: false }
  }
}

// ---------- 任务进度轮询 ----------
const taskState = ref(null) // { id, task, error }
let pollTimer = 0

function stopPoll() {
  if (pollTimer) {
    window.clearInterval(pollTimer)
    pollTimer = 0
  }
}

function watchTask(id) {
  stopPoll()
  taskState.value = { id, task: null, error: '' }
  const tick = async () => {
    if (!taskState.value) {
      stopPoll()
      return
    }
    try {
      const t = await admin.loadWgTask(id)
      if (!taskState.value) return
      taskState.value.task = t
      if (t && t.status !== 'running') {
        stopPoll()
        await admin.loadWg()
        ui.notify(
          t.status === 'done' ? '组网任务完成' : `任务结束：${t.status} · ${t.result || ''}`,
          { tone: t.status === 'done' ? 'success' : 'warn' },
        )
      }
    } catch (e) {
      if (taskState.value) taskState.value.error = e?.message || '任务状态获取失败'
    }
  }
  tick()
  pollTimer = window.setInterval(tick, 2000)
}

function closeTask() {
  taskState.value = null
  stopPoll()
}

// ---------- 组网向导（草稿暂存 + 脏检查） ----------
const WIZARD_DRAFT_KEY = 'wg-wizard-form'
const wizard = ref(null) // { step: 1|2, plan, error, busy, restoredDraft }
const selectedIds = ref([])
const wizardHubId = ref(0)
const wizardHubPort = ref(51820)
const wizardSubnet = ref('10.66.66.0/24')
const wizardHubIp = ref('10.66.66.2')
let wizardOrig = ''

const wizardDirty = computed(() => {
  if (!wizard.value) return false
  return snapshotJson([selectedIds.value, wizardHubId.value, wizardHubPort.value, wizardSubnet.value, wizardHubIp.value]) !== wizardOrig
})

const selectableServers = computed(() => (servers.value || []).filter((s) => !s.is_self))
const pickableServers = computed(() => servers.value || [])
const selfServer = computed(() => (servers.value || []).find((s) => s.is_self) || null)

function openWizard() {
  const defaultHub = activeHub.value?.server_id || 0
  selectedIds.value = []
  wizardHubId.value = defaultHub
  wizardHubPort.value = 51820
  wizardSubnet.value = '10.66.66.0/24'
  wizardHubIp.value = '10.66.66.2'
  wizardOrig = snapshotJson([[], defaultHub, 51820, '10.66.66.0/24', '10.66.66.2'])
  let restoredDraft = false
  const saved = loadDraft(WIZARD_DRAFT_KEY)?.data
  if (saved) {
    selectedIds.value = Array.isArray(saved.selectedIds) ? saved.selectedIds : []
    wizardHubId.value = saved.wizardHubId || defaultHub
    if (saved.wizardHubPort) wizardHubPort.value = saved.wizardHubPort
    if (saved.wizardSubnet) wizardSubnet.value = saved.wizardSubnet
    if (saved.wizardHubIp) wizardHubIp.value = saved.wizardHubIp
    restoredDraft = true
  }
  wizard.value = { step: 1, plan: null, error: '', busy: false, restoredDraft }
}

function discardWizardDraft() {
  clearDraft(WIZARD_DRAFT_KEY)
  openWizard()
}

watch(
  [wizard, selectedIds, wizardHubId, wizardHubPort, wizardSubnet, wizardHubIp],
  ([w]) => {
    if (!w || w.busy) return
    if (wizardDirty.value) {
      saveDraft(WIZARD_DRAFT_KEY, {
        selectedIds: selectedIds.value,
        wizardHubId: wizardHubId.value,
        wizardHubPort: wizardHubPort.value,
        wizardSubnet: wizardSubnet.value,
        wizardHubIp: wizardHubIp.value,
      })
    }
  },
  { deep: true },
)

function togglePick(id) {
  const i = selectedIds.value.indexOf(id)
  if (i >= 0) selectedIds.value.splice(i, 1)
  else selectedIds.value.push(id)
}

function wizardPayload() {
  const spokes = selectedIds.value.filter((id) => id !== wizardHubId.value).map((id) => ({ server_id: id }))
  const p = { hub_server_id: wizardHubId.value || undefined, spokes }
  if (!network.value) {
    p.hub_port = wizardHubPort.value
    p.network = { subnet: wizardSubnet.value, hub_ip: wizardHubIp.value, keepalive: 25, mtu: 1420 }
  }
  return p
}

async function runPlan() {
  if (!wizardHubId.value) {
    wizard.value.error = '请选择中心节点（须为公网可达）'
    return
  }
  if (!selectedIds.value.length) {
    wizard.value.error = '请至少勾选一台要接入的节点'
    return
  }
  wizard.value.busy = true
  wizard.value.error = ''
  try {
    const plan = await ui.withTask('SSH 预检组网拓扑与端口连通性', () => admin.planWg(wizardPayload()))
    if (!wizard.value) return
    wizard.value.plan = plan
    wizard.value.step = 2
  } catch (e) {
    if (wizard.value) wizard.value.error = e?.message || '预检失败'
  } finally {
    if (wizard.value) wizard.value.busy = false
  }
}

async function runApply() {
  wizard.value.busy = true
  wizard.value.error = ''
  try {
    const r = await ui.withTask('提交 WireGuard 下发编排', () => admin.applyWg(wizardPayload()))
    clearDraft(WIZARD_DRAFT_KEY)
    wizard.value = null
    ui.notify('组网任务已启动', { tone: 'info' })
    watchTask(r.task_id)
  } catch (e) {
    if (wizard.value) wizard.value.error = e?.message || '执行失败'
  } finally {
    if (wizard.value) wizard.value.busy = false
  }
}

// ---------- 导入现有网络 ----------
const importModal = ref(null)
const importHubId = ref(0)
const importStandbyId = ref(0)
const importPicked = ref([])

const importDirty = computed(() => !!(importModal.value && (importHubId.value || importStandbyId.value || importPicked.value.length)))

const importPickPool = computed(() =>
  selectableServers.value.filter((x) => x.id !== importHubId.value && x.id !== importStandbyId.value),
)

function openImport() {
  importHubId.value = 0
  importStandbyId.value = 0
  importPicked.value = []
  importModal.value = { busy: false, error: '' }
}

async function runImport() {
  if (!importHubId.value) {
    importModal.value.error = '请选择现役中心节点'
    return
  }
  importModal.value.busy = true
  importModal.value.error = ''
  try {
    const r = await ui.withTask('扫描并导入现有 WireGuard 网络', () =>
      admin.importWg({
        hub_server_id: importHubId.value,
        standby_server_id: importStandbyId.value || undefined,
        candidates: importPicked.value,
      }),
    )
    importModal.value = null
    ui.notify('导入任务已启动', { tone: 'info' })
    watchTask(r.task_id)
  } catch (e) {
    if (importModal.value) importModal.value.error = e?.message || '导入失败'
  } finally {
    if (importModal.value) importModal.value.busy = false
  }
}

// ---------- 网外节点操作：一键配置备援 / 只读登记 / 本机纳管 ----------
const standbyReg = ref({})
const provisionConfirm = ref(null)
const provisioning = ref(false)

async function adoptServer(s) {
  standbyReg.value = { ...standbyReg.value, [s.id]: { busy: true, error: '' } }
  try {
    const r = await admin.adoptServer(s.id)
    ui.notify(`${s.name} 已纳管：${r.detail || '完成'}`, { tone: 'success' })
    standbyReg.value = { ...standbyReg.value, [s.id]: { busy: false, error: '' } }
  } catch (e) {
    standbyReg.value = { ...standbyReg.value, [s.id]: { busy: false, error: e?.message || '纳管失败' } }
  }
}

async function registerStandby(s) {
  standbyReg.value = { ...standbyReg.value, [s.id]: { busy: true, error: '' } }
  try {
    const r = await admin.registerStandby(s.id)
    ui.notify(`${s.name} 已登记为备援（${r.endpoint || '端点未知'}）`, { tone: 'success' })
    standbyReg.value = { ...standbyReg.value, [s.id]: { busy: false, error: '' } }
  } catch (e) {
    standbyReg.value = { ...standbyReg.value, [s.id]: { busy: false, error: e?.message || '登记备援失败' } }
  }
}

async function doProvision() {
  const s = provisionConfirm.value
  if (!s) return
  provisioning.value = true
  try {
    const r = await admin.provisionHub({ server_id: s.id })
    provisionConfirm.value = null
    ui.notify(`${s.name} 配置任务已启动（${r.role === 'hub' ? '现役中心' : '备援中心'}）`, { tone: 'info' })
    watchTask(r.task_id)
  } catch (e) {
    ui.notify(e?.message || '配置失败', { tone: 'error' })
  } finally {
    provisioning.value = false
  }
}

// ---------- 主备切换 & 新机接管 ----------
const switchModal = ref(null)
const switchTargetId = ref(0)
const switchCandidates = computed(() => hubs.value.filter((h) => !h.is_active))

function openSwitch(hub = null) {
  if (!switchCandidates.value.length) {
    ui.notify('暂无备援中心：先在中心区把网外节点配置为备援', { tone: 'warn' })
    return
  }
  switchTargetId.value = hub?.server_id || switchCandidates.value[0].server_id
  switchModal.value = { busy: false, error: '' }
}

async function runSwitch() {
  switchModal.value.busy = true
  switchModal.value.error = ''
  try {
    const r = await admin.switchHub({ target_server_id: switchTargetId.value })
    switchModal.value = null
    ui.notify('切换任务已启动（试连验证通过后将自动切换全网）', { tone: 'info' })
    watchTask(r.task_id)
  } catch (e) {
    if (switchModal.value) switchModal.value.error = e?.message || '切换失败'
  } finally {
    if (switchModal.value) switchModal.value.busy = false
  }
}

const takeoverModal = ref(null)
const takeoverTargets = computed(() =>
  (servers.value || []).filter(
    (x) => x.ssh_ready && x.id !== activeHub.value?.server_id && (x.wg_role === 'standby' || !x.in_network),
  ),
)
const canaryCandidates = computed(() => {
  const allowed = new Set((servers.value || []).filter((x) => x.wg_role === 'spoke' && !x.is_self).map((x) => x.id))
  return peers.value.filter((p) => p.kind === 'server' && p.server_id && allowed.has(p.server_id))
})

function openTakeover() {
  const curPort = activeHub.value?.listen_port || 51820
  const first = takeoverTargets.value[0]
  takeoverModal.value = { targetId: first ? first.id : 0, port: curPort, canaryId: 0, busy: false, error: '' }
}

async function runTakeover() {
  const m = takeoverModal.value
  if (!m) return
  if (!m.targetId) {
    m.error = '请选择接管目标机'
    return
  }
  m.busy = true
  m.error = ''
  try {
    const r = await admin.takeover({
      target_server_id: m.targetId,
      port: Number(m.port) || 0,
      canary_server_id: Number(m.canaryId) || 0,
    })
    takeoverModal.value = null
    hubDrawer.value = null
    ui.notify('接管任务已启动', { tone: 'info' })
    watchTask(r.task_id)
  } catch (e) {
    if (takeoverModal.value) takeoverModal.value.error = e?.message || '接管启动失败'
  } finally {
    if (takeoverModal.value) takeoverModal.value.busy = false
  }
}

async function cleanupRetired(h) {
  try {
    await admin.cleanupHub(h.server_id)
    ui.notify(`已清理退役中心 ${h.name}`, { tone: 'success' })
  } catch (e) {
    ui.notify(e?.message || '清理失败', { tone: 'error' })
  }
}

// ---------- 中心抽屉 ----------
const hubDrawer = ref(null) // { hubId, data, loading, error, probing, probe, syncingId }

async function openHub(h) {
  hubDrawer.value = { hubId: h.server_id, data: null, loading: true, error: '', probing: false, probe: null, syncingId: 0 }
  try {
    const d = await admin.loadHub(h.server_id)
    if (!hubDrawer.value || hubDrawer.value.hubId !== h.server_id) return
    hubDrawer.value.data = d
  } catch (e) {
    if (hubDrawer.value) hubDrawer.value.error = e?.message || '中心详情加载失败'
  } finally {
    if (hubDrawer.value) hubDrawer.value.loading = false
  }
}

async function reloadHub() {
  const m = hubDrawer.value
  if (!m) return
  try {
    m.data = await admin.loadHub(m.hubId)
  } catch (e) {
    m.error = e?.message || '刷新失败'
  }
}

async function probeHub() {
  const m = hubDrawer.value
  if (!m) return
  m.probing = true
  m.error = ''
  try {
    m.probe = await ui.withTask('实测中心节点 UDP 端口连通性', () => admin.hubProbe(m.hubId))
  } catch (e) {
    m.error = e?.message || 'UDP 实测失败'
  } finally {
    if (hubDrawer.value) hubDrawer.value.probing = false
  }
}

async function renamePeer({ peer, name }) {
  try {
    await admin.renamePeer(peer.id, name)
    await reloadHub()
    ui.notify('已重命名', { tone: 'success' })
  } catch (e) {
    ui.notify(e?.message || '重命名失败', { tone: 'error' })
  }
}

async function syncPeerHubs(p) {
  if (!hubDrawer.value) return
  hubDrawer.value.syncingId = p.id
  try {
    const r = await ui.withTask(`同步 ${p.name} 到所有中心`, () => admin.syncPeerHubs(p.id))
    const bad = (r.results || []).filter((x) => !x.ok)
    ui.notify(
      bad.length
        ? `${p.name}：${r.synced}/${r.total} 成功，失败：${bad.map((b) => b.name || b.server_id).join('、')}`
        : `${p.name} 已同步到全部 ${r.total} 台中心`,
      { tone: bad.length ? 'warn' : 'success' },
    )
    await reloadHub()
  } catch (e) {
    ui.notify(e?.message || '同步失败', { tone: 'error' })
  } finally {
    if (hubDrawer.value) hubDrawer.value.syncingId = 0
  }
}

async function downloadCredsZip() {
  try {
    const res = await fetch(`${API_BASE}/v1/admin/wg/creds.zip`, { credentials: 'same-origin' })
    if (!res.ok) throw new Error(`HTTP ${res.status}`)
    const blob = await res.blob()
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = 'beacontower-wg-creds.zip'
    a.click()
    URL.revokeObjectURL(a.href)
    ui.notify('已导出全部 A/B 双套凭证', { tone: 'success' })
  } catch (e) {
    ui.notify('打包下载失败：' + (e?.message || e), { tone: 'error' })
  }
}

// ---------- 设备 / 凭证 / 二维码 ----------
const deviceModal = ref(null)
const confModal = ref(null)
const reissueConfirm = ref(null)
const reissuing = ref(false)
let confSeq = 0

function openDevice() {
  deviceModal.value = { name: '', busy: false, error: '' }
}

async function createDevice() {
  const name = (deviceModal.value.name || '').trim()
  if (!name) {
    deviceModal.value.error = '请输入设备名称'
    return
  }
  deviceModal.value.busy = true
  deviceModal.value.error = ''
  try {
    const r = await admin.createDevice(name)
    deviceModal.value = null
    ui.notify(r.warn ? `设备已创建，但 ${r.warn}` : `设备已创建（${r.wg_ip}）`, { tone: r.warn ? 'warn' : 'success' })
    if (hubDrawer.value) await reloadHub()
    await openConf({ peer: { id: r.id, name }, hubId: activeHub.value?.server_id || 0 })
  } catch (e) {
    if (deviceModal.value) deviceModal.value.error = e?.message || '创建失败'
  } finally {
    if (deviceModal.value) deviceModal.value.busy = false
  }
}

async function fillConfQR(seq, conf, filename) {
  confModal.value.conf = conf
  confModal.value.filename = filename
  try {
    const url = await QRCode.toDataURL(conf, { width: 320, margin: 1 })
    if (seq !== confSeq || !confModal.value) return
    confModal.value.dataUrl = url
  } catch (e) {
    if (seq === confSeq && confModal.value) confModal.value.error = e?.message || '二维码生成失败'
  } finally {
    if (confModal.value && seq === confSeq) confModal.value.loading = false
  }
}

async function openConf({ peer, hubId = 0 }) {
  const seq = ++confSeq
  confModal.value = { peer, hubId, conf: '', filename: '', dataUrl: '', error: '', loading: true }
  try {
    const r = await admin.peerConf(peer.id, hubId)
    if (seq !== confSeq || !confModal.value) return
    await fillConfQR(seq, r.conf, r.filename)
  } catch (e) {
    if (seq === confSeq && confModal.value) {
      confModal.value.error = e?.message || '配置导出失败'
      confModal.value.loading = false
    }
  }
}

function openConfDirect(peer, hubId, conf, filename) {
  const seq = ++confSeq
  confModal.value = { peer, hubId, conf: '', filename: '', dataUrl: '', error: '', loading: true }
  void fillConfQR(seq, conf, filename)
}

async function doReissue() {
  const p = reissueConfirm.value
  if (!p) return
  reissuing.value = true
  try {
    const r = await admin.reissuePeer(p.id)
    reissueConfirm.value = null
    const bad = (r.results || []).filter((x) => !x.ok)
    ui.notify(
      bad.length
        ? `${p.name} 已签发，部分中心替换失败：${bad.map((b) => b.name || b.server_id).join('、')}`
        : `${p.name} 已重新签发（${r.synced}/${r.total} 台中心已同步）`,
      { tone: bad.length ? 'warn' : 'success' },
    )
    if (hubDrawer.value) await reloadHub()
    if (r.conf) openConfDirect({ id: p.id, name: p.name }, hubDrawer.value?.hubId || 0, r.conf, r.filename)
  } catch (e) {
    ui.notify(e?.message || '重新签发失败', { tone: 'error' })
  } finally {
    reissuing.value = false
  }
}

async function copyConf() {
  if (!confModal.value?.conf) return
  try {
    await navigator.clipboard.writeText(confModal.value.conf)
    ui.notify('配置已复制到剪贴板', { tone: 'success' })
  } catch {
    ui.notify('复制失败，请手动全选文本框复制', { tone: 'warn' })
  }
}

function downloadConf() {
  if (!confModal.value?.conf) return
  const blob = new Blob([confModal.value.conf], { type: 'text/plain' })
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = confModal.value.filename || 'wg0.conf'
  a.click()
  URL.revokeObjectURL(a.href)
}

async function downloadPeerConf({ peer, hubId = 0 }) {
  try {
    const r = await admin.peerConf(peer.id, hubId)
    const blob = new Blob([r.conf], { type: 'text/plain' })
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = r.filename || 'wg0.conf'
    a.click()
    URL.revokeObjectURL(a.href)
  } catch (e) {
    ui.notify(e?.message || '导出失败', { tone: 'error' })
  }
}

// ---------- 成员表行操作 ----------
const confirmDelete = ref(null)
const deleting = ref(false)
const verifyingId = ref(0)
const patrolling = ref(false)

async function doDelete() {
  if (!confirmDelete.value) return
  deleting.value = true
  try {
    const r = await admin.deletePeer(confirmDelete.value.id)
    ui.notify(`已移出网络 · ${r.detail || ''}`, { tone: 'success' })
    confirmDelete.value = null
    if (hubDrawer.value) await reloadHub()
  } catch (e) {
    ui.notify(e?.message || '移除失败', { tone: 'error' })
  } finally {
    deleting.value = false
  }
}

async function verifyPeer(p) {
  verifyingId.value = p.id
  try {
    const r = await ui.withTask(`SSH 实测节点 ${p.name} 连通性`, () => admin.verifyPeer(p.id))
    ui.notify(r.online ? `${p.name} 在线：${r.detail}` : `${p.name} 未连通：${r.detail}`, {
      tone: r.online ? 'success' : 'warn',
    })
  } catch (e) {
    ui.notify(e?.message || '验证失败', { tone: 'error' })
  } finally {
    verifyingId.value = 0
  }
}

async function patrol() {
  if (patrolling.value) return
  patrolling.value = true
  try {
    await ui.withTask('WireGuard 全网状态巡检', async (step) => {
      step('逐节点 SSH 检查 WG 接口、最新握手与计费流量…')
      await admin.patrolNow()
      step('刷新拓扑缓存…')
      await admin.loadWg()
    })
    ui.notify('全网巡检完成', { tone: 'success' })
  } catch (e) {
    ui.notify(e?.message || '巡检失败', { tone: 'error' })
  } finally {
    patrolling.value = false
  }
}

function handleTopologyPeerClick(p) {
  if (p.kind === 'device') {
    if (p.can_export) openConf({ peer: p, hubId: activeHub.value?.server_id || 0 })
    else if (activeHub.value) openHub(activeHub.value)
  } else {
    wsTab.value = 'peers'
  }
}

function peerMenuItems(p) {
  const items = []
  if (p.kind === 'server') {
    items.push({
      label: verifyingId.value === p.id ? '验证中…' : 'SSH 实测连通',
      icon: 'pulse',
      disabled: verifyingId.value === p.id,
      action: () => verifyPeer(p),
    })
    if (p.can_export) {
      items.push({
        label: '下载 .conf',
        icon: 'download',
        action: () => downloadPeerConf({ peer: p, hubId: activeHub.value?.server_id || 0 }),
      })
    }
  } else {
    items.push({
      label: p.can_export ? '凭证 / 二维码' : '重新签发生成二维码',
      icon: 'key',
      action: () =>
        p.can_export
          ? openConf({ peer: p, hubId: activeHub.value?.server_id || 0 })
          : (reissueConfirm.value = p),
    })
  }
  items.push({ divider: true })
  items.push({ label: '移出网络', icon: 'trash', danger: true, action: () => (confirmDelete.value = p) })
  return items
}

// ---------- 资产中转 ----------
const assetModalOpen = ref(false)
const assetModalState = ref({ probe: null, busy: false, error: '' })

async function openAssets() {
  assetModalOpen.value = true
  assetModalState.value = { probe: null, busy: false, error: '' }
  try {
    await admin.loadAssets()
  } catch (e) {
    assetModalState.value.error = e?.message || '资产加载失败'
  }
}

async function saveAsset(f) {
  if (!f.name || !f.sources.length) {
    assetModalState.value.error = '需要名称与至少一个下载源'
    return
  }
  assetModalState.value.busy = true
  assetModalState.value.error = ''
  try {
    await admin.upsertAsset({ name: f.name, version: f.version, sha256: f.sha256, sources: f.sources, note: f.note })
    ui.notify('资产已保存', { tone: 'success' })
  } catch (e) {
    assetModalState.value.error = e?.message || '保存失败'
  } finally {
    assetModalState.value.busy = false
  }
}

async function probeAsset(id) {
  assetModalState.value.busy = true
  assetModalState.value.error = ''
  try {
    const r = await admin.probeAsset(id)
    assetModalState.value.probe = { id, results: r.results }
  } catch (e) {
    assetModalState.value.error = e?.message || '测速失败'
  } finally {
    assetModalState.value.busy = false
  }
}

async function fetchAsset(id) {
  assetModalState.value.busy = true
  assetModalState.value.error = ''
  try {
    const r = await ui.withTask('预下载组件安装包', () => admin.fetchAsset(id), '正在测速优选源站并完成校验…')
    ui.notify(`下载完成（${fmtBytes(r.size)}，经 ${r.via}）`, { tone: 'success' })
  } catch (e) {
    assetModalState.value.error = e?.message || '下载失败'
  } finally {
    assetModalState.value.busy = false
  }
}

async function pushAsset({ id, serverId }) {
  assetModalState.value.busy = true
  assetModalState.value.error = ''
  try {
    await ui.withTask('分发组件到服务器', () => admin.pushAsset(id, serverId), '正在安全传输并安装至目标服务器…')
    ui.notify('组件已成功分发并安装到目标服务器', { tone: 'success' })
  } catch (e) {
    assetModalState.value.error = e?.message || '推送失败'
  } finally {
    assetModalState.value.busy = false
  }
}

async function removeAsset(id) {
  assetModalState.value.busy = true
  try {
    await admin.deleteAsset(id)
    ui.notify('资产已删除', { tone: 'success' })
  } catch (e) {
    ui.notify(e?.message || '删除失败', { tone: 'error' })
  } finally {
    assetModalState.value.busy = false
  }
}

onMounted(async () => {
  await admin.loadWg()
})

onBeforeUnmount(() => {
  stopPoll()
})
</script>

<template>
  <div>
    <div class="page-head">
      <div>
        <h1>WireGuard 组网</h1>
        <p class="page-head__desc">主备双中心星型组网 · 额度轮换无感切换 · 使用端凭证与二维码签发</p>
      </div>
      <div class="page-head__actions">
        <button class="bt-btn bt-btn--ghost bt-btn--sm" type="button" :disabled="admin.wgLoading || patrolling" @click="patrol">
          <AppIcon name="refresh" :class="{ 'is-spin': patrolling }" />{{ patrolling ? '巡检中…' : '全网巡检' }}
        </button>
        <button class="bt-btn bt-btn--ghost bt-btn--sm" type="button" @click="openAssets">
          <AppIcon name="download" />资产中转
        </button>
        <template v-if="network">
          <button v-if="standbyHubs.length" class="bt-btn bt-btn--default bt-btn--sm" type="button" :disabled="runningTask" @click="openSwitch(null)">
            <AppIcon name="transfer" />切换现役
          </button>
          <button class="bt-btn bt-btn--default bt-btn--sm" type="button" :disabled="runningTask" @click="openDevice">
            <AppIcon name="plus" />新增设备
          </button>
          <button class="bt-btn bt-btn--primary bt-btn--sm" type="button" :disabled="runningTask" @click="openWizard">
            <AppIcon name="plus" />扩容成员
          </button>
        </template>
      </div>
    </div>

    <StateError v-if="admin.wgError" style="margin-bottom: 14px" :message="admin.wgError" @retry="admin.loadWg()" />
    <StateSkeleton v-if="admin.wgLoading && !overview" :rows="5" />

    <!-- 未初始化引导 -->
    <div v-if="!admin.wgLoading && !network && !admin.wgError" class="bt-card">
      <div class="bt-card__body" style="padding: 36px 24px">
        <div style="text-align:center; max-width: 660px; margin: 0 auto">
          <AppIcon name="beacon" style="width: 44px; height: 44px; color: var(--bt-brand-500)" />
          <h2 style="margin: 12px 0 6px">初始化 WireGuard 组网</h2>
          <p class="bt-text-muted" style="margin: 0 0 20px">
            支持一键导入现有网络（自动识别公钥与成员），或通过双中心星型向导从零部署。
          </p>
        </div>

        <div class="bt-step-list" style="max-width: 680px; margin: 0 auto 20px">
          <div class="bt-step-item">
            <StatusBadge tone="info" label="1" :dot="false" />
            <div>
              <strong>准备一台公网中心服务器</strong>：确保在 <RouterLink to="/admin/servers">节点管理</RouterLink> 已配置 SSH，并在云防火墙入方向放行 <b>UDP 51820</b>（放行 TCP 无效）。
            </div>
          </div>
          <div class="bt-step-item">
            <StatusBadge tone="info" label="2" :dot="false" />
            <div>
              <strong>运行预检或导入</strong>：向导会自动验证内核模块与 UDP 端口可达；若纳管本机宿主请先录宿主 SSH。
            </div>
          </div>
          <div class="bt-step-item">
            <StatusBadge tone="info" label="3" :dot="false" />
            <div>
              <strong>零接触签发使用端</strong>：建网后可随时为电脑/手机生成独立私钥配置与扫码二维码，主备无缝切换。
            </div>
          </div>
        </div>

        <div v-if="selfServer && !selfServer.ssh_ready" class="bt-alert bt-alert--info" style="max-width: 680px; margin: 0 auto 18px">
          <AppIcon name="warn" />本机尚未录入宿主 SSH，向导将暂不显示本机入网选项。
        </div>

        <div style="display:flex;gap:12px;justify-content:center;flex-wrap:wrap">
          <button class="bt-btn bt-btn--primary" type="button" @click="openImport">
            <AppIcon name="download" />导入现有网络（推荐）
          </button>
          <button class="bt-btn bt-btn--default" type="button" @click="openWizard">
            <AppIcon name="plus" />从零新建组网
          </button>
        </div>
      </div>
    </div>

    <!-- 已初始化工作台 -->
    <template v-if="network">
      <!-- 网络状态概要栏 -->
      <div class="bt-card" style="margin-bottom: 14px">
        <div class="bt-card__body" style="display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:12px">
          <div style="display:flex;flex-wrap:wrap;align-items:center;gap:10px 18px;font-size:13px">
            <StatusBadge tone="info" :label="network.subnet" :dot="false" />
            <span>中心虚拟 IP <strong class="mono">{{ network.hub_ip }}</strong></span>
            <span>虚拟网卡 <strong class="mono">{{ network.iface }}</strong></span>
            <span class="bt-text-muted">Keepalive {{ network.keepalive }}s · MTU {{ network.mtu }}</span>
            <span v-if="activeHub">现役中心：<strong>{{ activeHub.name }}</strong></span>
          </div>
          <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap">
            <button
              v-if="runningTask"
              type="button"
              class="bt-btn bt-btn--default bt-btn--sm"
              @click="runningTaskId && watchTask(runningTaskId)"
            >
              <AppIcon name="pulse" class="is-spin" />查看编排进度
            </button>
            <div class="ws-tabs" role="tablist">
              <button type="button" class="ws-tab" :class="{ 'is-active': wsTab === 'overview' }" @click="wsTab = 'overview'">
                星型拓扑
              </button>
              <button type="button" class="ws-tab" :class="{ 'is-active': wsTab === 'hubs' }" @click="wsTab = 'hubs'">
                中心槽位 ({{ hubs.length + unmanagedServers.length }})
              </button>
              <button type="button" class="ws-tab" :class="{ 'is-active': wsTab === 'peers' }" @click="wsTab = 'peers'">
                成员与设备 ({{ peers.length }})
              </button>
            </div>
          </div>
        </div>
      </div>

      <!-- TAB 1：星型拓扑 + 快速切换总览 -->
      <template v-if="wsTab === 'overview'">
        <div class="bt-card" style="margin-bottom: 14px">
          <div class="bt-card__head">
            <div>
              <div class="bt-card__title">网络实时拓扑</div>
              <div style="font-size:12px;color:var(--bt-text-3)">点击中心节点打开管理抽屉；点击终端设备快速查看二维码</div>
            </div>
            <button v-if="activeHub" class="bt-btn bt-btn--ghost bt-btn--sm" type="button" @click="openHub(activeHub)">
              <AppIcon name="key" />管理现役中心凭证
            </button>
          </div>
          <div class="bt-card__body" style="padding: 12px">
            <MeshTopology
              :network="network"
              :hubs="hubs"
              :peers="peers"
              @select-hub="openHub"
              @select-peer="handleTopologyPeerClick"
            />
          </div>
        </div>

        <div class="hub-grid">
          <article
            v-for="h in orderedHubs"
            :key="h.server_id"
            class="hub-card"
            :class="{ 'is-active-role': h.is_active }"
            @click="openHub(h)"
          >
            <div style="display:flex;align-items:center;justify-content:space-between;gap:8px">
              <div style="display:flex;align-items:center;gap:8px">
                <strong>{{ h.name }}</strong>
                <StatusBadge :tone="h.is_active ? 'success' : 'info'" :label="h.is_active ? 'A·现役' : 'B·备援'" :dot="false" />
              </div>
              <StatusBadge :tone="statusMeta(h.status).tone" :label="statusMeta(h.status).label" :pulse="statusMeta(h.status).pulse" />
            </div>
            <div class="mono" style="font-size:12px;color:var(--bt-text-3)">{{ h.endpoint || `UDP :${h.listen_port}` }}</div>
            <div class="tnum" style="font-size:13px">
              本月出向（计费）：<strong>{{ fmtBytes(h.month_billed) }}</strong>
              <span v-if="h.quota_gb" style="color:var(--bt-text-3)"> / {{ h.quota_gb }} GB</span>
            </div>
            <div v-if="h.quota_gb" class="mesh-quota">
              <div
                class="mesh-quota__bar"
                :class="{
                  'is-warn': h.month_billed / (h.quota_gb * 1e9) > 0.8,
                  'is-full': h.month_billed / (h.quota_gb * 1e9) >= 1,
                }"
                :style="{ width: Math.min(100, (h.month_billed / (h.quota_gb * 1e9)) * 100) + '%' }"
              />
            </div>
            <div v-if="h.last_error" class="bt-alert bt-alert--error" style="padding:6px 10px;font-size:12px">
              <AppIcon name="warn" />{{ h.last_error }}
            </div>
            <div style="display:flex;align-items:center;justify-content:space-between;margin-top:auto;padding-top:4px">
              <span style="font-size:12px;color:var(--bt-brand-600)">点击查看凭证与探测 ›</span>
              <button v-if="!h.is_active" class="bt-btn bt-btn--ghost bt-btn--sm" type="button" :disabled="runningTask" @click.stop="openSwitch(h)">
                切换现役
              </button>
            </div>
          </article>
        </div>
      </template>

      <!-- TAB 2：中心与未纳管节点 -->
      <template v-else-if="wsTab === 'hubs'">
        <div class="hub-grid">
          <article
            v-for="h in orderedHubs"
            :key="h.server_id"
            class="hub-card"
            :class="{ 'is-active-role': h.is_active }"
            @click="openHub(h)"
          >
            <div style="display:flex;align-items:center;justify-content:space-between;gap:8px">
              <div style="display:flex;align-items:center;gap:8px">
                <strong>{{ h.name }}</strong>
                <StatusBadge :tone="h.is_active ? 'success' : 'info'" :label="h.is_active ? 'A·现役' : 'B·备援'" :dot="false" />
              </div>
              <StatusBadge :tone="statusMeta(h.status).tone" :label="statusMeta(h.status).label" :pulse="statusMeta(h.status).pulse" />
            </div>
            <div class="mono" style="font-size:12px;color:var(--bt-text-3)">{{ h.endpoint || '端点未知' }}</div>
            <div class="tnum" style="font-size:12px;color:var(--bt-text-2)">
              本月计费出向 {{ fmtBytes(h.month_billed) }} · 双向 {{ fmtBytes(h.month_rx + h.month_tx) }}
            </div>
            <div style="display:flex;gap:8px;margin-top:auto" @click.stop>
              <button class="bt-btn bt-btn--default bt-btn--sm" type="button" @click="openHub(h)">管理凭证与实测</button>
              <button v-if="!h.is_active" class="bt-btn bt-btn--ghost bt-btn--sm" type="button" :disabled="runningTask" @click="openSwitch(h)">切为现役</button>
            </div>
          </article>

          <!-- 网外未纳管服务器 -->
          <article v-for="s in unmanagedServers" :key="'un-' + s.id" class="hub-card" style="border-style:dashed;cursor:default">
            <div style="display:flex;align-items:center;justify-content:space-between">
              <strong>{{ s.name }}</strong>
              <StatusBadge tone="muted" label="未入网" :dot="false" />
            </div>
            <p style="margin:0;font-size:12px;color:var(--bt-text-3)">
              {{ s.is_self ? '本机宿主节点，支持直接纳管已有配置' : '可一键配置为备援中心，或只读登记已有 WireGuard 配置' }}
            </p>
            <div v-if="standbyReg[s.id]?.error" class="bt-alert bt-alert--error" style="padding:6px 10px;font-size:12px">
              {{ standbyReg[s.id].error }}
            </div>
            <div style="display:flex;gap:8px;flex-wrap:wrap;margin-top:auto">
              <button
                v-if="s.is_self"
                class="bt-btn bt-btn--default bt-btn--sm"
                type="button"
                :disabled="runningTask || !activeHub || !s.ssh_ready || standbyReg[s.id]?.busy"
                @click="adoptServer(s)"
              >
                <AppIcon name="shield" />{{ standbyReg[s.id]?.busy ? '纳管中…' : '纳管本机入网' }}
              </button>
              <template v-else>
                <button
                  class="bt-btn bt-btn--primary bt-btn--sm"
                  type="button"
                  :disabled="runningTask || provisioning || !s.ssh_ready"
                  @click="provisionConfirm = s"
                >
                  <AppIcon name="shield" />配置为备援
                </button>
                <button
                  class="bt-btn bt-btn--ghost bt-btn--sm"
                  type="button"
                  :disabled="runningTask || !activeHub || standbyReg[s.id]?.busy"
                  @click="registerStandby(s)"
                >
                  只读登记
                </button>
              </template>
            </div>
          </article>

          <!-- 已退役中心 -->
          <article v-for="r in retiredHubs" :key="'ret-' + r.server_id" class="hub-card" style="opacity:0.8">
            <div style="display:flex;align-items:center;justify-content:space-between">
              <strong>{{ r.name }}</strong>
              <StatusBadge tone="muted" label="已退役" :dot="false" />
            </div>
            <p style="margin:0;font-size:12px;color:var(--bt-text-3)">身份已迁走，节点侧旧配置已加时间戳备份。</p>
            <div>
              <button class="bt-btn bt-btn--ghost bt-btn--sm bt-text-danger" type="button" @click="cleanupRetired(r)">
                <AppIcon name="trash" />清理历史记录
              </button>
            </div>
          </article>
        </div>
      </template>

      <!-- TAB 3：网内成员与终端设备表 -->
      <template v-else-if="wsTab === 'peers'">
        <div class="node-toolbar" style="margin-bottom: 12px">
          <input v-model="peerQuery" type="search" class="bt-input node-search" placeholder="搜索成员名称 / WG IP" />
          <div class="bt-seg" role="group">
            <button type="button" class="bt-seg__item" :aria-pressed="peerKindFilter === 'all'" @click="peerKindFilter = 'all'">
              全部 ({{ peers.length }})
            </button>
            <button type="button" class="bt-seg__item" :aria-pressed="peerKindFilter === 'server'" @click="peerKindFilter = 'server'">
              服务器 ({{ peers.filter(p => p.kind === 'server').length }})
            </button>
            <button type="button" class="bt-seg__item" :aria-pressed="peerKindFilter === 'device'" @click="peerKindFilter = 'device'">
              终端设备 ({{ peers.filter(p => p.kind === 'device').length }})
            </button>
          </div>
        </div>

        <div class="bt-table-wrap">
          <table class="bt-table tnum">
            <thead>
              <tr>
                <th>名称</th>
                <th>角色</th>
                <th>WG IP</th>
                <th>连接状态</th>
                <th>最近握手</th>
                <th>下行 / 上行</th>
                <th class="num">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="p in filteredPeers" :key="p.id">
                <td>
                  <strong>{{ p.name }}</strong>
                  <span v-if="p.last_error" class="bt-tag bt-tag--danger" style="margin-left:6px" :title="p.last_error">异常</span>
                </td>
                <td>{{ p.kind === 'device' ? '终端设备' : '服务器' }}</td>
                <td class="mono">{{ p.wg_ip }}</td>
                <td>
                  <StatusBadge :tone="statusMeta(p.status).tone" :label="statusMeta(p.status).label" :pulse="statusMeta(p.status).pulse" />
                </td>
                <td>{{ p.last_handshake ? agoFromTs(p.last_handshake) : '从未握手' }}</td>
                <td>{{ fmtBytes(p.rx_bytes) }} / {{ fmtBytes(p.tx_bytes) }}</td>
                <td class="num">
                  <ActionMenu :items="peerMenuItems(p)" />
                </td>
              </tr>
              <tr v-if="!filteredPeers.length">
                <td colspan="7" class="bt-text-muted" style="text-align:center;padding:28px">
                  {{ peers.length ? '无匹配条件的成员' : '暂无网内成员' }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
    </template>

    <!-- 中心管理侧滑抽屉 -->
    <MeshHubDrawer
      :open="!!hubDrawer"
      :hub-id="hubDrawer?.hubId || 0"
      :data="hubDrawer?.data"
      :loading="!!hubDrawer?.loading"
      :error="hubDrawer?.error || ''"
      :probing="!!hubDrawer?.probing"
      :probe="hubDrawer?.probe"
      :running-task="runningTask"
      :provisioning="provisioning"
      :reissuing="reissuing"
      :syncing-id="hubDrawer?.syncingId || 0"
      :takeover-targets="takeoverTargets"
      :servers="servers"
      @close="hubDrawer = null"
      @reload="reloadHub"
      @probe="probeHub"
      @open-switch="openSwitch"
      @open-takeover="openTakeover"
      @provision="(s) => (provisionConfirm = s)"
      @add-device="openDevice"
      @download-zip="downloadCredsZip"
      @open-conf="openConf"
      @download-peer-conf="downloadPeerConf"
      @reissue="(p) => (reissueConfirm = p)"
      @rename="renamePeer"
      @sync-hubs="syncPeerHubs"
      @delete-peer="(p) => (confirmDelete = p)"
    />

    <!-- 组网 / 扩容向导 -->
    <AppModal
      :open="!!wizard"
      size="lg"
      :title="network ? '扩容接入节点' : '新建 WireGuard 星型组网'"
      :closable="!wizard?.busy"
      :dirty="wizardDirty"
      :draft-saved="true"
      @close="wizard = null"
    >
      <div v-if="wizard" class="bt-form-stack">
        <div v-if="wizard.restoredDraft && wizard.step === 1" class="bt-draft-banner">
          <span>已恢复上次未下发的组网选择草稿</span>
          <button type="button" class="bt-btn bt-btn--ghost bt-btn--sm" @click="discardWizardDraft">清空恢复初始</button>
        </div>
        <template v-if="wizard.step === 1">
          <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(min(200px,100%),1fr));gap:10px">
            <label class="bt-field">
              <span class="bt-field__label">现役中心节点 ★</span>
              <select v-model="wizardHubId" class="bt-select">
                <option :value="0" disabled>请选择</option>
                <option v-for="s in selectableServers" :key="s.id" :value="s.id">{{ s.name }}</option>
              </select>
            </label>
            <template v-if="!network">
              <label class="bt-field">
                <span class="bt-field__label">监听 UDP 端口</span>
                <input v-model.number="wizardHubPort" class="bt-input" type="number" min="1" max="65535" />
              </label>
              <label class="bt-field">
                <span class="bt-field__label">专网网段 (CIDR)</span>
                <input v-model="wizardSubnet" class="bt-input mono" />
              </label>
              <label class="bt-field">
                <span class="bt-field__label">中心虚拟 IP</span>
                <input v-model="wizardHubIp" class="bt-input mono" />
              </label>
            </template>
          </div>

          <div class="bt-field">
            <span class="bt-field__label">勾选待接入节点</span>
            <div style="display:flex;flex-direction:column;gap:6px;max-height:240px;overflow-y:auto">
              <label
                v-for="s in pickableServers"
                :key="s.id"
                class="bt-check"
                style="padding:8px 10px;border-radius:var(--bt-radius-sm);background:var(--bt-bg-subtle);justify-content:space-between"
              >
                <span style="display:flex;align-items:center;gap:8px">
                  <input
                    type="checkbox"
                    :disabled="wizardHubId === s.id || s.in_network || (s.is_self && !s.ssh_ready)"
                    :checked="selectedIds.includes(s.id)"
                    @change="togglePick(s.id)"
                  />
                  <strong>{{ s.name }}</strong>
                </span>
                <StatusBadge
                  :tone="wizardHubId === s.id ? 'info' : s.in_network ? 'success' : 'muted'"
                  :label="s.is_self && !s.ssh_ready ? '需录宿主SSH' : wizardHubId === s.id ? '中心节点' : s.in_network ? '已在网' : '可接入'"
                  :dot="false"
                />
              </label>
            </div>
          </div>
        </template>

        <template v-else-if="wizard.step === 2 && wizard.plan">
          <div class="bt-card" style="padding:12px;background:var(--bt-bg-subtle)">
            <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap">
              <strong>★ {{ wizard.plan.hub.name }}</strong>
              <StatusBadge tone="info" :label="`${wizard.plan.hub.role === 'hub' ? '现役中心' : '备援'} :${wizard.plan.hub.listen_port}`" :dot="false" />
              <StatusBadge
                v-for="(i, idx) in wizard.plan.hub.issues"
                :key="idx"
                :tone="i.level === 'error' ? 'danger' : 'warn'"
                :label="i.msg"
                :dot="false"
              />
            </div>
          </div>
          <div v-for="s in wizard.plan.spokes" :key="s.server_id" class="bt-step-item" style="justify-content:space-between">
            <span><strong>{{ s.name }}</strong> <span class="mono bt-text-muted">{{ s.wg_ip || '待分配' }}</span></span>
            <span style="display:flex;gap:6px;flex-wrap:wrap">
              <StatusBadge v-for="(i, idx) in s.issues" :key="idx" :tone="i.level === 'error' ? 'danger' : 'warn'" :label="i.msg" :dot="false" />
            </span>
          </div>
          <div v-if="wizard.plan.blocked" class="bt-alert bt-alert--error">存在阻断性校验失败，请处理后重试。</div>
        </template>

        <AsyncProgress
          v-if="wizard.busy"
          :active="wizard.busy"
          :title="wizard.step === 1 ? '正在 SSH 预检所选节点' : '正在提交下发 WireGuard 配置'"
          :stage="wizard.step === 1 ? '核查内核 WireGuard 模块、UDP 端口及路由冲突…' : '创建后台编排任务中…'"
        />
        <div v-if="wizard.error" class="bt-alert bt-alert--error"><AppIcon name="warn" />{{ wizard.error }}</div>
      </div>

      <template #footer>
        <template v-if="wizard?.step === 1">
          <button class="bt-btn bt-btn--ghost" type="button" :disabled="wizard.busy" @click="wizard = null">取消</button>
          <button
            class="bt-btn bt-btn--primary"
            type="button"
            :disabled="wizard.busy || !wizardHubId || !selectedIds.length"
            @click="runPlan"
          >
            {{ wizard.busy ? 'SSH 预检中…' : '下一步：预检连通性' }}
          </button>
        </template>
        <template v-else-if="wizard?.step === 2">
          <button class="bt-btn bt-btn--ghost" type="button" :disabled="wizard.busy" @click="wizard.step = 1">上一步</button>
          <button class="bt-btn bt-btn--primary" type="button" :disabled="wizard.busy || wizard.plan?.blocked" @click="runApply">
            {{ wizard.busy ? '提交中…' : '确认下发组网' }}
          </button>
        </template>
      </template>
    </AppModal>

    <!-- 导入现有网络 -->
    <AppModal
      :open="!!importModal"
      title="导入现有 WireGuard 网络"
      :closable="!importModal?.busy"
      :dirty="importDirty"
      @close="importModal = null"
    >
      <div v-if="importModal" class="bt-form-stack">
        <p class="bt-modal__desc">只读扫描现役中心配置文件，自动根据公钥纳管已有机器与客户端。</p>
        <label class="bt-field">
          <span class="bt-field__label">现役中心节点 ★</span>
          <select v-model="importHubId" class="bt-select" :disabled="importModal.busy">
            <option :value="0" disabled>请选择</option>
            <option v-for="s in selectableServers" :key="s.id" :value="s.id">{{ s.name }}</option>
          </select>
        </label>
        <label class="bt-field">
          <span class="bt-field__label">备援节点（可选）</span>
          <select v-model="importStandbyId" class="bt-select" :disabled="importModal.busy">
            <option :value="0">无</option>
            <option v-for="s in selectableServers.filter((x) => x.id !== importHubId)" :key="s.id" :value="s.id">{{ s.name }}</option>
          </select>
        </label>
        <div class="bt-field">
          <span class="bt-field__label">待匹配候选机器</span>
          <div v-if="importPickPool.length" style="display:flex;flex-wrap:wrap;gap:8px">
            <label v-for="s in importPickPool" :key="s.id" class="bt-check" style="padding:4px 8px;background:var(--bt-bg-subtle);border-radius:var(--bt-radius-xs)">
              <input v-model="importPicked" type="checkbox" :value="s.id" :disabled="importModal.busy" />
              <span>{{ s.name }}</span>
            </label>
          </div>
          <span v-else class="bt-text-muted" style="font-size:12px">暂无其他可选机器</span>
        </div>
        <AsyncProgress v-if="importModal.busy" :active="importModal.busy" title="正在扫描中心节点现有 WireGuard 配置" />
        <div v-if="importModal.error" class="bt-alert bt-alert--error">{{ importModal.error }}</div>
      </div>
      <template #footer>
        <button class="bt-btn bt-btn--ghost" type="button" :disabled="importModal?.busy" @click="importModal = null">取消</button>
        <button class="bt-btn bt-btn--primary" type="button" :disabled="importModal?.busy || !importHubId" @click="runImport">
          {{ importModal?.busy ? '导入中…' : '开始扫描导入' }}
        </button>
      </template>
    </AppModal>

    <!-- 切换现役中心 -->
    <AppModal :open="!!switchModal" title="切换主中心节点（平滑迁移）" :closable="!switchModal?.busy" @close="switchModal = null">
      <div v-if="switchModal" class="bt-form-stack">
        <p class="bt-modal__desc">将先抽样验证试连节点连通性，通过后再批量切换其余节点线路；个人设备需重新扫码切换。</p>
        <label class="bt-field">
          <span class="bt-field__label">目标中心</span>
          <select v-model="switchTargetId" class="bt-select" :disabled="switchModal.busy">
            <option v-for="h in switchCandidates" :key="h.server_id" :value="h.server_id">{{ h.name }}（:{{ h.listen_port }}）</option>
          </select>
        </label>
        <AsyncProgress v-if="switchModal.busy" :active="switchModal.busy" title="正在发起平滑迁移任务" />
        <div v-if="switchModal.error" class="bt-alert bt-alert--error">{{ switchModal.error }}</div>
      </div>
      <template #footer>
        <button class="bt-btn bt-btn--ghost" type="button" :disabled="switchModal?.busy" @click="switchModal = null">取消</button>
        <button class="bt-btn bt-btn--danger" type="button" :disabled="switchModal?.busy || !switchTargetId" @click="runSwitch">
          {{ switchModal?.busy ? '切换中…' : '确认切换' }}
        </button>
      </template>
    </AppModal>

    <!-- 新机接管中心身份 -->
    <AppModal
      :open="!!takeoverModal"
      title="新机接管中心身份"
      :closable="!takeoverModal?.busy"
      :dirty="!!(takeoverModal && takeoverModal.targetId)"
      @close="takeoverModal = null"
    >
      <div v-if="takeoverModal" class="bt-form-stack">
        <p class="bt-modal__desc">将现役密钥与虚拟 IP 完整迁移到新机器（使用端只需更新 Endpoint 地址，无需重新分发私钥）。</p>
        <label class="bt-field">
          <span class="bt-field__label">目标机器（需 SSH 就绪）</span>
          <select v-model="takeoverModal.targetId" class="bt-select" :disabled="takeoverModal.busy">
            <option :value="0" disabled>请选择</option>
            <option v-for="t in takeoverTargets" :key="t.id" :value="t.id">{{ t.name }}</option>
          </select>
        </label>
        <label class="bt-field">
          <span class="bt-field__label">UDP 监听端口</span>
          <input v-model.number="takeoverModal.port" class="bt-input" type="number" min="1" max="65535" :disabled="takeoverModal.busy" />
        </label>
        <label class="bt-field">
          <span class="bt-field__label">试连验证节点（可选）</span>
          <select v-model="takeoverModal.canaryId" class="bt-select" :disabled="takeoverModal.busy">
            <option :value="0">自动挑选</option>
            <option v-for="p in canaryCandidates" :key="p.id" :value="p.server_id">{{ p.name }}</option>
          </select>
        </label>
        <AsyncProgress v-if="takeoverModal.busy" :active="takeoverModal.busy" title="正在启动中心身份迁移接管任务" />
        <div v-if="takeoverModal.error" class="bt-alert bt-alert--error">{{ takeoverModal.error }}</div>
      </div>
      <template #footer>
        <button class="bt-btn bt-btn--ghost" type="button" :disabled="takeoverModal?.busy" @click="takeoverModal = null">取消</button>
        <button class="bt-btn bt-btn--primary" type="button" :disabled="takeoverModal?.busy || !takeoverModal?.targetId" @click="runTakeover">
          {{ takeoverModal?.busy ? '启动中…' : '开始接管' }}
        </button>
      </template>
    </AppModal>

    <!-- 新增设备 -->
    <AppModal
      :open="!!deviceModal"
      size="sm"
      title="添加终端设备"
      :closable="!deviceModal?.busy"
      :dirty="!!(deviceModal && deviceModal.name && deviceModal.name.trim())"
      @close="deviceModal = null"
    >
      <div v-if="deviceModal" class="bt-form-stack">
        <label class="bt-field">
          <span class="bt-field__label">设备名称</span>
          <input v-model="deviceModal.name" class="bt-input" placeholder="如 MacBook Pro / iPhone" :disabled="deviceModal.busy" @keyup.enter="createDevice" />
        </label>
        <p class="bt-modal__desc">面板会生成独立密钥并热下发到全部中心，创建后立即弹出扫码二维码。</p>
        <AsyncProgress v-if="deviceModal.busy" :active="deviceModal.busy" title="正在生成独立密钥并下发至全部中心" />
        <div v-if="deviceModal.error" class="bt-alert bt-alert--error">{{ deviceModal.error }}</div>
      </div>
      <template #footer>
        <button class="bt-btn bt-btn--ghost" type="button" :disabled="deviceModal?.busy" @click="deviceModal = null">取消</button>
        <button
          class="bt-btn bt-btn--primary"
          type="button"
          :disabled="deviceModal?.busy || !(deviceModal?.name || '').trim()"
          @click="createDevice"
        >
          {{ deviceModal?.busy ? '创建中…' : '创建并出码' }}
        </button>
      </template>
    </AppModal>

    <!-- 凭证 / 二维码弹窗 -->
    <AppModal :open="!!confModal" :title="`设备凭证 · ${confModal?.peer?.name || ''}`" @close="confModal = null">
      <div v-if="confModal" class="bt-form-stack" style="align-items: center">
        <div v-if="hubs.length > 1" class="ws-tabs">
          <button
            v-for="h in hubs"
            :key="h.server_id"
            type="button"
            class="ws-tab"
            :class="{ 'is-active': confModal.hubId === h.server_id }"
            @click="openConf({ peer: confModal.peer, hubId: h.server_id })"
          >
            {{ h.is_active ? 'A·现役' : 'B·备援' }} ({{ h.name }})
          </button>
        </div>
        <div v-if="confModal.loading" class="bt-text-muted" style="padding: 24px">正在生成加密配置…</div>
        <div v-else-if="confModal.error" class="bt-alert bt-alert--error" style="width:100%">{{ confModal.error }}</div>
        <template v-else>
          <img :src="confModal.dataUrl" alt="WireGuard 配置二维码" style="width:220px;height:220px;border-radius:12px;background:#fff;padding:8px" />
          <textarea class="bt-textarea mono" readonly :value="confModal.conf" rows="8" style="width:100%;font-size:12px" />
        </template>
      </div>
      <template v-if="confModal && !confModal.loading && !confModal.error" #footer>
        <button class="bt-btn bt-btn--ghost" type="button" @click="copyConf">
          <AppIcon name="copy" />复制配置
        </button>
        <button class="bt-btn bt-btn--primary" type="button" @click="downloadConf">
          <AppIcon name="download" />下载 .conf
        </button>
      </template>
    </AppModal>

    <MeshAssetsModal
      :open="assetModalOpen"
      :assets="admin.assets"
      :loading="admin.assetsLoading"
      :server-peers="serverPeers"
      :busy="assetModalState.busy"
      :error="assetModalState.error"
      :probe="assetModalState.probe"
      @close="assetModalOpen = false"
      @save="saveAsset"
      @probe="probeAsset"
      @fetch="fetchAsset"
      @push="pushAsset"
      @delete="removeAsset"
    />

    <MeshTaskModal
      :open="!!taskState"
      :task-id="taskState?.id || 0"
      :task="taskState?.task"
      :error="taskState?.error || ''"
      @close="closeTask"
    />

    <ConfirmDialog
      :open="!!provisionConfirm"
      :title="`配置为中心 · ${provisionConfirm?.name || ''}`"
      message="面板将自动安装 wireguard-tools、备份旧配置、下发全量 peer 并放行防火墙启动接口。确认执行？"
      confirm-text="开始配置"
      :busy="provisioning"
      @cancel="provisionConfirm = null"
      @confirm="doProvision"
    />

    <ConfirmDialog
      :open="!!reissueConfirm"
      :title="`重新签发凭证 · ${reissueConfirm?.name || ''}`"
      message="将为此导入设备签发面板托管私钥并同步替换全部中心公钥，设备需重新扫码。确认继续？"
      confirm-text="重新签发"
      :danger="true"
      :busy="reissuing"
      @cancel="reissueConfirm = null"
      @confirm="doReissue"
    />

    <ConfirmDialog
      :open="!!confirmDelete"
      :title="`移出成员 · ${confirmDelete?.name || ''}`"
      :message="`将从中心移除 ${confirmDelete?.wg_ip || ''} 并下线其隧道接口，确认执行？`"
      confirm-text="移出网络"
      :danger="true"
      :busy="deleting"
      @cancel="confirmDelete = null"
      @confirm="doDelete"
    />
  </div>
</template>
