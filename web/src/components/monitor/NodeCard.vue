<!-- ============================================================
     节点卡片（Sky Glass v3.0）
     - 精确 1 位小数展示 + 真实 40 点历史 Sparkline
     - 离线节点客观展示「上次在线时间」，杜绝模糊文案
     - 统一使用 StatusBadge，彻底隔离 .pulse-dot 尺寸冲突
     ============================================================ -->
<script setup>
import { computed } from 'vue'
import AppIcon from '../AppIcon.vue'
import GaugeRing from '../charts/GaugeRing.vue'
import SparkLine from '../charts/SparkLine.vue'
import StatusBadge from '../ui/StatusBadge.vue'
import {
  fmtBps,
  fmtSizeShort,
  fmtUptime,
  agoText,
  fmtWatts,
  fmtKwh,
  fmtCost,
  fmtGhz,
  fmtBytes,
} from '../../utils/format'

const props = defineProps({
  server: { type: Object, required: true },
  lastUpdated: { type: Number, default: 0 },
  linkable: { type: Boolean, default: true },
})

const memPct = computed(() =>
  props.server.metrics.memTotal ? (props.server.metrics.memUsed / props.server.metrics.memTotal) * 100 : 0,
)

const diskPct = computed(() =>
  props.server.metrics.diskTotal ? (props.server.metrics.diskUsed / props.server.metrics.diskTotal) * 100 : 0,
)

const memDetail = computed(() =>
  props.server.online
    ? `${fmtSizeShort(props.server.metrics.memUsed)}/${fmtSizeShort(props.server.metrics.memTotal)}`
    : '—',
)

const hasPower = computed(() => {
  const p = props.server.power
  return !!p?.enabled && !!props.server.online && !!p.rapl
})

const powerNoReason = computed(() => {
  if (!props.server.online) return '离线节点无功耗读数'
  if (!props.server.power?.enabled) return '未启用功耗采集'
  return '该主机硬件未提供功耗传感器（常见于部分虚拟机或特定处理器），无法测量功耗'
})

const cpuHistory = computed(() =>
  props.server.online ? props.server.cpuHistory || [] : [],
)
const powerHistory = computed(() =>
  props.server.online ? props.server.powerHistory || [] : [],
)

const offlineLabel = computed(() => {
  if (props.server.online) return ''
  const seen = props.server.lastSeen || 0
  if (!seen) return '尚无成功采样'
  const age = Math.max(0, Math.floor(Date.now() / 1000) - seen)
  return `上次在线 ${agoText(age)}`
})

const netScopeText = computed(() => {
  const ifaces = props.server.profile?.netIfaces
  if (!ifaces) return ''
  const n = ifaces.split(',').filter(Boolean).length
  return n > 1 ? `物理网卡 ×${n}` : `网卡 ${ifaces}`
})

const netScopeTitle = computed(() => {
  const ifaces = props.server.profile?.netIfaces
  const base = '仅统计真实物理网卡流量，内部虚拟网络与隧道不重复计算'
  return ifaces ? `${base}（当前统计：${ifaces}）` : base
})
</script>

