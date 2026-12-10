<!-- ============================================================
     管理端专属：SSH 只读安全巡检与告警推送渠道模板
     - 专注暴破拦截观测、异常成功登录审计、sshd MaxStartups 阻塞识别
     - 纯只读巡检汇报（不擅自修改目标防火墙 / Fail2ban / 进程）
     - 推送渠道默认留空，作为可加密保存的预留模板
     ============================================================ -->
<script setup>
import { computed, onMounted, ref } from 'vue'
import AppIcon from '../../components/AppIcon.vue'
import AppModal from '../../components/ui/AppModal.vue'
import AsyncProgress from '../../components/ui/AsyncProgress.vue'
import ConfirmDialog from '../../components/ui/ConfirmDialog.vue'
import StateEmpty from '../../components/ui/StateEmpty.vue'
import StateError from '../../components/ui/StateError.vue'
import StateSkeleton from '../../components/ui/StateSkeleton.vue'
import StatusBadge from '../../components/ui/StatusBadge.vue'
import { adminClient, agoFromTs } from '../../api/admin'
import { useUiStore } from '../../stores/ui'
import { snapshotJson } from '../../composables/useDraft'

const ui = useUiStore()

const loading = ref(true)
const error = ref('')
const overview = ref(null)
const patrolBusy = ref(false)
const patrolSrvId = ref(0)
const wsTab = ref('alerts') // alerts | nodes | policy | notify

// 策略模板编辑态
const policyForm = ref(null)
const policyOrigSnap = ref('')
const policySaving = ref(false)

// 推送渠道弹窗
const chModal = ref(null)
const chOrigSnap = ref('')
const chDeleteTarget = ref(null)
const chDeleting = ref(false)

const summary = computed(() => overview.value?.summary || { total: 0, inspected: 0, ok_count: 0, open_alerts: 0, high_alerts: 0, fail_total: 0, pw_exposed: 0 })
const nodes = computed(() => overview.value?.nodes || [])
const alerts = computed(() => overview.value?.alerts || [])
const channels = computed(() => overview.value?.channels || [])

const openAlertsCount = computed(() => alerts.value.filter((a) => a.status === 'open').length)

const policyDirty = computed(() => {
  if (!policyForm.value || !policyOrigSnap.value) return false
  return snapshotJson(policyForm.value) !== policyOrigSnap.value
})

const policyValid = computed(() => {
  const f = policyForm.value
  if (!f) return false
  return (
    Number(f.sec_interval_s) >= 60 &&
    Number(f.sec_interval_s) <= 3600 &&
    Number(f.sec_ssh_window_m) >= 1 &&
    Number(f.sec_ssh_window_m) <= 1440 &&
    Number(f.sec_ssh_fail_threshold) >= 3
  )
})

const chDirty = computed(() => {
  if (!chModal.value || !chOrigSnap.value) return false
  return (
    snapshotJson({
      name: chModal.value.name,
      kind: chModal.value.kind,
      enabled: chModal.value.enabled,
      target: chModal.value.target,
      secret: chModal.value.secret,
      events: chModal.value.events,
    }) !== chOrigSnap.value
  )
})

async function load() {
  error.value = ''
  loading.value = !overview.value
  try {
    const res = await adminClient.secOverview()
    overview.value = res
    if (!policyDirty.value && res?.policy) {
      policyForm.value = { ...res.policy }
      policyOrigSnap.value = snapshotJson(policyForm.value)
    }
  } catch (e) {
    error.value = e?.message || '安全巡检数据加载失败'
  } finally {
    loading.value = false
  }
}

async function runPatrol(serverId = 0) {
  if (patrolBusy.value) return
  patrolBusy.value = true
  patrolSrvId.value = serverId
  try {
    await ui.withTask(
      serverId ? '执行单机只读安全巡检' : '执行全网安全巡检',
      () => adminClient.secRunPatrol(serverId),
      '正在轻量核查各服务器的登录异常与防护状态…',
    )
    await load()
    ui.notify('安全巡检已完成', { tone: 'success' })
  } catch (e) {
    ui.notify(e?.message || '安全巡检失败', { tone: 'error' })
  } finally {
    patrolBusy.value = false
    patrolSrvId.value = 0
  }
}

