<!-- ============================================================
     WireGuard 确定性星型拓扑画布（交互式 SVG · 零物理抖动）
     - 现役中心居中，备援中心左上侧虚线待命，成员沿椭圆环均匀排布
     - 支持点击中心/成员节点直达详情抽屉或凭证导出，悬停展示实时指标气泡
     ============================================================ -->
<script setup>
import { computed, ref } from 'vue'
import { fmtBytes } from '../../utils/format'

const props = defineProps({
  network: { type: Object, default: null },
  hubs: { type: Array, default: () => [] },
  peers: { type: Array, default: () => [] },
})

const emit = defineEmits(['select-hub', 'select-peer'])

const hovered = ref(null) // { title, lines[], x, y }

const W = 760
const H = 320
const CX = 380
const CY = 158

const activeHub = computed(() => props.hubs.find((h) => h.is_active) || props.hubs[0] || null)
const standbyHubs = computed(() => props.hubs.filter((h) => h !== activeHub.value))
const activePeers = computed(() => props.peers.filter((p) => p.status !== 'left'))

function peerColor(status) {
  if (status === 'online') return '#10b981'
  if (status === 'offline') return '#f59e0b'
  if (status === 'error') return '#f43f5e'
  return '#64748b'
}

function peerStateText(status) {
  switch (status) {
    case 'online': return '在线'
    case 'offline': return '离线'
    case 'pending': return '待接入'
    case 'joining': return '接入中'
    case 'error': return '异常'
    default: return status || '—'
  }
}

// 计算备援中心位置（左侧或右下侧，避让成员弧）
const standbyPositions = computed(() =>
  standbyHubs.value.map((h, i) => ({
    hub: h,
    x: 108,
    y: i === 0 ? 74 : Math.min(H - 54, 74 + i * 84),
  })),
)

// 将成员沿环绕中心节点的椭圆形轨道均匀排布（避开左上备援角）
const peerPositions = computed(() => {
  const list = activePeers.value
  const n = list.length
  if (!n) return []
  const hasStandby = standbyHubs.value.length > 0
  // SVG Y 轴向下：0°=正右, +90°=正下, +155°=左下, 180°~305°=左上(备援保留区)
  const startDeg = hasStandby ? -55 : -90
  const spanDeg = hasStandby ? 205 : 360
  const step = n === 1 ? 0 : spanDeg / (hasStandby ? Math.max(1, n - 1) : n)
  const rx = 250
  const ry = 104

  return list.map((p, idx) => {
    const deg = n === 1 && hasStandby ? 10 : startDeg + step * idx
    const rad = (deg * Math.PI) / 180
    const x = Math.round(CX + rx * Math.cos(rad))
    const y = Math.round(CY + ry * Math.sin(rad))
    return { peer: p, x, y, color: peerColor(p.status) }
  })
})

function onHoverHub(h, x, y) {
  hovered.value = {
    x,
    y,
    title: `${h.name}（${h.is_active ? '现役中心' : '备援中心'}）`,
    lines: [
      h.endpoint ? `端点 ${h.endpoint}` : `UDP :${h.listen_port}`,
      `状态：${peerStateText(h.status)}${h.is_active ? '' : ' · 待命'}`,
      `本月计费出向：${fmtBytes(h.month_billed)}`,
    ],
  }
}

function onHoverPeer(p, x, y) {
  hovered.value = {
    x,
    y,
    title: `${p.name}（${p.kind === 'device' ? '终端设备' : '服务器'}）`,
    lines: [
      `${p.wg_ip} · ${peerStateText(p.status)}`,
      `↓ ${fmtBytes(p.rx_bytes)} · ↑ ${fmtBytes(p.tx_bytes)}`,
    ],
  }
}

function clearHover() {
  hovered.value = null
}
</script>

