<!-- ============================================================
     穿透状态 · 访客只读（Sky Glass v3.0）
     严格遵循 /api/v1/public/frp 白名单，不渲染敏感凭据、域或端点
     ============================================================ -->
<script setup>
import { computed, onMounted, onUnmounted } from 'vue'
import { RouterLink } from 'vue-router'
import { useMonitorStore } from '../../stores/monitor'
import TweenNumber from '../../components/ui/TweenNumber.vue'
import StatusBadge from '../../components/ui/StatusBadge.vue'
import StateEmpty from '../../components/ui/StateEmpty.vue'
import StateError from '../../components/ui/StateError.vue'
import StateSkeleton from '../../components/ui/StateSkeleton.vue'
import AppIcon from '../../components/AppIcon.vue'
import { fmtBytes, fmtUptime, agoText } from '../../utils/format'

const monitor = useMonitorStore()

const platforms = computed(() => monitor.frp?.platforms || [])
const summary = computed(() => monitor.frp?.summary || {})
const hasPlatform = computed(() => platforms.value.length > 0)

const LOAD_WARN = 60
const LOAD_DANGER = 85

const KIND_LABEL = { natfrp: 'Sakura', chmlfrp: 'ChmlFrp', cloudflared: 'Cloudflare' }
const KIND_ICON = { natfrp: 'tunnel', chmlfrp: 'globe', cloudflared: 'shield' }

const connsSupported = computed(() => platforms.value.some((p) => p.conns_src === 'local' || p.conns_src === 'platform'))

function connsSub() {
  return connsSupported.value ? '活跃连接（面板实测或平台统计）' : '平台未提供 · 未挂载本地探测'
}

function kindLabel(kind) {
  return KIND_LABEL[kind] || '穿透平台'
}

function loadTone(load) {
  const v = Number(load) || 0
  if (v >= LOAD_DANGER) return 'is-danger'
  if (v >= LOAD_WARN) return 'is-warn'
  return ''
}

function loadPct(load) {
  return Math.min(100, Math.max(0, Math.round(Number(load) || 0)))
}

function syncedText(at) {
  const ts = Number(at) || 0
  if (!ts) return '尚未同步'
  return `同步于 ${agoText(Math.max(0, Math.floor(Date.now() / 1000) - ts))}`
}

function nodeSub(n) {
  const s = Number(n.uptime) || 0
  return s > 0 ? `在线 ${fmtUptime(s / 86400)}` : n.group || '节点'
}

onMounted(() => monitor.startFrp())
onUnmounted(() => monitor.stopFrp())
</script>