async function savePolicy() {
  if (!policyForm.value || !policyDirty.value || !policyValid.value) return
  policySaving.value = true
  try {
    await ui.withTask('保存安全巡检策略', () => adminClient.secSavePolicy(policyForm.value))
    policyOrigSnap.value = snapshotJson(policyForm.value)
    ui.notify('安全巡检策略已更新', { tone: 'success' })
    await load()
  } catch (e) {
    ui.notify(e?.message || '保存失败', { tone: 'error' })
  } finally {
    policySaving.value = false
  }
}

function resetPolicy() {
  if (!policyOrigSnap.value) return
  policyForm.value = JSON.parse(policyOrigSnap.value)
}

async function ackAlert(al) {
  try {
    await adminClient.secAckAlert(al.id)
    ui.notify('已标记为已知晓', { tone: 'success' })
    await load()
  } catch (e) {
    ui.notify(e?.message || '操作失败', { tone: 'error' })
  }
}

async function resolveAlert(al) {
  try {
    await adminClient.secResolveAlert(al.id)
    ui.notify('已关闭该告警条目', { tone: 'success' })
    await load()
  } catch (e) {
    ui.notify(e?.message || '操作失败', { tone: 'error' })
  }
}

const CHANNEL_KINDS = [
  { value: 'webhook', label: '自定义通知网址', placeholder: '填写接收通知的网址（暂未确定可留空）' },
  { value: 'telegram', label: 'Telegram 机器人', placeholder: '填写机器人令牌或会话编号（暂未确定可留空）' },
  { value: 'wecom', label: '企业微信群通知', placeholder: '填写群机器人接收网址（暂未确定可留空）' },
  { value: 'dingtalk', label: '钉钉群通知', placeholder: '填写群机器人接收网址（暂未确定可留空）' },
  { value: 'email', label: '邮件通知', placeholder: '填写收件人邮箱或发信配置（暂未确定可留空）' },
]

const EVENT_OPTS = [
  { key: 'ssh_bruteforce', label: '高频密码尝试拦截' },
  { key: 'ssh_unknown_login', label: '非常用来源成功登录' },
  { key: 'ssh_maxstartups', label: '连接握手拥塞丢弃' },
  { key: 'ssh_pw_exposed', label: '开启公网密码直登风险' },
]

function targetLabel(tgt) {
  switch (tgt) {
    case 'MaxStartups': return '并发连接队列'
    case 'PasswordAuthentication': return '密码登录保护'
    case 'sshd': return '登录认证'
    default: return tgt || '登录安全'
  }
}

function loginMethodLabel(m) {
  switch (m) {
    case 'password': return '密码登录'
    case 'publickey': return '密钥登录'
    case 'wtmp': return '历史会话'
    default: return m || '未知'
  }
}

function openCreateChannel(kind = 'webhook') {
  const meta = CHANNEL_KINDS.find((x) => x.value === kind) || CHANNEL_KINDS[0]
  const base = {
    id: 0,
    name: `${meta.label}模板`,
    kind,
    enabled: false,
    target: '',
    secret: '',
    events: ['ssh_bruteforce', 'ssh_unknown_login', 'ssh_maxstartups'],
    busy: false,
    error: '',
  }
  chOrigSnap.value = snapshotJson({
    name: base.name,
    kind: base.kind,
    enabled: base.enabled,
    target: base.target,
    secret: base.secret,
    events: base.events,
  })
  chModal.value = base
}

function openEditChannel(ch) {
  const base = {
    id: ch.id,
    name: ch.name,
    kind: ch.kind,
    enabled: !!ch.enabled,
    target: '',
    secret: '',
    events: [...(ch.events || [])],
    busy: false,
    error: '',
    maskHint: ch.config_mask,
  }
  chOrigSnap.value = snapshotJson({
    name: base.name,
    kind: base.kind,
    enabled: base.enabled,
    target: base.target,
    secret: base.secret,
    events: base.events,
  })
  chModal.value = base
}

