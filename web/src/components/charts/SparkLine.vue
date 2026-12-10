<!-- ============================================================
     迷你走势线（轻量 SVG，卡片级）
     - 真实历史点不足 2 个时诚实呈现采样提示/单点基线，不空白也不伪造波动
     - 面积 = 顶部同色渐变渐隐；末端实时脉冲点
     ============================================================ -->
<script setup>
import { computed, useId } from 'vue'

const props = defineProps({
  data: { type: Array, required: true },
  color: { type: String, default: '#0ea5e9' },
  height: { type: Number, default: 56 },
  label: { type: String, default: '走势' },
  format: { type: Function, default: (v) => String(v) },
})

const W = 300
const H = 48
const gid = `spark-${useId()}`

const cleanData = computed(() =>
  (props.data || []).filter((v) => v != null && Number.isFinite(Number(v))).map(Number),
)

const maxVal = computed(() => Math.max(5, ...cleanData.value) * 1.15)

const points = computed(() => {
  const list = cleanData.value
  if (list.length === 1) {
    const y = H - (list[0] / maxVal.value) * (H - 8) - 4
    return [{ x: W / 2, y }]
  }
  if (list.length < 2) return []
  const stepX = W / (list.length - 1)
  return list.map((v, i) => ({
    x: i * stepX,
    y: H - (v / maxVal.value) * (H - 8) - 4,
  }))
})

const path = computed(() =>
  points.value.length >= 2
    ? points.value.map((p, i) => `${i === 0 ? 'M' : 'L'}${p.x.toFixed(2)},${p.y.toFixed(2)}`).join(' ')
    : '',
)

const area = computed(() => (path.value ? `${path.value} L${W},${H} L0,${H} Z` : ''))

const last = computed(() => points.value[points.value.length - 1] || null)

const tip = computed(() => {
  if (!cleanData.value.length) return `${props.label}：暂无采样`
  const cur = cleanData.value[cleanData.value.length - 1]
  const peak = Math.max(...cleanData.value)
  return `${props.label}（近 ${cleanData.value.length} 次）：最新 ${props.format(cur)}，峰值 ${props.format(peak)}`
})
</script>

<template>
  <div class="spark-wrap" role="img" :aria-label="tip" :title="tip">
    <svg
      :viewBox="`0 0 ${W} ${H}`"
      preserveAspectRatio="none"
      aria-hidden="true"
      class="spark-svg"
      :style="{ height: height + 'px' }"
    >
      <defs>
        <linearGradient :id="gid" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" :stop-color="color" stop-opacity="0.22" />
          <stop offset="100%" :stop-color="color" stop-opacity="0" />
        </linearGradient>
      </defs>
      <line
        x1="0"
        :y1="H / 2"
        :x2="W"
        :y2="H / 2"
        stroke="rgba(100, 116, 160, 0.16)"
        stroke-width="1"
        stroke-dasharray="3 4"
        vector-effect="non-scaling-stroke"
      />
      <path v-if="area" :d="area" :fill="`url(#${gid})`" class="spark-area" />
      <path
        v-if="path"
        :d="path"
        fill="none"
        :stroke="color"
        stroke-width="1.8"
        stroke-linejoin="round"
        stroke-linecap="round"
        vector-effect="non-scaling-stroke"
        class="spark-line"
      />
      <g v-if="last" class="spark-end">
        <circle :cx="last.x" :cy="last.y" r="5" :fill="color" opacity="0.2" class="spark-end__halo" />
        <circle :cx="last.x" :cy="last.y" r="2.4" :fill="color" />
      </g>
    </svg>
    <span v-if="cleanData.length < 2" class="spark-hint">
      {{ cleanData.length === 1 ? '首帧已采 · 等待下轮连线' : '暂无历史走势' }}
    </span>
  </div>
</template>

<style scoped>
.spark-wrap {
  position: relative;
}
.spark-svg {
  width: 100%;
  display: block;
  border-radius: 10px;
  background: linear-gradient(180deg, rgba(244, 247, 253, 0.65), rgba(255, 255, 255, 0.35));
}
.spark-hint {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  font-size: 11px;
  color: var(--bt-text-4);
  pointer-events: none;
}
.spark-line {
  animation: spark-draw 0.55s cubic-bezier(0.22, 1, 0.36, 1) both;
}
.spark-area {
  animation: spark-fade 0.5s ease both;
}
.spark-end__halo {
  transform-box: fill-box;
  transform-origin: center;
  animation: spark-halo 2.2s cubic-bezier(0.22, 1, 0.36, 1) infinite;
}
@keyframes spark-draw {
  from { clip-path: inset(0 100% 0 0); }
  to { clip-path: inset(0 0 0 0); }
}
@keyframes spark-fade {
  from { opacity: 0; }
  to { opacity: 1; }
}
@keyframes spark-halo {
  0% { transform: scale(0.75); opacity: 0.45; }
  75%, 100% { transform: scale(2.1); opacity: 0; }
}
</style>
