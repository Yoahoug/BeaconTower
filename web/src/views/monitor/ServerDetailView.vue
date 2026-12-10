<!-- ============================================================
     节点详情页（Sky Glass v3.0）
     - 区间切换：1h / 6h / 24h / 7d（7d 为小时聚合）
     - 同步十字准星（group="detail"）+ 诚实缺失值断线（null）
     - 客观统计摘要（当前 / 均值 / 峰值 / 谷值）
     ============================================================ -->
<script setup>
import { ref, computed, onMounted, onUnmounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AppIcon from '../../components/AppIcon.vue'
import TrendChart from '../../components/charts/TrendChart.vue'
import StateEmpty from '../../components/ui/StateEmpty.vue'
import StateError from '../../components/ui/StateError.vue'
import StateSkeleton from '../../components/ui/StateSkeleton.vue'
import NodeCard from '../../components/monitor/NodeCard.vue'
import { useMonitorStore } from '../../stores/monitor'
import { monitorClient, normalizePoints, RANGE_META } from '../../api/monitor'
import { fmtBps, fmtSizeShort, fmtWatts, fmtBytes } from '../../utils/format'

const route = useRoute()
const router = useRouter()
const monitor = useMonitorStore()

const nodeId = computed(() => Number(route.params.id))
const server = computed(() => monitor.servers.find((s) => s.id === nodeId.value) || null)

const range = ref(
  typeof route.query.range === 'string' && ['1h', '6h', '24h', '7d'].includes(route.query.range)
    ? route.query.range
    : '1h',
)
const points = ref([])
const status = ref('loading')
const error = ref('')
const needLogin = ref(false)
let ctrl = null
let liveTimer = 0

const rangeLabel = computed(() => RANGE_META.find((r) => r.key === range.value)?.label || '')

function fmtClock(ts) {
  const d = new Date(ts * 1000)
  const p = (n) => String(n).padStart(2, '0')
  if (range.value === '7d') return `${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:00`
  return `${p(d.getHours())}:${p(d.getMinutes())}`
}

const xLabels = computed(() => points.value.map((p) => fmtClock(p.ts)))
const hasPower = computed(() => points.value.some((p) => p.power != null))

function calcStats(vals) {
  const list = vals.filter((v) => v != null && Number.isFinite(Number(v))).map(Number)
  if (!list.length) return null
  return {
    avg: list.reduce((a, b) => a + b, 0) / list.length,
    max: Math.max(...list),
    min: Math.min(...list),
  }
}

const memTotalText = computed(() => {
  const t = server.value?.metrics?.memTotal
  return t ? `总量 ${fmtSizeShort(t)}` : ''
})
const diskUsedText = computed(() => {
  const m = server.value?.metrics
  if (!m || m.diskUsed == null) return ''
  return m.diskTotal ? `${fmtSizeShort(m.diskUsed)} / ${fmtSizeShort(m.diskTotal)}` : fmtSizeShort(m.diskUsed)
})

const cpuVals = computed(() => points.value.map((p) => p.cpu))
const cpuStats = computed(() => calcStats(cpuVals.value))
const cpuSeries = computed(() => [{ name: 'CPU', color: '#0ea5e9', data: cpuVals.value, fill: true }])

const memVals = computed(() => points.value.map((p) => (p.memUsed == null ? null : p.memUsed / 1024 ** 3)))
const memStats = computed(() => calcStats(memVals.value))
const memSeries = computed(() => [{ name: '内存已用', color: '#8b5cf6', data: memVals.value, fill: true }])

const memYMin = computed(() => {
  const gb = memVals.value.filter((v) => v != null)
  if (!gb.length) return 0
  return Math.max(0, Math.floor(Math.min(...gb)) - 1)
})

const netOutVals = computed(() => points.value.map((p) => p.netOut))
const netInVals = computed(() => points.value.map((p) => p.netIn))
const netOutStats = computed(() => calcStats(netOutVals.value))
const netInStats = computed(() => calcStats(netInVals.value))
const netSeries = computed(() => [
  { name: '上行', color: '#0ea5e9', data: netOutVals.value, fill: true },
  { name: '下行', color: '#8b5cf6', data: netInVals.value, fill: true },
])

const powerVals = computed(() => points.value.map((p) => p.power))
const powerStats = computed(() => calcStats(powerVals.value))
const powerSeries = computed(() => [{ name: '功率', color: '#f59e0b', data: powerVals.value, fill: true }])

async function load(silent = false) {
  ctrl?.abort()
  ctrl = new AbortController()
  if (!silent) {
    status.value = 'loading'
    error.value = ''
    needLogin.value = false
  }
  loadTraffic()
  try {
    const raw = await monitorClient.history(nodeId.value, range.value, ctrl.signal)
    points.value = normalizePoints(raw)
    status.value = 'ready'
    error.value = ''
  } catch (e) {
    if (e?.name === 'AbortError' || e?.code === 'ABORTED') return
    if (!silent) {
      status.value = 'error'
      if (e?.code === 'UNAUTHORIZED') {
        needLogin.value = true
        error.value = e?.message || '该范围历史需登录后查看'
      } else if (e?.code === 'HTTP_ERROR' && /不存在/.test(e?.message || '')) {
        error.value = '节点不存在或已隐藏'
      } else {
        error.value = e?.message || '历史曲线加载失败'
      }
    }
  }
}

const TRAFFIC_DAYS = 30
const traffic = ref([])
let trafficCtrl = null

const trafficLabels = computed(() =>
  traffic.value.map((p) => {
    const d = new Date(p.ts * 1000)
    return `${d.getMonth() + 1}/${d.getDate()}`
  }),
)
const trafficSeries = computed(() => [
  { name: '上行', color: '#0ea5e9', data: traffic.value.map((p) => p.out_total / 1024 ** 3), fill: true },
  { name: '下行', color: '#8b5cf6', data: traffic.value.map((p) => p.in_total / 1024 ** 3), fill: true },
])
const trafficTotal = computed(() =>
  traffic.value.reduce(
    (acc, p) => ({ up: acc.up + (p.out_total || 0), down: acc.down + (p.in_total || 0) }),
    { up: 0, down: 0 },
  ),
)
const hasTraffic = computed(() => traffic.value.length > 0)

async function loadTraffic() {
  trafficCtrl?.abort()
  trafficCtrl = new AbortController()
  try {
    const raw = await monitorClient.traffic(nodeId.value, TRAFFIC_DAYS, trafficCtrl.signal)
    traffic.value = Array.isArray(raw?.points) ? raw.points : []
  } catch {
    /* 降级不展示 */
  }
}

function setRange(k) {
  if (range.value === k) return
  range.value = k
  router.replace({ query: { ...route.query, range: k } })
}

function goBack() {
  router.push('/')
}

function goLogin() {
  router.push({ path: '/admin/login', query: { redirect: route.fullPath } })
}

watch(range, () => load(false))
watch(nodeId, () => {
  points.value = []
  traffic.value = []
  load(false)
})

onMounted(() => {
  if (!monitor.servers.length) monitor.bootstrap()
  load(false)
  liveTimer = window.setInterval(() => {
    if (!document.hidden && range.value === '1h' && status.value === 'ready') {
      load(true)
    }
  }, 30000)
})

onUnmounted(() => {
  window.clearInterval(liveTimer)
  ctrl?.abort()
  trafficCtrl?.abort()
})
</script>

<template>
  <div>
    <div class="page-head">
      <div>
        <h1>{{ server ? server.name : `节点 ${nodeId}` }} · 历史指标</h1>
        <p class="page-head__desc">
          {{ server ? `${server.region} · ${server.profile.os} · ${server.online ? '在线' : '离线'}` : '公开只读，不展示 IP 等敏感信息' }}
        </p>
      </div>
      <div class="page-head__actions">
        <button class="bt-btn bt-btn--ghost bt-btn--sm" type="button" @click="load(false)">
          <AppIcon name="refresh" aria-hidden="true" />刷新历史
        </button>
        <button class="bt-btn bt-btn--ghost bt-btn--sm" type="button" @click="goBack">
          <AppIcon name="arrow-left" aria-hidden="true" />返回总览
        </button>
      </div>
    </div>

    <div v-if="server" class="detail-card bt-enter" style="--i: 0">
      <NodeCard :server="server" :linkable="false" :last-updated="monitor.secondsSinceUpdate" />
    </div>

    <div class="bt-seg detail-range" role="group" aria-label="历史范围">
      <button
        v-for="r in RANGE_META"
        :key="r.key"
        type="button"
        class="bt-seg__item"
        :aria-pressed="range === r.key"
        :title="r.hint"
        @click="setRange(r.key)"
      >
        {{ r.label }}
      </button>
    </div>

    <StateSkeleton v-if="status === 'loading'" :rows="4" />
    <div v-else-if="status === 'error' && needLogin" class="bt-card">
      <StateEmpty title="需登录查看" :desc="error || '长期历史默认仅管理员可见，登录后返回本页继续浏览。'">
        <button class="bt-btn bt-btn--primary bt-btn--sm" type="button" @click="goLogin">前往登录</button>
      </StateEmpty>
    </div>
    <StateError v-else-if="status === 'error'" :message="error" @retry="load(false)" />
    <div v-else-if="!points.length" class="bt-card">
      <StateEmpty title="暂无历史数据" desc="该节点在此范围内还没有采样（新纳管或离线较久）。" />
    </div>

    <template v-else-if="status === 'ready'">
      <section class="bt-card trend-panel bt-enter" style="--i: 1" aria-label="CPU 历史">
        <div class="bt-card__head">
          <div class="bt-card__title">CPU 使用率 · {{ rangeLabel }}</div>
          <div v-if="cpuStats" class="detail-chart-stat">
            均值 {{ cpuStats.avg.toFixed(1) }}% · 峰值 {{ cpuStats.max.toFixed(1) }}% · 谷值 {{ cpuStats.min.toFixed(1) }}%
          </div>
        </div>
        <div class="bt-card__body">
          <TrendChart
            :series="cpuSeries"
            :x-labels="xLabels"
            :height="220"
            group="detail"
            label="CPU 历史曲线"
            :y-formatter="(v) => `${Number(v).toFixed(1)}%`"
          />
        </div>
      </section>

      <section class="bt-card trend-panel bt-enter" style="--i: 2" aria-label="内存历史">
        <div class="bt-card__head">
          <div class="bt-card__title">内存占用 · {{ rangeLabel }}</div>
          <div class="trend-legend tnum">
            <span v-if="memStats">均值 {{ fmtSizeShort(memStats.avg) }} · 峰值 {{ fmtSizeShort(memStats.max) }}</span>
            <span v-if="memTotalText">{{ memTotalText }}</span>
            <span v-if="diskUsedText">磁盘 {{ diskUsedText }}</span>
          </div>
        </div>
        <div class="bt-card__body">
          <TrendChart
            :series="memSeries"
            :x-labels="xLabels"
            :height="200"
            group="detail"
            label="内存历史曲线"
            :y-min="memYMin"
            :y-formatter="(v) => fmtSizeShort(v)"
          />
        </div>
      </section>

      <section class="bt-card trend-panel bt-enter" style="--i: 3" aria-label="吞吐历史">
        <div class="bt-card__head">
          <div class="bt-card__title">网络吞吐 · {{ rangeLabel }}</div>
          <div class="trend-legend tnum">
            <span v-if="netOutStats"><i class="lg up" />上行峰值 {{ fmtBps(netOutStats.max) }}</span>
            <span v-if="netInStats"><i class="lg down" />下行峰值 {{ fmtBps(netInStats.max) }}</span>
          </div>
        </div>
        <div class="bt-card__body">
          <TrendChart
            :series="netSeries"
            :x-labels="xLabels"
            :height="200"
            group="detail"
            label="吞吐历史曲线"
            :y-formatter="fmtBps"
          />
        </div>
      </section>

      <section v-if="hasPower" class="bt-card trend-panel bt-enter" style="--i: 4" aria-label="功耗历史">
        <div class="bt-card__head">
          <div class="bt-card__title">整机功耗 · {{ rangeLabel }}</div>
          <div v-if="powerStats" class="detail-chart-stat">
            均值 {{ fmtWatts(powerStats.avg) }} · 峰值 {{ fmtWatts(powerStats.max) }} · 谷值 {{ fmtWatts(powerStats.min) }}
          </div>
        </div>
        <div class="bt-card__body">
          <TrendChart
            :series="powerSeries"
            :x-labels="xLabels"
            :height="180"
            group="detail"
            label="功耗历史曲线"
            :y-formatter="fmtWatts"
          />
        </div>
      </section>
    </template>

    <section v-if="hasTraffic" class="bt-card trend-panel bt-enter" style="--i: 5" aria-label="按日流量">
      <div class="bt-card__head">
        <div class="bt-card__title">每日流量累计 · 近 {{ TRAFFIC_DAYS }} 天</div>
        <div class="trend-legend tnum">
          <span><i class="lg up" />上行累计 {{ fmtBytes(trafficTotal.up) }}</span>
          <span><i class="lg down" />下行累计 {{ fmtBytes(trafficTotal.down) }}</span>
        </div>
      </div>
      <div class="bt-card__body">
        <TrendChart
          :series="trafficSeries"
          :x-labels="trafficLabels"
          :height="200"
          label="每日流量记录"
          :y-formatter="(v) => fmtBytes(v * 1024 ** 3)"
        />
      </div>
    </section>
  </div>
</template>