async function submitChannel() {
  const m = chModal.value
  if (!m || !m.name.trim()) return
  m.busy = true
  m.error = ''
  const payload = {
    name: m.name.trim(),
    kind: m.kind,
    enabled: m.enabled,
    target: m.target,
    secret: m.secret,
    events: m.events,
  }
  try {
    if (m.id) await adminClient.notifyUpdate(m.id, payload)
    else await adminClient.notifyCreate(payload)
    chModal.value = null
    ui.notify('推送渠道模板已保存', { tone: 'success' })
    await load()
  } catch (e) {
    m.error = e?.message || '保存失败'
  } finally {
    if (chModal.value) chModal.value.busy = false
  }
}

async function doDeleteChannel() {
  if (!chDeleteTarget.value) return
  chDeleting.value = true
  try {
    await adminClient.notifyDelete(chDeleteTarget.value.id)
    chDeleteTarget.value = null
    ui.notify('推送模板已移除', { tone: 'success' })
    await load()
  } catch (e) {
    ui.notify(e?.message || '移除失败', { tone: 'error' })
  } finally {
    chDeleting.value = false
  }
}

function ruleTitle(rule) {
  switch (rule) {
    case 'ssh_bruteforce': return 'SSH 暴力破解'
    case 'ssh_unknown_login': return '可疑来源成功登录'
    case 'ssh_maxstartups': return 'SSH 并发拥塞丢弃'
    case 'ssh_pw_exposed': return '密码登录暴露面风险'
    default: return rule
  }
}

function sevMeta(sev) {
  switch (sev) {
    case 'critical': return { tone: 'danger', label: '严重' }
    case 'high': return { tone: 'danger', label: '高危' }
    case 'medium': return { tone: 'warn', label: '中危' }
    default: return { tone: 'info', label: '提示' }
  }
}

function alertStatusMeta(s) {
  switch (s) {
    case 'open': return { tone: 'danger', label: '活跃告警', pulse: true }
    case 'ack': return { tone: 'warn', label: '已确认', pulse: false }
    default: return { tone: 'success', label: '已恢复/关闭', pulse: false }
  }
}

function channelKindLabel(k) {
  return CHANNEL_KINDS.find((x) => x.value === k)?.label || k
}

onMounted(load)
</script>