<template>
  <div>
    <div class="page-head">
      <div>
        <h1>内网穿透状态</h1>
        <p class="page-head__desc tnum">
          Sakura / ChmlFrp / Cloudflare 运行健康度与在用节点 · 每 60 秒自动更新
        </p>
      </div>
    </div>

    <StateSkeleton v-if="monitor.frpStatus === 'loading'" :rows="5" />
    <div v-else-if="monitor.frpStatus === 'error' && monitor.needLogin" class="bt-card">
      <StateEmpty
        title="需登录查看"
        :desc="monitor.frpError || '私有模式下穿透状态仅管理员可见，登录后继续浏览。'"
        icon="tunnel"
      >
        <RouterLink class="bt-btn bt-btn--primary bt-btn--sm" to="/admin/login">前往登录</RouterLink>
      </StateEmpty>
    </div>
    <StateError v-else-if="monitor.frpStatus === 'error'" :message="monitor.frpError || '穿透数据加载失败'" @retry="monitor.retryFrp()" />

    <div v-else-if="!hasPlatform" class="bt-card">
      <StateEmpty
        title="尚未接入穿透平台"
        desc="管理员在「管理面板 → 内网穿透」绑定平台后，此处展示公开汇总状态。"
        icon="tunnel"
      />
    </div>

    <template v-else>
      <section class="kpi-strip tnum" aria-label="穿透关键指标">
        <div class="kpi-card kpi-card--success spot bt-enter" style="--i: 0" v-spotlight>
          <div class="kpi-card__label"><AppIcon name="calendar" aria-hidden="true" />今日流量消耗</div>
          <div class="kpi-card__value">
            <TweenNumber :value="summary.traffic_today || 0" :format="fmtBytes" />
          </div>
          <div class="kpi-card__sub">{{ summary.platform_total }} 个已接入平台</div>
        </div>

        <div
          class="kpi-card spot bt-enter"
          style="--i: 1"
          :class="summary.tunnel_online < summary.tunnel_total ? 'kpi-card--danger' : 'kpi-card--brand'"
          v-spotlight
        >
          <div class="kpi-card__label"><AppIcon name="tunnel" aria-hidden="true" />在线隧道</div>
          <div class="kpi-card__value">
            <TweenNumber :value="summary.tunnel_online || 0" /><span class="unit"> / {{ summary.tunnel_total || 0 }}</span>
          </div>
          <div class="kpi-card__sub">
            {{ summary.tunnel_total > summary.tunnel_online ? `${summary.tunnel_total - summary.tunnel_online} 条离线` : '全部运行中' }}
          </div>
        </div>

        <div
          class="kpi-card spot bt-enter"
          style="--i: 2"
          :class="summary.node_online < summary.node_in_use ? 'kpi-card--danger' : 'kpi-card--violet'"
          v-spotlight
        >
          <div class="kpi-card__label"><AppIcon name="globe" aria-hidden="true" />在用节点</div>
          <div class="kpi-card__value">
            <TweenNumber :value="summary.node_online || 0" /><span class="unit"> / {{ summary.node_in_use || 0 }}</span>
          </div>
          <div class="kpi-card__sub">隧道挂载节点健康率</div>
        </div>

        <div class="kpi-card kpi-card--warn spot bt-enter" style="--i: 3" v-spotlight>
          <div class="kpi-card__label"><AppIcon name="activity" aria-hidden="true" />实时连接数</div>
          <div class="kpi-card__value">
            <span v-if="!connsSupported" class="bt-text-muted">—</span>
            <TweenNumber v-else :value="summary.conns || 0" />
          </div>
          <div class="kpi-card__sub">{{ connsSub() }}</div>
        </div>
      </section>

      <section class="frp-grid" aria-label="各平台穿透状态">
        <article
          v-for="(p, i) in platforms"
          :key="`${p.kind}-${p.name}`"
          class="bt-card frp-card bt-enter"
          :style="{ '--i': Math.min(i + 4, 11) }"
        >
          <div class="bt-card__head">
            <div class="bt-card__title frp-card__title">
              <AppIcon :name="KIND_ICON[p.kind] || 'tunnel'" aria-hidden="true" />
              <span>{{ p.name }}</span>
            </div>
            <div class="frp-card__tags">
              <span class="bt-tag bt-tag--outline">{{ kindLabel(p.kind) }}</span>
              <StatusBadge :tone="p.online ? 'success' : 'warn'" :label="p.online ? '同步正常' : '同步异常'" :pulse="p.online" />
            </div>
          </div>

          <div class="bt-card__body">
            <div class="frp-stats tnum">
              <div class="frp-stat">
                <span class="frp-stat__label">今日流量</span>
                <strong v-if="p.kind === 'cloudflared'" class="frp-stat__value bt-text-muted">—</strong>
                <strong v-else class="frp-stat__value">{{ fmtBytes(p.traffic_today || 0) }}</strong>
              </div>
              <div class="frp-stat">
                <span class="frp-stat__label">在线隧道</span>
                <strong class="frp-stat__value">
                  {{ p.tunnel_online || 0 }}<span class="frp-stat__unit"> / {{ p.tunnel_total || 0 }}</span>
                </strong>
              </div>
              <div class="frp-stat">
                <span class="frp-stat__label">连接数</span>
                <strong v-if="p.conns_src !== 'local' && p.conns_src !== 'platform'" class="frp-stat__value bt-text-muted">—</strong>
                <strong v-else class="frp-stat__value">{{ p.conns || 0 }}</strong>
              </div>
            </div>

            <div class="frp-nodes__head">
              <span>在用节点（{{ (p.nodes || []).length }}）</span>
              <span class="bt-text-muted">{{ syncedText(p.updated_at) }}</span>
            </div>

            <ul v-if="(p.nodes || []).length" class="frp-nodes">
              <li v-for="n in p.nodes" :key="n.name" class="frp-node" :class="{ 'is-off': !n.online }">
                <span class="pulse-dot" :class="{ 'pulse-dot--still': !n.online }" aria-hidden="true" />
                <span class="frp-node__name">{{ n.name }}</span>
                <span class="frp-node__meta">
                  <span v-if="!n.online" class="bt-text-warn">离线</span>
                  <template v-else>{{ nodeSub(n) }}</template>
                </span>
                <span class="frp-node__load tnum" :class="loadTone(n.load)">
                  <span class="frp-node__bar" aria-hidden="true">
                    <i :style="{ width: `${loadPct(n.load)}%` }" />
                  </span>
                  {{ loadPct(n.load) }}%
                </span>
              </li>
            </ul>
            <p v-else class="bt-text-muted frp-nodes__none">
              暂无隧道挂载节点（隧道创建后自动显示）。
            </p>
          </div>
        </article>
      </section>
    </template>
  </div>