<template>
  <article
    class="bt-card bt-card--hover spot node-card"
    :class="{ 'is-offline': !server.online }"
    v-spotlight
    :aria-label="`节点 ${server.name}`"
  >
    <div class="node-card__head">
      <div class="node-card__os" :class="{ 'is-off': !server.online }" aria-hidden="true">
        <AppIcon name="linux" />
      </div>
      <div class="node-card__titles">
        <RouterLink
          v-if="linkable"
          class="node-card__name node-card__link"
          :title="server.name"
          :aria-label="`${server.name} · 查看详情`"
          :to="`/server/${server.id}`"
        >
          {{ server.name }}
        </RouterLink>
        <div v-else class="node-card__name" :title="server.name">
          {{ server.name }}
          <span v-if="server.isSelf" class="bt-tag bt-tag--info" style="margin-left: 6px">本机</span>
        </div>
        <div class="node-card__meta">
          <AppIcon v-if="server.regionSource === 'auto'" name="pin" aria-hidden="true" />
          <span class="ellipsis">{{ server.region }} · {{ server.profile.os }} · {{ server.profile.arch }}</span>
        </div>
      </div>
      <StatusBadge
        :tone="server.online ? 'success' : 'danger'"
        :label="server.online ? '在线' : '离线'"
        :pulse="server.online"
      />
    </div>

    <div class="node-gauges" role="group" aria-label="资源使用率">
      <div class="gauge-cell">
        <GaugeRing label="CPU" :value="server.metrics.cpu" :size="92" />
        <div class="gauge-cell__label">
          <span>CPU</span>
          <span class="gauge-cell__sub">{{ server.profile.cores }}核</span>
        </div>
      </div>
      <div class="gauge-cell">
        <GaugeRing label="内存" :value="memPct" :size="92" tone="violet" />
        <div class="gauge-cell__label">
          <span>内存</span>
          <span class="gauge-cell__sub">{{ memDetail }}</span>
        </div>
      </div>
      <div class="gauge-cell">
        <GaugeRing label="磁盘" :value="diskPct" :size="92" tone="brand" />
        <div class="gauge-cell__label">
          <span>磁盘</span>
          <span class="gauge-cell__sub">
            {{ fmtSizeShort(server.metrics.diskUsed) }}/{{ fmtSizeShort(server.metrics.diskTotal) }}
          </span>
        </div>
      </div>
    </div>

    <div class="node-net tnum" aria-label="实时吞吐">
      <div class="node-net__cell node-net__cell--up">
        <span class="node-net__dir" aria-hidden="true"><AppIcon name="arrow-up" /></span>
        <span>{{ server.online ? fmtBps(server.metrics.netUp) : '—' }}</span>
      </div>
      <div class="node-net__cell node-net__cell--down">
        <span class="node-net__dir" aria-hidden="true"><AppIcon name="arrow-down" /></span>
        <span>{{ server.online ? fmtBps(server.metrics.netDown) : '—' }}</span>
      </div>
      <div
        v-if="server.trafficToday"
        class="node-net__cell node-net__cell--day"
        title="今日收发字节累计（按日流量记录，实时聚合）"
      >
        <span class="node-net__dir" aria-hidden="true"><AppIcon name="calendar" /></span>
        <span class="node-net__day">
          ↑{{ fmtBytes(server.trafficToday.out) }} · ↓{{ fmtBytes(server.trafficToday.in) }}
        </span>
      </div>
    </div>

    <div v-if="netScopeText" class="node-net-scope" :title="netScopeTitle">
      <AppIcon name="pin" aria-hidden="true" />
      <span class="ellipsis">{{ netScopeText }} · 物理网卡实测</span>
    </div>

    <div
      v-if="hasPower"
      class="node-power"
      :title="`整机 ${fmtWatts(server.power.watts.total)}（CPU ${fmtWatts(server.power.watts.cpu)}）`"
    >
      <div class="node-power__main">
        <AppIcon name="bolt" aria-hidden="true" />
        <span class="node-power__val tnum">{{ fmtWatts(server.power.watts.total) }}</span>
        <span class="node-power__split">CPU {{ fmtWatts(server.power.watts.cpu) }}</span>
        <span v-if="server.power.tempC != null" class="node-power__temp">
          <AppIcon name="temp" aria-hidden="true" />{{ server.power.tempC.toFixed(1) }}°C
        </span>
      </div>
      <div class="node-power__sub">
        <span>{{ fmtGhz(server.power.freqMhz) }}</span>
        <span v-if="server.power.energy">
          月 {{ fmtKwh(server.power.energy.monthKwh) }}
          <template v-if="server.power.energy.estCostMonth != null">
            ≈ {{ fmtCost(server.power.energy.estCostMonth) }}
          </template>
        </span>
      </div>
    </div>
    <div v-else-if="server.power?.enabled" class="node-power--na" :title="powerNoReason">
      <AppIcon name="plug" aria-hidden="true" />
      <span>{{ server.online ? '暂无硬件功耗监测' : '离线期间无功耗读数' }}</span>
    </div>

    <div class="node-spark">
      <div class="node-spark__head">
        <span>CPU 走势 · 最近 {{ Math.max(cpuHistory.length, 0) }} 次采样</span>
        <span class="tnum">负载 {{ server.online ? server.metrics.load.map((l) => l.toFixed(2)).join(' / ') : '—' }}</span>
      </div>
      <SparkLine
        :data="cpuHistory"
        color="#0ea5e9"
        :height="54"
        label="CPU 走势"
        :format="(v) => `${Number(v).toFixed(1)}%`"
      />
      <template v-if="hasPower && powerHistory.length > 0">
        <div class="node-spark__head" style="margin-top: 8px">
          <span>功耗走势 · 近期采样</span>
          <span class="tnum">{{ fmtWatts(server.power.watts.total) }}</span>
        </div>
        <SparkLine
          :data="powerHistory"
          color="#f59e0b"
          :height="42"
          label="功耗走势"
          :format="(v) => `${Number(v).toFixed(1)} W`"
        />
      </template>
    </div>

    <div class="node-card__foot">
      <span class="tnum" title="包含当前全部活跃与等待释放的网络连接">
        TCP {{ server.online ? server.metrics.tcp : '—' }} · UDP {{ server.online ? server.metrics.udp : '—' }} · 进程 {{ server.online ? server.metrics.processes : '—' }}
      </span>
      <span>{{ server.profile.virt }} · {{ server.profile.cores }}核</span>
    </div>
    <div class="node-card__foot" style="border-top: none; padding-top: 0">
      <span>在线时长 {{ server.online ? fmtUptime(server.metrics.uptimeDays) : '—' }}</span>
      <span>{{ server.online ? `更新于 ${agoText(lastUpdated)}` : offlineLabel }}</span>
    </div>
    <RouterLink
      v-if="linkable"
      class="node-card__more"
      :to="`/server/${server.id}`"
      :aria-label="`查看 ${server.name} 历史曲线`"
    >
      详细指标与历史曲线<AppIcon name="arrow-left" class="flip" aria-hidden="true" />
    </RouterLink>
  </article>
</template>