<template>
  <div>
    <div class="page-head">
      <div>
        <h1>安全巡检</h1>
        <p class="page-head__desc">集中监测密码爆破、异常登录与端口暴露风险 · 仅记录提醒，不自动修改服务器配置</p>
      </div>
      <div class="page-head__actions">
        <button class="bt-btn bt-btn--ghost bt-btn--sm" type="button" :disabled="loading || patrolBusy" @click="load">
          <AppIcon name="refresh" :class="{ 'is-spin': loading }" />刷新数据
        </button>
        <button class="bt-btn bt-btn--primary bt-btn--sm" type="button" :disabled="patrolBusy" @click="runPatrol(0)">
          <AppIcon name="shield" :class="{ 'is-spin': patrolBusy && !patrolSrvId }" />
          {{ patrolBusy && !patrolSrvId ? '巡检中…' : '立即巡检全部节点' }}
        </button>
      </div>
    </div>

    <AsyncProgress
      v-if="patrolBusy"
      :active="patrolBusy"
      :title="patrolSrvId ? '正在对该服务器执行安全巡检' : '正在对全部在线启用服务器执行安全巡检'"
      stage="正在轻量核查登录记录与防护状态，不影响服务器正常运行…"
      style="margin-bottom: 14px"
    />

    <StateError v-if="error" style="margin-bottom: 14px" :message="error" @retry="load" />
    <StateSkeleton v-else-if="loading && !overview" :rows="5" />

    <template v-else-if="overview">
      <!-- 顶部统计卡 -->
      <section class="kpi-strip tnum" style="margin-bottom: 16px">
        <article class="kpi-card kpi-card--brand">
          <div class="kpi-card__label"><AppIcon name="shield" />巡检节点覆盖</div>
          <div class="kpi-card__value">{{ summary.ok_count }}<span class="unit"> / {{ summary.total }}</span></div>
          <div class="kpi-card__sub">已完成安全检查的服务器数量</div>
        </article>
        <article class="kpi-card" :class="summary.open_alerts ? 'kpi-card--danger' : 'kpi-card--success'">
          <div class="kpi-card__label"><AppIcon name="warn" />活跃安全告警</div>
          <div class="kpi-card__value">{{ summary.open_alerts }}</div>
          <div class="kpi-card__sub">{{ summary.high_alerts ? `含 ${summary.high_alerts} 条高危 / 严重条目` : '当前未检测到紧急风险' }}</div>
        </article>
        <article class="kpi-card kpi-card--violet">
          <div class="kpi-card__label"><AppIcon name="pulse" />近期失败认证</div>
          <div class="kpi-card__value">{{ summary.fail_total }}</div>
          <div class="kpi-card__sub">最近窗口内累计失败登录尝试</div>
        </article>
        <article class="kpi-card" :class="summary.pw_exposed ? 'kpi-card--warn' : 'kpi-card--success'">
          <div class="kpi-card__label"><AppIcon name="key" />密码暴露风险节点</div>
          <div class="kpi-card__value">{{ summary.pw_exposed }}</div>
          <div class="kpi-card__sub">{{ summary.pw_exposed ? '允许密码直登且未见防护启用' : '公网节点已收敛或具备防护' }}</div>
        </article>
      </section>

      <!-- 工作区分栏 -->
      <div style="display:flex;align-items:center;justify-content:space-between;flex-wrap:wrap;gap:12px;margin-bottom:14px">
        <div class="ws-tabs" role="tablist">
          <button type="button" class="ws-tab" :class="{ 'is-active': wsTab === 'alerts' }" @click="wsTab = 'alerts'">
            告警事件 ({{ openAlertsCount }} 活跃 / {{ alerts.length }})
          </button>
          <button type="button" class="ws-tab" :class="{ 'is-active': wsTab === 'nodes' }" @click="wsTab = 'nodes'">
            服务器安全状态 ({{ nodes.length }})
          </button>
          <button type="button" class="ws-tab" :class="{ 'is-active': wsTab === 'policy' }" @click="wsTab = 'policy'">
            巡检规则设置
          </button>
          <button type="button" class="ws-tab" :class="{ 'is-active': wsTab === 'notify' }" @click="wsTab = 'notify'">
            通知推送预留 ({{ channels.length }})
          </button>
        </div>
      </div>

      <!-- TAB 1: 安全告警列表 -->
      <section v-if="wsTab === 'alerts'" class="bt-card">
        <div class="bt-card__head">
          <div class="bt-card__title">安全告警记录</div>
          <span class="bt-hint">爆破停止或防护加固后，对应活跃告警会在下次巡检自动转为已恢复</span>
        </div>
        <div class="bt-card__body">
          <StateEmpty
            v-if="!alerts.length"
            title="暂无安全告警记录"
            desc="当前各托管节点在巡检窗口内未触发爆破、异常登录或握手拥塞告警"
            icon="shield"
          />
          <div v-else class="sec-alert-list">
            <article v-for="al in alerts" :key="al.id" class="sec-alert-item" :class="`is-${al.status}`">
              <div class="sec-alert-item__top">
                <div class="sec-alert-item__title">
                  <StatusBadge :tone="sevMeta(al.severity).tone" :label="sevMeta(al.severity).label" :dot="false" />
                  <strong>{{ al.server_name || `#${al.server_id}` }}</strong>
                  <span>·</span>
                  <span>{{ ruleTitle(al.rule) }}</span>
                  <span class="bt-tag bt-tag--outline">{{ targetLabel(al.target) }}</span>
                </div>
                <div class="sec-alert-item__meta">
                  <StatusBadge :tone="alertStatusMeta(al.status).tone" :label="alertStatusMeta(al.status).label" :pulse="alertStatusMeta(al.status).pulse" />
                  <span class="bt-hint tnum">出现 {{ al.count }} 次 · {{ agoFromTs(al.last_seen) }}</span>
                </div>
              </div>
              <p class="sec-alert-item__desc">{{ al.detail }}</p>
              <div v-if="al.evidence?.length" class="sec-evidence mono">
                <div v-for="(line, i) in al.evidence.slice(0, 4)" :key="i">{{ line }}</div>
              </div>
              <div v-if="al.status !== 'resolved'" class="sec-alert-item__actions">
                <button
                  v-if="al.status === 'open'"
                  type="button"
                  class="bt-btn bt-btn--default bt-btn--sm"
                  @click="ackAlert(al)"
                >
                  标记已知晓
                </button>
                <button type="button" class="bt-btn bt-btn--ghost bt-btn--sm" @click="resolveAlert(al)">
                  手动关闭
                </button>
              </div>
            </article>
          </div>
        </div>
      </section>

      <!-- TAB 2: 节点安全基线与登录审计 -->
      <section v-else-if="wsTab === 'nodes'" class="sec-nodes-grid">
        <article v-for="n in nodes" :key="n.server_id" class="bt-card sec-node-card">
          <div class="bt-card__head">
            <div style="display:flex;align-items:center;gap:8px;min-width:0;flex-wrap:wrap">
              <strong style="font-size:15px">{{ n.name }}</strong>
              <span v-if="n.is_self" class="bt-tag bt-tag--info">本机</span>
              <span v-else-if="n.region" class="bt-tag bt-tag--outline">{{ n.region }}</span>
              <StatusBadge
                :tone="!n.has_data ? 'muted' : n.ok ? 'success' : 'danger'"
                :label="!n.has_data ? '待巡检' : n.ok ? '巡检可达' : '连接异常'"
                :pulse="n.ok"
              />
            </div>
            <button
              type="button"
              class="bt-btn bt-btn--ghost bt-btn--sm"
              :disabled="!n.enabled || patrolBusy"
              @click="runPatrol(n.server_id)"
            >
              <AppIcon name="refresh" :class="{ 'is-spin': patrolBusy && patrolSrvId === n.server_id }" />
              {{ patrolBusy && patrolSrvId === n.server_id ? '巡检中…' : '单机巡检' }}
            </button>
          </div>

          <div class="bt-card__body bt-form-stack">
            <div v-if="n.has_data && !n.ok" class="bt-alert bt-alert--error">
              <AppIcon name="warn" />{{ n.err || 'SSH 巡检失败' }}
            </div>

            <div v-if="n.has_data && n.ok" class="sec-kv-row tnum">
              <div class="sec-kv">
                <span>SSH 端口</span>
                <strong class="mono">:{{ n.ssh_port || 22 }}</strong>
              </div>
              <div class="sec-kv">
                <span>密码认证</span>
                <strong :class="n.pw_auth === 'yes' && !n.is_self ? 'bt-text-warn' : 'bt-text-ok'">
                  {{ n.pw_auth === 'no' ? '已关闭（仅密钥）' : n.pw_auth === 'yes' ? '开启中' : '未知' }}
                </strong>
              </div>
              <div class="sec-kv">
                <span>防爆破保护</span>
                <strong :class="n.fail2ban_active === 'active' ? 'bt-text-ok' : 'bt-text-muted'">
                  {{ n.fail2ban_active === 'active' ? `运行中（已封禁 ${n.fail2ban_banned} 个）` : '未启用' }}
                </strong>
              </div>
              <div class="sec-kv">
                <span>近期失败 / 限流</span>
                <strong :class="n.fail_count >= 20 || n.maxstartups_drops > 0 ? 'bt-text-danger' : ''">
                  {{ n.fail_count }} 次 / {{ n.maxstartups_drops }} 丢包
                </strong>
              </div>
            </div>

            <div v-if="n.top_ips?.length">
              <div class="bt-field__label" style="margin-bottom:6px">高频尝试来源 IP（只读统计）</div>
              <div style="display:flex;gap:6px;flex-wrap:wrap">
                <span v-for="ip in n.top_ips" :key="ip.ip" class="bt-tag bt-tag--danger mono">
                  {{ ip.ip }} · {{ ip.count }}次{{ ip.region ? ` (${ip.region})` : '' }}
                </span>
              </div>
            </div>

            <div v-if="n.recent_logins?.length">
              <div class="bt-field__label" style="margin-bottom:6px">最近成功登录记录</div>
              <div class="sec-login-list mono">
                <div
                  v-for="(ev, idx) in n.recent_logins.slice().reverse()"
                  :key="idx"
                  class="sec-login-row"
                  :class="{ 'is-untrusted': ev.untrusted }"
                >
                  <span>{{ ev.time || '—' }}</span>
                  <span><strong>{{ ev.user }}</strong></span>
                  <span>{{ ev.ip }}{{ ev.region ? ` (${ev.region})` : '' }}</span>
                  <span class="bt-tag" :class="ev.method === 'password' ? 'bt-tag--warning' : 'bt-tag--outline'">
                    {{ loginMethodLabel(ev.method) }}
                  </span>
                </div>
              </div>
            </div>

            <div v-if="n.checked_at" class="bt-hint tnum">最近检查于 {{ agoFromTs(n.checked_at) }}</div>
          </div>
        </article>
      </section>

      <!-- TAB 3: 巡检模板与异常登录策略 -->
      <section v-else-if="wsTab === 'policy'" class="bt-card">
        <div class="bt-card__head">
          <div class="bt-card__title">安全巡检规则</div>
          <span class="bt-hint">重点关注暴力破解与异常登录提醒；后台保持低开销轻量检查，不影响服务器正常运行</span>
        </div>
        <div v-if="policyForm" class="bt-card__body bt-form-stack">
          <div class="bt-form-grid">
            <label class="bt-check span-2">
              <input v-model="policyForm.sec_enabled" type="checkbox" :disabled="policySaving" />
              <span>开启后台定时安全巡检</span>
            </label>

            <label class="bt-field">
              <span class="bt-field__label">巡检周期（秒）</span>
              <input v-model.number="policyForm.sec_interval_s" class="bt-input tnum" type="number" min="60" max="3600" :disabled="policySaving" />
              <span class="bt-hint">推荐 120 秒（最小 60 秒，兼顾及时发现异常与服务器零负担）</span>
            </label>

            <label class="bt-field">
              <span class="bt-field__label">失败尝试告警阈值（次）</span>
              <input v-model.number="policyForm.sec_ssh_fail_threshold" class="bt-input tnum" type="number" min="3" max="10000" :disabled="policySaving" />
              <span class="bt-hint">单台服务器近期失败尝试达到此次数时产生告警</span>
            </label>

            <label class="bt-check span-2">
              <input v-model="policyForm.sec_monitor_unknown_login" type="checkbox" :disabled="policySaving" />
              <span>监测异常成功登录（发现公网密码登录或白名单外来源成功连入时发出提醒）</span>
            </label>

            <label class="bt-field span-2">
              <span class="bt-field__label">常用管理 IP 白名单</span>
              <textarea
                v-model="policyForm.sec_trusted_ips"
                class="bt-textarea mono"
                rows="3"
                placeholder="支持单个 IP 或网段，用换行或逗号分隔（如：10.66.66.0/24, 192.0.2.10）&#10;（系统默认已信任控制台所在机器与私密组网内部节点）"
                :disabled="policySaving"
              />
            </label>
          </div>

          <div style="display:flex;justify-content:flex-end;gap:10px;flex-wrap:wrap">
            <button type="button" class="bt-btn bt-btn--ghost" :disabled="!policyDirty || policySaving" @click="resetPolicy">
              还原修改
            </button>
            <button type="button" class="bt-btn bt-btn--primary" :disabled="!policyDirty || !policyValid || policySaving" @click="savePolicy">
              {{ policySaving ? '保存中…' : !policyDirty ? '已是最新' : '保存巡检策略' }}
            </button>
          </div>
        </div>
      </section>

      <!-- TAB 4: 推送渠道预留模板 -->
      <section v-else-if="wsTab === 'notify'" class="bt-card">
        <div class="bt-card__head">
          <div>
            <div class="bt-card__title">告警通知渠道</div>
            <p class="bt-hint" style="margin-top:4px">当前暂保持预留待配置状态，所填通知密钥会全程加密保存，选好推送方式后随时开启即可</p>
          </div>
          <button type="button" class="bt-btn bt-btn--primary bt-btn--sm" @click="openCreateChannel('webhook')">
            <AppIcon name="plus" />添加通知渠道
          </button>
        </div>
        <div class="bt-card__body bt-form-stack">
          <div class="sec-presets">
            <button
              v-for="k in CHANNEL_KINDS"
              :key="k.value"
              type="button"
              class="bt-btn bt-btn--default bt-btn--sm"
              @click="openCreateChannel(k.value)"
            >
              <AppIcon name="plus" />{{ k.label }}
            </button>
          </div>

          <StateEmpty
            v-if="!channels.length"
            title="暂未绑定告警通知渠道"
            desc="当前所有异常都会集中在巡检看板中展示；后续确定使用企业微信、钉钉、Telegram、邮件或自定义地址时可随时添加"
            icon="info"
          />

          <div v-else class="sec-alert-list">
            <div v-for="ch in channels" :key="ch.id" class="sec-alert-item">
              <div class="sec-alert-item__top">
                <div class="sec-alert-item__title">
                  <strong>{{ ch.name }}</strong>
                  <span class="bt-tag bt-tag--outline">{{ channelKindLabel(ch.kind) }}</span>
                  <StatusBadge :tone="ch.enabled ? 'success' : 'muted'" :label="ch.enabled ? '已启用' : '暂未启用'" :dot="false" />
                </div>
                <div style="display:flex;gap:8px;flex-wrap:wrap">
                  <button type="button" class="bt-btn bt-btn--ghost bt-btn--sm" @click="openEditChannel(ch)">编辑</button>
                  <button type="button" class="bt-btn bt-btn--ghost bt-btn--sm bt-text-danger" @click="chDeleteTarget = ch">删除</button>
                </div>
              </div>
              <div class="bt-hint mono" style="margin-top:6px">接收地址：{{ ch.config_mask || '暂未填写（待设置）' }}</div>
            </div>
          </div>
        </div>
      </section>
    </template>

    <!-- 推送渠道预留编辑弹窗 -->
    <AppModal
      :open="!!chModal"
      :title="chModal?.id ? '编辑通知渠道' : '添加通知渠道'"
      :closable="!chModal?.busy"
      :dirty="chDirty"
      @close="chModal = null"
    >
      <div v-if="chModal" class="bt-form-stack">
        <div class="bt-form-grid">
          <label class="bt-field">
            <span class="bt-field__label">渠道名称 <span class="bt-text-danger">*</span></span>
            <input v-model="chModal.name" class="bt-input" placeholder="如 主力运维群通知" :disabled="chModal.busy" />
          </label>
          <label class="bt-field">
            <span class="bt-field__label">通道类型</span>
            <select v-model="chModal.kind" class="bt-select" :disabled="chModal.busy">
              <option v-for="k in CHANNEL_KINDS" :key="k.value" :value="k.value">{{ k.label }}</option>
            </select>
          </label>
        </div>

        <label class="bt-field">
          <span class="bt-field__label">接收地址 / 机器人密钥（暂未确定可留空）</span>
          <input
            v-model="chModal.target"
            class="bt-input"
            :placeholder="CHANNEL_KINDS.find((x) => x.value === chModal.kind)?.placeholder || '可暂时留空'"
            :disabled="chModal.busy"
          />
          <span v-if="chModal.maskHint" class="bt-hint">当前已存：{{ chModal.maskHint }}（留空表示保持不变）</span>
        </label>

        <label class="bt-field">
          <span class="bt-field__label">安全校验密钥（可选，全程加密保存）</span>
          <input v-model="chModal.secret" class="bt-input" type="password" placeholder="可暂时留空" :disabled="chModal.busy" />
        </label>

        <div class="bt-field">
          <span class="bt-field__label">需要推送的告警类型</span>
          <div style="display:flex;flex-wrap:wrap;gap:8px 14px">
            <label v-for="ev in EVENT_OPTS" :key="ev.key" class="bt-check">
              <input v-model="chModal.events" type="checkbox" :value="ev.key" :disabled="chModal.busy" />
              <span>{{ ev.label }}</span>
            </label>
          </div>
        </div>

        <label class="bt-check">
          <input v-model="chModal.enabled" type="checkbox" :disabled="chModal.busy || (!chModal.target.trim() && !chModal.maskHint)" />
          <span>填写接收地址后立即启用推送（留空保存时默认保持停用状态）</span>
        </label>

        <div v-if="chModal.error" class="bt-alert bt-alert--error">{{ chModal.error }}</div>
      </div>
      <template #footer>
        <button type="button" class="bt-btn bt-btn--ghost" :disabled="chModal?.busy" @click="chModal = null">取消</button>
        <button
          type="button"
          class="bt-btn bt-btn--primary"
          :disabled="chModal?.busy || !(chModal?.name || '').trim()"
          @click="submitChannel"
        >
          {{ chModal?.busy ? '保存中…' : '保存设置' }}
        </button>
      </template>
    </AppModal>

    <ConfirmDialog
      :open="!!chDeleteTarget"
      title="移除推送模板"
      :message="`确定删除推送渠道模板「${chDeleteTarget?.name || ''}」？`"
      confirm-text="确认删除"
      :danger="true"
      :busy="chDeleting"
      @cancel="chDeleteTarget = null"
      @confirm="doDeleteChannel"
    />
  </div>
