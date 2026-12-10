<!-- ============================================================
     内网穿透工作台 · 弹窗与日志抽屉集合
     统一复用 AppModal / AppDrawer / StatusBadge / AsyncProgress
     ============================================================ -->
<script setup>
import { computed } from 'vue'
import AppModal from '../ui/AppModal.vue'
import AppDrawer from '../ui/AppDrawer.vue'
import AsyncProgress from '../ui/AsyncProgress.vue'
import StatusBadge from '../ui/StatusBadge.vue'
import StateSkeleton from '../ui/StateSkeleton.vue'
import AppIcon from '../AppIcon.vue'
import { useUiStore } from '../../stores/ui'

const props = defineProps({
  platforms: { type: Array, default: () => [] },
  allTunnels: { type: Array, default: () => [] },
  deployByTunnel: { type: Object, default: () => ({}) },
  deployServers: { type: Array, default: () => [] },
  deployTakenIds: { type: Array, default: () => [] },
  subTTLs: { type: Array, default: () => [] },
  subDomains: { type: Array, default: () => [] },

  bindModal: { type: Object, default: null },
  cfHelpModal: { type: Boolean, default: false },
  deviceModal: { type: Object, default: null },
  tunnelModal: { type: Object, default: null },
  migrateModal: { type: Object, default: null },
  lockModal: { type: Object, default: null },
  subModal: { type: Object, default: null },
  deployModal: { type: Object, default: null },
  deployLogs: { type: Object, default: null },
})

const emit = defineEmits([
  'close',
  'close-cf-help',
  'open-cf-help',
  'submit-bind',
  'platform-change-tunnel',
  'submit-tunnel',
  'discard-tunnel-draft',
  'submit-migrate',
  'submit-lock',
  'submit-sub',
  'deploy-platform-change',
  'probe-docker',
  'submit-deploy',
  'discard-deploy-draft',
])

const ui = useUiStore()

const tunnelKind = computed(() => {
  const m = props.tunnelModal
  if (!m) return ''
  return props.platforms.find((p) => p.id === m.platformId)?.kind || ''
})
const isChml = computed(() => tunnelKind.value === 'chmlfrp')
const isCf = computed(() => tunnelKind.value === 'cloudflared')

const tunnelCanSubmit = computed(() => {
  const m = props.tunnelModal
  if (!m || m.busy) return false
  if (!(m.name || '').trim() || !Number(m.localPort)) return false
  if (m.mode === 'create' && !isCf.value && !m.nodeId) return false
  return true
})

const subCanSubmit = computed(() => {
  const m = props.subModal
  if (!m || m.busy) return false
  return !!(m.domain && (m.record || '').trim() && (m.target || '').trim())
})

const deployTunnelPool = computed(() => {
  const pid = props.deployModal?.platformId
  if (!pid) return []
  return props.allTunnels.filter((t) => t.platform_id === pid)
})

function deployTunnelTaken(t) {
  const d = props.deployByTunnel[t.id]
  return !!d && d.id !== (props.deployModal?.editId || 0)
}

function sshReady(s) {
  return !!(s?.ssh && s.ssh.ssh_ready)
}

async function copyText(text, label = '内容') {
  try {
    await navigator.clipboard.writeText(text)
    ui.notify(`${label}已复制`, { tone: 'success' })
  } catch {
    ui.notify('复制失败，请手动选中复制', { tone: 'warn' })
  }
}
</script>