</template>

<style scoped>
.frp-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(360px, 1fr));
  gap: var(--bt-space-4);
}
.frp-card__title {
  display: flex;
  align-items: center;
  gap: var(--bt-space-2);
}
.frp-card__title svg {
  width: 18px;
  height: 18px;
  color: var(--bt-brand-500);
}
.frp-card__tags {
  display: flex;
  align-items: center;
  gap: var(--bt-space-2);
}
.frp-stats {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--bt-space-3);
  padding: var(--bt-space-3);
  border-radius: var(--bt-radius-md);
  background: var(--bt-bg-subtle);
  margin-bottom: var(--bt-space-4);
}
.frp-stat {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.frp-stat__label {
  font-size: var(--bt-font-xs);
  color: var(--bt-text-3);
}
.frp-stat__value {
  font-size: var(--bt-font-lg);
  font-weight: var(--bt-weight-semibold);
  color: var(--bt-text-1);
}
.frp-stat__unit {
  font-size: var(--bt-font-sm);
  font-weight: var(--bt-weight-normal);
  color: var(--bt-text-3);
}
.frp-nodes__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: var(--bt-font-xs);
  color: var(--bt-text-2);
  margin-bottom: var(--bt-space-2);
}
.frp-nodes {
  display: flex;
  flex-direction: column;
  gap: var(--bt-space-1);
  margin: 0;
  padding: 0;
  list-style: none;
}
.frp-node {
  display: grid;
  grid-template-columns: 8px 1fr auto minmax(92px, 128px);
  align-items: center;
  gap: var(--bt-space-3);
  padding: var(--bt-space-2) var(--bt-space-3);
  border: 1.5px solid transparent;
  border-radius: var(--bt-radius-md);
  background: var(--bt-bg-subtle);
  font-size: var(--bt-font-sm);
}
.frp-node .pulse-dot { color: var(--bt-success-500); }
.frp-node.is-off {
  opacity: 0.72;
  border-style: dashed;
  border-color: var(--bt-border);
}
.frp-node.is-off .pulse-dot { color: var(--bt-text-4); }
.frp-node__name {
  font-weight: var(--bt-weight-medium);
  color: var(--bt-text-1);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.frp-node__meta {
  font-size: var(--bt-font-xs);
  color: var(--bt-text-3);
}
.frp-node__load {
  display: flex;
  align-items: center;
  gap: var(--bt-space-2);
  font-size: var(--bt-font-xs);
  color: var(--bt-text-2);
  justify-content: flex-end;
}
.frp-node__bar {
  position: relative;
  flex: 1;
  height: 5px;
  border-radius: var(--bt-radius-pill);
  background: var(--bt-border);
  overflow: hidden;
}
.frp-node__bar i {
  display: block;
  height: 100%;
  border-radius: var(--bt-radius-pill);
  background: linear-gradient(90deg, var(--bt-success-500), var(--bt-brand-500));
  transition: width 360ms var(--bt-ease-out);
}
.frp-node__load.is-warn .frp-node__bar i { background: var(--bt-warning-500); }
.frp-node__load.is-danger .frp-node__bar i { background: var(--bt-danger-500); }
.frp-nodes__none {
  margin: var(--bt-space-3) 0 0;
  font-size: var(--bt-font-sm);
}
@media (max-width: 720px) {
  .frp-grid { grid-template-columns: 1fr; }
  .frp-node { grid-template-columns: 8px 1fr auto; }
  .frp-node__load { grid-column: 2 / -1; justify-content: flex-start; }
}
</style>