</template>

<style scoped>
.sec-nodes-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(440px, 100%), 1fr));
  gap: var(--bt-space-4);
}

.sec-kv-row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
}

@media (max-width: 560px) {
  .sec-kv-row {
    grid-template-columns: 1fr;
  }
}

.sec-kv {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 7px 10px;
  border-radius: var(--bt-radius-sm);
  background: var(--bt-bg-subtle);
  font-size: var(--bt-font-xs);
}

.sec-kv span {
  color: var(--bt-text-3);
}

.sec-alert-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.sec-alert-item {
  padding: 12px 14px;
  border-radius: var(--bt-radius-md);
  border: 1px solid var(--bt-border);
  background: var(--bt-bg-subtle);
}

.sec-alert-item.is-resolved {
  opacity: 0.72;
}

.sec-alert-item__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.sec-alert-item__title {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  min-width: 0;
}

.sec-alert-item__meta {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.sec-alert-item__desc {
  margin: 8px 0 0;
  font-size: var(--bt-font-sm);
  color: var(--bt-text-2);
}

.sec-evidence {
  margin-top: 8px;
  padding: 8px 10px;
  border-radius: var(--bt-radius-xs);
  background: var(--bt-bg-input);
  border: 1px solid var(--bt-hairline);
  font-size: 12px;
  line-height: 1.55;
  color: var(--bt-text-2);
}

.sec-alert-item__actions {
  margin-top: 10px;
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.sec-login-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.sec-login-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
  padding: 6px 8px;
  border-radius: var(--bt-radius-xs);
  background: var(--bt-bg-subtle);
  font-size: 12px;
}

.sec-login-row.is-untrusted {
  background: var(--bt-danger-100);
}

.sec-presets {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
</style>