<template>
  <!-- 绑定 Sakura / Cloudflare -->
  <AppModal
    :open="!!bindModal"
    :title="bindModal?.kind === 'cloudflared' ? '绑定 Cloudflare 账号' : '绑定 Sakura 账号'"
    :closable="!bindModal?.busy"
    :dirty="!!(bindModal && bindModal.token && bindModal.token.trim())"
    @close="$emit('close')"
  >
    <div v-if="bindModal" class="bt-form-stack">
      <template v-if="bindModal.kind === 'cloudflared'">
        <div class="bt-alert bt-alert--info" style="align-items:center;justify-content:space-between;flex-wrap:wrap;gap:8px">
          <span>只需粘贴 API Token，Account ID 与 Zone ID 将自动发现。</span>
          <button type="button" class="bt-btn bt-btn--ghost bt-btn--sm" @click="$emit('open-cf-help')">
            <AppIcon name="info" />获取指引
          </button>
        </div>
        <label class="bt-field">
          <span class="bt-field__label">备注名称</span>
          <input v-model="bindModal.name" class="bt-input" placeholder="Cloudflare" autocomplete="off" :disabled="bindModal.busy" />
        </label>
        <label class="bt-field">
          <span class="bt-field__label">API Token <span class="bt-text-danger">*</span></span>
          <input v-model="bindModal.token" class="bt-input" type="password" placeholder="粘贴 API Token" autocomplete="off" :disabled="bindModal.busy" />
        </label>
      </template>

      <template v-else>
        <p class="bt-modal__desc">
          在 <b>Sakura 面板 → 用户信息</b> 页获取访问密钥（非登录密码），面板仅用于安全管理与指标同步。
        </p>
        <label class="bt-field">
          <span class="bt-field__label">备注名称</span>
          <input v-model="bindModal.name" class="bt-input" placeholder="Sakura" autocomplete="off" :disabled="bindModal.busy" />
        </label>
        <label class="bt-field">
          <span class="bt-field__label">访问密钥 <span class="bt-text-danger">*</span></span>
          <input v-model="bindModal.token" class="bt-input" type="password" placeholder="粘贴访问密钥" autocomplete="off" :disabled="bindModal.busy" />
        </label>
      </template>
      <AsyncProgress
        v-if="bindModal.busy"
        :active="bindModal.busy"
        title="正在验证凭据并拉取平台资源"
        stage="正在向平台核验授权信息，可能需要数秒…"
      />
      <div v-if="bindModal.error" class="bt-alert bt-alert--error">{{ bindModal.error }}</div>
    </div>
    <template #footer>
      <button class="bt-btn bt-btn--ghost" type="button" :disabled="bindModal?.busy" @click="$emit('close')">取消</button>
      <button
        class="bt-btn bt-btn--primary"
        type="button"
        :disabled="bindModal?.busy || !(bindModal?.token || '').trim()"
        @click="$emit('submit-bind')"
      >
        {{ bindModal?.busy ? '验证同步中…' : '绑定并同步' }}
      </button>
    </template>
  </AppModal>

  <!-- Cloudflare Token 指引 -->
  <AppModal
    :open="cfHelpModal"
    title="创建 Cloudflare API Token 指引"
    :close-on-backdrop="true"
    @close="$emit('close-cf-help')"
  >
    <div class="bt-form-stack">
      <p class="bt-modal__desc">只需创建一次自定义令牌并授予两个必要权限：</p>
      <div class="bt-step-list">
        <div class="bt-step-item">
          <StatusBadge tone="info" label="1" :dot="false" />
          <div>
            打开 <a href="https://dash.cloudflare.com/profile/api-tokens" target="_blank" rel="noopener noreferrer">Cloudflare API Tokens</a> → <b>创建自定义令牌</b>。
          </div>
        </div>
        <div class="bt-step-item">
          <StatusBadge tone="info" label="2" :dot="false" />
          <div>
            添加两条权限：<br />
            · <code>Account → Cloudflare Tunnel → Edit</code><br />
            · <code>Zone → DNS → Edit</code>（自动写入 CNAME 记录用）
          </div>
        </div>
        <div class="bt-step-item">
          <StatusBadge tone="info" label="3" :dot="false" />
          <div>选择 <b>All zones</b> 并生成 Token，粘贴到绑定框即可。</div>
        </div>
      </div>
    </div>
    <template #footer>
      <a class="bt-btn bt-btn--default bt-btn--sm" href="https://dash.cloudflare.com/profile/api-tokens" target="_blank" rel="noopener noreferrer">
        <AppIcon name="external" />前往 Cloudflare 创建
      </a>
      <button class="bt-btn bt-btn--primary bt-btn--sm" type="button" @click="$emit('close-cf-help')">我知道了</button>
    </template>
  </AppModal>

  <!-- ChmlFrp OAuth2 设备码 -->
  <AppModal :open="!!deviceModal" size="sm" title="授权 ChmlFrp 账号" @close="$emit('close')">
    <div v-if="deviceModal" class="bt-form-stack">
      <p class="bt-modal__desc">通过轻爪账号确认授权，系统会自动保持连接有效。</p>
      <StateSkeleton v-if="deviceModal.status === 'starting'" :rows="2" />
      <template v-else-if="deviceModal.status === 'pending'">
        <div class="bt-alert bt-alert--info">
          请在浏览器确认授权（剩余 {{ Math.max(0, Math.ceil(deviceModal.secondsLeft)) }} 秒）
        </div>
        <div class="bt-card" style="padding:14px;text-align:center;background:var(--bt-bg-subtle)">
          <div style="font-size:12px;color:var(--bt-text-3);margin-bottom:4px">授权用户码</div>
          <div class="mono" style="font-size:24px;font-weight:700;letter-spacing:0.12em;margin-bottom:8px">
            {{ deviceModal.userCode }}
          </div>
          <button type="button" class="bt-btn bt-btn--ghost bt-btn--sm" @click="copyText(deviceModal.userCode, '用户码')">
            <AppIcon name="copy" />复制用户码
          </button>
        </div>
        <a class="bt-btn bt-btn--primary bt-btn--block" :href="deviceModal.verifyUrl" target="_blank" rel="noopener noreferrer">
          <AppIcon name="external" />前往授权页面
        </a>
      </template>
      <div v-else class="bt-alert bt-alert--error">{{ deviceModal.error || '授权失败' }}</div>
    </div>
    <template #footer>
      <button class="bt-btn bt-btn--ghost" type="button" @click="$emit('close')">关闭</button>
    </template>
  </AppModal>

  <!-- 新建 / 编辑隧道 -->
  <AppModal
    :open="!!tunnelModal"
    size="lg"
    :title="tunnelModal?.mode === 'create' ? '新建内网穿透隧道' : `编辑隧道 · ${tunnelModal?.name || ''}`"
    :closable="!tunnelModal?.busy"
    :dirty="!!tunnelModal?.dirty"
    :draft-saved="true"
    @close="$emit('close')"
  >
    <div v-if="tunnelModal" class="bt-form-stack">
      <div v-if="tunnelModal.restoredDraft" class="bt-draft-banner">
        <span>已从上次未提交草稿恢复表单内容</span>
        <button type="button" class="bt-btn bt-btn--ghost bt-btn--sm" @click="$emit('discard-tunnel-draft')">
          清空恢复初始
        </button>
      </div>
      <div class="bt-form-grid">
        <label v-if="tunnelModal.mode === 'create'" class="bt-field">
          <span class="bt-field__label">所属平台 <span class="bt-text-danger">*</span></span>
          <select v-model="tunnelModal.platformId" class="bt-select" :disabled="tunnelModal.busy" @change="$emit('platform-change-tunnel')">
            <option v-for="p in platforms" :key="p.id" :value="p.id">{{ p.name }}</option>
          </select>
        </label>
        <label class="bt-field">
          <span class="bt-field__label">{{ isCf ? 'Ingress 域名' : '隧道名称' }} <span class="bt-text-danger">*</span></span>
          <input v-model="tunnelModal.name" class="bt-input" :placeholder="isCf ? '如 app.example.com' : ''" autocomplete="off" :disabled="tunnelModal.busy" />
        </label>
        <label v-if="!isCf" class="bt-field">
          <span class="bt-field__label">协议类型</span>
          <select v-model="tunnelModal.proto" class="bt-select" :disabled="tunnelModal.mode === 'edit' || tunnelModal.busy">
            <option value="tcp">TCP</option>
            <option value="udp">UDP</option>
            <option value="http">HTTP</option>
            <option value="https">HTTPS</option>
          </select>
        </label>
        <label v-if="!isCf" class="bt-field">
          <span class="bt-field__label">穿透节点 {{ tunnelModal.mode === 'create' ? '*' : '' }}</span>
          <select v-model="tunnelModal.nodeId" class="bt-select" :disabled="tunnelModal.busy">
            <option value="">{{ tunnelModal.mode === 'edit' ? '（保持原节点）' : '请选择节点' }}</option>
            <option v-for="n in tunnelModal.nodes" :key="n.remote_id" :value="n.remote_id">
              {{ n.name }}{{ n.online ? '' : '（离线）' }}
            </option>
          </select>
        </label>
        <label class="bt-field">
          <span class="bt-field__label">本地 IP</span>
          <input v-model="tunnelModal.localIp" class="bt-input mono" placeholder="127.0.0.1" autocomplete="off" :disabled="tunnelModal.busy" />
        </label>
        <label class="bt-field">
          <span class="bt-field__label">本地端口 <span class="bt-text-danger">*</span></span>
          <input v-model="tunnelModal.localPort" class="bt-input tnum" type="number" min="1" max="65535" autocomplete="off" :disabled="tunnelModal.busy" />
        </label>
        <label v-if="!isCf && (tunnelModal.proto === 'tcp' || tunnelModal.proto === 'udp')" class="bt-field">
          <span class="bt-field__label">远程公网端口</span>
          <input
            v-model="tunnelModal.remotePort"
            class="bt-input tnum"
            type="number"
            min="0"
            max="65535"
            :disabled="tunnelModal.busy"
            :placeholder="isChml ? '须填节点允许范围内的端口' : '0 = 自动分配'"
          />
        </label>
        <label v-else-if="!isCf" class="bt-field">
          <span class="bt-field__label">绑定域名 <span class="bt-text-danger">*</span></span>
          <input v-model="tunnelModal.domain" class="bt-input" placeholder="example.com" :disabled="tunnelModal.busy" />
        </label>
        <label v-if="tunnelModal.mode === 'create' && !isCf" class="bt-field">
          <span class="bt-field__label">额外 frpc 参数</span>
          <input v-model="tunnelModal.extra" class="bt-input mono" placeholder="如 auto_https = auto" :disabled="tunnelModal.busy" />
        </label>
        <label v-if="!isCf" class="bt-field">
          <span class="bt-field__label">备注</span>
          <input v-model="tunnelModal.note" class="bt-input" :disabled="tunnelModal.busy" />
        </label>
      </div>

      <AsyncProgress
        v-if="tunnelModal.busy"
        :active="tunnelModal.busy"
        title="正在下发隧道配置到穿透平台"
        stage="远端平台响应与状态同步中…"
      />

      <div v-if="isChml" class="bt-alert bt-alert--info" style="font-size:12px">
        ChmlFrp 规则：隧道名仅支持字母/数字/下划线；TCP/UDP 端口必须处于节点允许区间内。
      </div>
      <div v-else-if="isCf" class="bt-alert bt-alert--info" style="font-size:12px">
        Cloudflare 路由将自动写入统一容器 <code>beacontower-managed</code> 并创建 DNS CNAME，增删即时生效无需重启容器。
      </div>
      <div v-else class="bt-alert bt-alert--info" style="font-size:12px">
        Sakura 编辑模式可修改本地 IP / 端口与备注；切换节点请用列表操作中的「迁移节点」。
      </div>
      <div v-if="tunnelModal.error" class="bt-alert bt-alert--error">{{ tunnelModal.error }}</div>
    </div>
    <template #footer>
      <button class="bt-btn bt-btn--ghost" type="button" :disabled="tunnelModal?.busy" @click="$emit('close')">取消</button>
      <button class="bt-btn bt-btn--primary" type="button" :disabled="!tunnelCanSubmit" @click="$emit('submit-tunnel')">
        {{ tunnelModal?.busy ? '提交中…' : '保存隧道' }}
      </button>
    </template>
  </AppModal>

  <!-- 迁移节点 (Sakura) -->
  <AppModal
    :open="!!migrateModal"
    size="sm"
    :title="`迁移节点 · ${migrateModal?.name || ''}`"
    :closable="!migrateModal?.busy"
    :dirty="!!(migrateModal && migrateModal.nodeId && migrateModal.nodeId !== migrateModal.origNodeId)"
    @close="$emit('close')"
  >
    <div v-if="migrateModal" class="bt-form-stack">
      <label class="bt-field">
        <span class="bt-field__label">目标节点</span>
        <select v-model="migrateModal.nodeId" class="bt-select" :disabled="migrateModal.busy">
          <option value="">请选择节点</option>
          <option v-for="n in migrateModal.nodes" :key="n.remote_id" :value="n.remote_id">
            {{ n.name }}{{ n.online ? '' : '（离线）' }}{{ n.load ? ` · 负载 ${Number(n.load).toFixed(0)}%` : '' }}
          </option>
        </select>
      </label>
      <p class="bt-modal__desc">迁移后客户端连接地址将变更，请同步更新本地客户端。</p>
      <AsyncProgress
        v-if="migrateModal.busy"
        :active="migrateModal.busy"
        title="正在迁移穿透节点"
        stage="远端节点切换及配置刷新中…"
      />
      <div v-if="migrateModal.error" class="bt-alert bt-alert--error">{{ migrateModal.error }}</div>
    </div>
    <template #footer>
      <button class="bt-btn bt-btn--ghost" type="button" :disabled="migrateModal?.busy" @click="$emit('close')">取消</button>
      <button
        class="bt-btn bt-btn--primary"
        type="button"
        :disabled="migrateModal?.busy || !migrateModal?.nodeId"
        @click="$emit('submit-migrate')"
      >
        {{ migrateModal?.busy ? '迁移中…' : '确认迁移' }}
      </button>
    </template>
  </AppModal>

  <!-- 锁定设置 (Sakura) -->
  <AppModal
    :open="!!lockModal"
    size="sm"
    :title="`锁定保护 · ${lockModal?.name || ''}`"
    :closable="!lockModal?.busy"
    :dirty="!!lockModal?.dirty"
    @close="$emit('close')"
  >
    <div v-if="lockModal" class="bt-form-stack">
      <label class="bt-check"><input v-model="lockModal.edit" type="checkbox" :disabled="lockModal.busy" /> <span>锁定编辑</span></label>
      <label class="bt-check"><input v-model="lockModal.del" type="checkbox" :disabled="lockModal.busy" /> <span>锁定删除</span></label>
      <label class="bt-check"><input v-model="lockModal.migrate" type="checkbox" :disabled="lockModal.busy" /> <span>锁定节点迁移</span></label>
      <div v-if="lockModal.error" class="bt-alert bt-alert--error">{{ lockModal.error }}</div>
    </div>
    <template #footer>
      <button class="bt-btn bt-btn--ghost" type="button" :disabled="lockModal?.busy" @click="$emit('close')">取消</button>
      <button
        class="bt-btn bt-btn--primary"
        type="button"
        :disabled="lockModal?.busy || !lockModal?.dirty"
        @click="$emit('submit-lock')"
      >
        {{ lockModal?.busy ? '保存中…' : '保存锁定' }}
      </button>
    </template>
  </AppModal>

  <!-- ChmlFrp 二级域名弹窗 -->
  <AppModal
    :open="!!subModal"
    size="sm"
    :title="subModal?.mode === 'create' ? '添加免费二级域名解析' : '修改二级域名解析'"
    :closable="!subModal?.busy"
    :dirty="!!subModal?.dirty"
    :draft-saved="true"
    @close="$emit('close')"
  >
    <div v-if="subModal" class="bt-form-stack">
      <label class="bt-field">
        <span class="bt-field__label">主域名</span>
        <select v-model="subModal.domain" class="bt-select" :disabled="subModal.mode === 'edit' || subModal.busy">
          <option v-for="d in subDomains" :key="d.domain" :value="d.domain">{{ d.domain }}</option>
        </select>
      </label>
      <label class="bt-field">
        <span class="bt-field__label">主机记录 <span class="bt-text-danger">*</span></span>
        <input v-model="subModal.record" class="bt-input" :disabled="subModal.mode === 'edit' || subModal.busy" placeholder="如 home" />
      </label>
      <div class="bt-form-grid">
        <label class="bt-field">
          <span class="bt-field__label">记录类型</span>
          <select v-model="subModal.type" class="bt-select" :disabled="subModal.busy">
            <option value="A">A</option>
            <option value="AAAA">AAAA</option>
            <option value="CNAME">CNAME</option>
            <option value="SRV">SRV</option>
          </select>
        </label>
        <label class="bt-field">
          <span class="bt-field__label">TTL</span>
          <select v-model="subModal.ttl" class="bt-select" :disabled="subModal.busy">
            <option v-for="t in subTTLs" :key="t" :value="t">{{ t }}</option>
          </select>
        </label>
      </div>
      <label class="bt-field">
        <span class="bt-field__label">目标地址 <span class="bt-text-danger">*</span></span>
        <input v-model="subModal.target" class="bt-input mono" placeholder="IP 或目标域名" :disabled="subModal.busy" />
      </label>
      <label class="bt-field">
        <span class="bt-field__label">备注</span>
        <input v-model="subModal.remarks" class="bt-input" :disabled="subModal.busy" />
      </label>
      <AsyncProgress
        v-if="subModal.busy"
        :active="subModal.busy"
        title="正在同步二级域名 DNS 记录"
      />
      <div v-if="subModal.error" class="bt-alert bt-alert--error">{{ subModal.error }}</div>
    </div>
    <template #footer>
      <button class="bt-btn bt-btn--ghost" type="button" :disabled="subModal?.busy" @click="$emit('close')">取消</button>
      <button class="bt-btn bt-btn--primary" type="button" :disabled="!subCanSubmit" @click="$emit('submit-sub')">
        {{ subModal?.busy ? '保存中…' : '保存解析' }}
      </button>
    </template>
  </AppModal>

  <!-- 客户端托管配置部署弹窗 -->
  <AppModal
    :open="!!deployModal"
    size="lg"
    :title="deployModal?.editId ? '调整客户端承载隧道' : 'SSH 一键部署客户端容器'"
    :closable="!deployModal?.busy && !deployModal?.probing"
    :dirty="!!deployModal?.dirty"
    :draft-saved="!deployModal?.editId"
    @close="$emit('close')"
  >
    <div v-if="deployModal" class="bt-form-stack">
      <div v-if="deployModal.restoredDraft" class="bt-draft-banner">
        <span>已恢复上次未完成的托管部署选择</span>
        <button type="button" class="bt-btn bt-btn--ghost bt-btn--sm" @click="$emit('discard-deploy-draft')">
          清空恢复初始
        </button>
      </div>

      <div class="bt-form-grid">
        <label class="bt-field">
          <span class="bt-field__label">穿透平台</span>
          <select
            v-model="deployModal.platformId"
            class="bt-select"
            :disabled="!!deployModal.editId || deployModal.busy"
            @change="$emit('deploy-platform-change')"
          >
            <option v-for="p in platforms" :key="p.id" :value="p.id">{{ p.name }}</option>
          </select>
        </label>

        <label class="bt-field">
          <span class="bt-field__label">目标节点 (须已配置 SSH)</span>
          <div style="display:flex;gap:8px;flex-wrap:wrap;min-width:0">
            <select
              v-model="deployModal.serverId"
              class="bt-select"
              style="flex:1;min-width:150px"
              :disabled="!!deployModal.editId || deployModal.busy || deployModal.probing"
            >
              <option value="">请选择机器</option>
              <option
                v-for="s in deployServers"
                :key="s.id"
                :value="String(s.id)"
                :disabled="!sshReady(s) || deployTakenIds.includes(s.id)"
              >
                {{ s.name }}{{ !sshReady(s) ? ' (未配SSH)' : deployTakenIds.includes(s.id) ? ' (已托管)' : '' }}
              </option>
            </select>
            <button
              v-if="!deployModal.editId"
              type="button"
              class="bt-btn bt-btn--default bt-btn--sm"
              :disabled="!deployModal.serverId || deployModal.probing || deployModal.busy"
              @click="$emit('probe-docker')"
            >
              <AppIcon v-if="deployModal.probing" name="refresh" class="is-spin" />
              {{ deployModal.probing ? '检测中…' : '检测 Docker' }}
            </button>
          </div>
        </label>
      </div>

      <AsyncProgress
        v-if="deployModal.probing"
        :active="deployModal.probing"
        title="正在通过 SSH 探测目标节点 Docker 环境"
        stage="检测 daemon 可用性与镜像权限中…"
      />

      <div v-else-if="deployModal.docker" class="bt-alert" :class="deployModal.docker.daemon_ok ? 'bt-alert--success' : 'bt-alert--error'">
        <AppIcon :name="deployModal.docker.daemon_ok ? 'check' : 'warn'" />
        <span v-if="deployModal.docker.daemon_ok">Docker 运行正常 ({{ deployModal.docker.version || 'OK' }})</span>
        <span v-else>{{ deployModal.docker.err || '未检测到可用 Docker 守护进程' }}</span>
      </div>

      <label v-if="!deployModal.editId && (!deployModal.docker || !deployModal.docker.daemon_ok)" class="bt-check">
        <input v-model="deployModal.installDocker" type="checkbox" :disabled="deployModal.busy" />
        <span>目标机未装 Docker 时允许面板自动安装</span>
      </label>

      <div class="bt-field">
        <span class="bt-field__label">选择要由此节点客户端承载的隧道 ({{ deployModal.tunnelIds.length }})</span>
        <div style="display:flex;flex-direction:column;gap:6px;max-height:220px;overflow-y:auto">
          <label
            v-for="t in deployTunnelPool"
            :key="t.id"
            class="bt-check"
            style="padding:7px 10px;border-radius:var(--bt-radius-sm);background:var(--bt-bg-subtle);justify-content:space-between;gap:8px;flex-wrap:wrap"
          >
            <span style="display:flex;align-items:center;gap:8px;min-width:0;flex-wrap:wrap">
              <input
                v-model="deployModal.tunnelIds"
                type="checkbox"
                :value="t.id"
                :disabled="deployTunnelTaken(t) || deployModal.busy"
              />
              <strong>{{ t.name }}</strong>
              <span class="bt-tag bt-tag--outline">{{ t.proto.toUpperCase() }}</span>
              <span class="mono bt-text-muted" style="font-size:12px">{{ t.remote || `:${t.local_port}` }}</span>
            </span>
            <StatusBadge v-if="deployTunnelTaken(t)" tone="warn" label="已被其他节点占用" :dot="false" />
          </label>
          <div v-if="!deployTunnelPool.length" class="bt-text-muted" style="font-size:12px">该平台下暂无隧道</div>
        </div>
      </div>

      <AsyncProgress
        v-if="deployModal.busy"
        :active="deployModal.busy"
        :title="deployModal.editId ? '正在推送新配置并重启客户端容器' : '正在通过 SSH 部署客户端容器'"
        stage="拉取镜像 / 写入 frpc 配置 / 健康检查中（首次安装可能需要 1-3 分钟）"
        :elapsed-s="deployModal.elapsed"
      />

      <div v-if="deployModal.error" class="bt-alert bt-alert--error">{{ deployModal.error }}</div>
    </div>
    <template #footer>
      <button class="bt-btn bt-btn--ghost" type="button" :disabled="deployModal?.busy || deployModal?.probing" @click="$emit('close')">取消</button>
      <button
        class="bt-btn bt-btn--primary"
        type="button"
        :disabled="deployModal?.busy || deployModal?.probing || !deployModal?.serverId || !deployModal?.tunnelIds?.length"
        @click="$emit('submit-deploy')"
      >
        {{ deployModal?.busy ? `部署下发中 (${deployModal.elapsed}s)…` : deployModal?.editId ? '保存并同步' : '开始部署' }}
      </button>
    </template>
  </AppModal>

  <!-- 容器实时日志抽屉 -->
  <AppDrawer
    :open="!!deployLogs"
    width="680px"
    :title="`运行日志 · ${deployLogs?.title || ''}`"
    subtitle="最近 200 行服务输出记录"
    :close-on-backdrop="true"
    @close="$emit('close')"
  >
    <StateSkeleton v-if="deployLogs?.loading" :rows="5" />
    <div v-else-if="deployLogs?.error" class="bt-alert bt-alert--error">{{ deployLogs.error }}</div>
    <pre v-else class="frp-log-pre mono">{{ deployLogs?.text || '（暂无运行日志输出）' }}</pre>
    <template #footer>
      <button
        v-if="deployLogs?.text"
        class="bt-btn bt-btn--ghost"
        type="button"
        @click="copyText(deployLogs.text, '运行日志')"
      >
        <AppIcon name="copy" />复制日志
      </button>
      <button class="bt-btn bt-btn--primary" type="button" @click="$emit('close')">关闭</button>
    </template>
  </AppDrawer>
</template>

<style scoped>
.frp-log-pre {
  margin: 0;
  padding: 12px 14px;
  border-radius: var(--bt-radius-md);
  background: rgba(16, 26, 46, 0.92);
  color: #e2e8f0;
  font-size: 12px;
  line-height: 1.55;
  white-space: pre-wrap;
  word-break: break-all;
}
</style>