<template>
  <div class="mesh-topo-canvas" @mouseleave="clearHover">
    <svg
      class="mesh-topo-svg"
      :viewBox="`0 0 ${W} ${H}`"
      role="img"
      aria-label="WireGuard 星型组网拓扑"
    >
      <defs>
        <radialGradient id="hubGlow" cx="50%" cy="50%" r="50%">
          <stop offset="0%" stop-color="#38bdf8" stop-opacity="0.34" />
          <stop offset="100%" stop-color="#38bdf8" stop-opacity="0" />
        </radialGradient>
      </defs>

      <!-- 主备同步虚线连线 -->
      <g v-for="sp in standbyPositions" :key="'sb-link-' + sp.hub.server_id">
        <line
          v-if="activeHub"
          :x1="CX"
          :y1="CY"
          :x2="sp.x"
          :y2="sp.y"
          class="mesh-topo-link"
          stroke="#8b5cf6"
          stroke-width="1.8"
          stroke-dasharray="5 5"
          stroke-opacity="0.7"
        />
        <text
          v-if="activeHub"
          :x="(CX + sp.x) / 2"
          :y="(CY + sp.y) / 2 - 6"
          text-anchor="middle"
          font-size="10"
          fill="#7c3aed"
        >
          主备容灾
        </text>
      </g>

      <!-- 中心 ↔ 成员星型连线 -->
      <line
        v-for="pp in peerPositions"
        :key="'link-' + pp.peer.id"
        :x1="CX"
        :y1="CY"
        :x2="pp.x"
        :y2="pp.y"
        class="mesh-topo-link"
        :stroke="pp.color"
        :stroke-width="pp.peer.status === 'online' ? 2 : 1.3"
        :stroke-dasharray="pp.peer.status === 'online' ? undefined : '4 4'"
        :stroke-opacity="hovered && hovered.title.startsWith(pp.peer.name) ? 0.95 : 0.45"
      />

      <!-- 备援中心节点 -->
      <g
        v-for="sp in standbyPositions"
        :key="'sb-' + sp.hub.server_id"
        class="mesh-topo-node"
        @click="emit('select-hub', sp.hub)"
        @mouseenter="onHoverHub(sp.hub, sp.x, sp.y)"
      >
        <circle :cx="sp.x" :cy="sp.y" r="22" fill="#ede9fe" stroke="#8b5cf6" stroke-width="2" />
        <text :x="sp.x" :y="sp.y + 4" text-anchor="middle" font-size="11" font-weight="600" fill="#6d28d9">
          备援
        </text>
        <text :x="sp.x" :y="sp.y + 36" text-anchor="middle" font-size="11" font-weight="600" fill="#101a2e">
          {{ sp.hub.name }}
        </text>
        <text :x="sp.x" :y="sp.y + 49" text-anchor="middle" font-size="10" fill="#66708c">
          :{{ sp.hub.listen_port }}
        </text>
      </g>

      <!-- 现役中心节点 -->
      <g
        v-if="activeHub"
        class="mesh-topo-node"
        @click="emit('select-hub', activeHub)"
        @mouseenter="onHoverHub(activeHub, CX, CY)"
      >
        <circle :cx="CX" :cy="CY" r="46" fill="url(#hubGlow)" />
        <circle :cx="CX" :cy="CY" r="28" fill="#0ea5e9" stroke="#ffffff" stroke-width="2.5" />
        <text :x="CX" :y="CY - 2" text-anchor="middle" font-size="11" font-weight="700" fill="#ffffff">
          现役中心
        </text>
        <text :x="CX" :y="CY + 11" text-anchor="middle" font-size="10" fill="#e0f2fe">
          :{{ activeHub.listen_port }}
        </text>
        <text :x="CX" :y="CY + 44" text-anchor="middle" font-size="12" font-weight="600" fill="#101a2e">
          {{ activeHub.name }}
        </text>
        <text v-if="network" :x="CX" :y="CY + 57" text-anchor="middle" font-size="10" fill="#66708c">
          {{ network.hub_ip }}
        </text>
      </g>

      <!-- 成员与终端设备节点 -->
      <g
        v-for="pp in peerPositions"
        :key="'peer-' + pp.peer.id"
        class="mesh-topo-node"
        @click="emit('select-peer', pp.peer)"
        @mouseenter="onHoverPeer(pp.peer, pp.x, pp.y)"
      >
        <circle
          :cx="pp.x"
          :cy="pp.y"
          :r="pp.peer.kind === 'device' ? 14 : 17"
          fill="#ffffff"
          :stroke="pp.color"
          stroke-width="2.5"
        />
        <circle :cx="pp.x" :cy="pp.y" r="4.5" :fill="pp.color" />
        <text
          :x="pp.x"
          :y="pp.y + (pp.peer.kind === 'device' ? 27 : 30)"
          text-anchor="middle"
          font-size="11"
          font-weight="600"
          fill="#101a2e"
        >
          {{ pp.peer.name }}
        </text>
        <text
          :x="pp.x"
          :y="pp.y + (pp.peer.kind === 'device' ? 39 : 42)"
          text-anchor="middle"
          font-size="10"
          fill="#66708c"
        >
          {{ pp.peer.wg_ip }}
        </text>
      </g>
    </svg>

    <!-- 右上角静态图例 -->
    <div class="topo-legend">
      <span><i style="background:#0ea5e9" />现役中心</span>
      <span v-if="standbyHubs.length"><i style="background:#8b5cf6" />备援中心</span>
      <span><i style="background:#10b981" />在线</span>
      <span><i style="background:#f59e0b" />离线</span>
      <span><i style="background:#64748b" />待接入</span>
    </div>

    <!-- 悬停气泡 -->
    <div
      v-if="hovered"
      class="topo-tip"
      :style="{
        left: `${Math.min(76, Math.max(12, (hovered.x / W) * 100))}%`,
        top: `${hovered.y > H * 0.55 ? ((hovered.y - 78) / H) * 100 : ((hovered.y + 32) / H) * 100}%`,
      }"
    >
      <strong>{{ hovered.title }}</strong>
      <div v-for="(line, i) in hovered.lines" :key="i">{{ line }}</div>
    </div>
  </div>
</template>

<style scoped>
.topo-legend {
  position: absolute;
  top: 10px;
  right: 12px;
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  padding: 4px 10px;
  border-radius: var(--bt-radius-pill);
  background: rgba(255, 255, 255, 0.85);
  border: 1px solid var(--bt-border);
  font-size: 11px;
  color: var(--bt-text-2);
}
.topo-legend span {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}
.topo-legend i {
  width: 7px;
  height: 7px;
  border-radius: 50%;
}
.topo-tip {
  position: absolute;
  transform: translateX(-50%);
  pointer-events: none;
  padding: 7px 11px;
  border-radius: var(--bt-radius-md);
  background: rgba(255, 255, 255, 0.96);
  border: 1px solid var(--bt-glass-border);
  box-shadow: var(--bt-shadow-dropdown);
  font-size: 11px;
  color: var(--bt-text-2);
  white-space: nowrap;
  z-index: 5;
}
.topo-tip strong {
  display: block;
  margin-bottom: 2px;
  color: var(--bt-text-1);
}
</style>
