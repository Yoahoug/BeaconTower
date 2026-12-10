<!-- ============================================================
     ECharts 趋势图（按需引入 · Sky Glass v3.0）
     - 增量合并更新（notMerge 仅在序列结构变更时触发），SSE 实时刷新丝滑不闪跳
     - connectNulls=false 诚实呈现离线断点；支持 timestamps / xLabels 真实时间轴
     - 支持 group 联动十字准星，白色玻璃浮层提示
     ============================================================ -->
<script setup>
import { ref, watch, onMounted, onUnmounted, computed } from 'vue'
import * as echarts from 'echarts/core'
import { LineChart } from 'echarts/charts'
import { GridComponent, TooltipComponent, LegendComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import { fmtTimeClock } from '../../utils/format'
import { currentThemeId } from '../../theme'

echarts.use([LineChart, GridComponent, TooltipComponent, LegendComponent, CanvasRenderer])

const props = defineProps({
  // [{ name, color: '#rrggbb', data: (number|null)[], fill?: boolean }]
  series: { type: Array, required: true },
  height: { type: Number, default: 240 },
  xLabels: { type: Array, default: null },
  timestamps: { type: Array, default: null }, // 秒级时间戳数组
  yFormatter: { type: Function, default: null },
  yMin: { type: Number, default: null },
  label: { type: String, default: '趋势图' },
  group: { type: String, default: '' },
})

const chartDom = ref(null)
let chart = null
let lastSchemaSig = ''

const fmtVal = (v) => {
  if (v == null || !Number.isFinite(Number(v))) return '—'
  return props.yFormatter ? props.yFormatter(v) : String(Math.round(Number(v) * 10) / 10)
}

const a11yLabel = computed(() =>
  `${props.label}：${props.series
    .map((s) => {
      const valid = [...(s.data || [])].reverse().find((x) => x != null)
      return valid != null ? `${s.name}最新 ${fmtVal(valid)}` : `${s.name}暂无数据`
    })
    .join('；')}`,
)

const labels = computed(() => {
  const n = props.series[0]?.data?.length || 0
  if (props.xLabels?.length === n) return props.xLabels
  if (props.timestamps?.length === n) {
    return props.timestamps.map((ts) => fmtTimeClock(ts, true))
  }
  return Array.from({ length: n }, (_, i) => (i === n - 1 ? '最新' : `${n - 1 - i} 次前`))
})

function labelInterval(index) {
  const n = labels.value.length
  if (n <= 10) return true
  const narrow = (chartDom.value?.clientWidth || 0) < 520
  const step = Math.max(1, Math.ceil(n / (narrow ? 4 : 7)))
  return index === 0 || index === n - 1 || index % step === 0
}

function hexA(hex, alpha) {
  const m = /^#?([0-9a-f]{6})$/i.exec(hex || '')
  if (!m) return hex
  const n = parseInt(m[1], 16)
  return `rgba(${(n >> 16) & 255}, ${(n >> 8) & 255}, ${n & 255}, ${alpha})`
}

function chartPalette() {
  const mode = currentThemeId.value || 'classic'
  if (mode === 'midnight') {
    return {
      tooltipBg: 'rgba(15, 23, 42, 0.96)',
      tooltipBorder: 'rgba(148, 163, 184, 0.28)',
      tooltipText: '#f1f5f9',
      pointer: 'rgba(56, 189, 248, 0.45)',
      axisLine: 'rgba(148, 163, 184, 0.22)',
      axisLabel: '#94a3b8',
      splitLine: 'rgba(148, 163, 184, 0.12)',
    }
  }
  if (mode === 'toy') {
    return {
      tooltipBg: '#ffffff',
      tooltipBorder: '#26324d',
      tooltipText: '#0f172a',
      pointer: 'rgba(37, 99, 235, 0.45)',
      axisLine: '#cbd5e1',
      axisLabel: '#475569',
      splitLine: 'rgba(100, 116, 139, 0.14)',
    }
  }
  return {
    tooltipBg: 'rgba(255, 255, 255, 0.94)',
    tooltipBorder: 'rgba(23, 32, 64, 0.09)',
    tooltipText: '#101a2e',
    pointer: 'rgba(14, 165, 233, 0.38)',
    axisLine: 'rgba(23, 32, 64, 0.12)',
    axisLabel: '#9aa3bc',
    splitLine: 'rgba(23, 32, 64, 0.06)',
  }
}

function render() {
  if (!chart) return
  const pal = chartPalette()
  const schemaSig = props.series.map((s) => `${s.name}:${s.color}:${!!s.fill}`).join('|')
  const schemaChanged = schemaSig !== lastSchemaSig
  lastSchemaSig = schemaSig

  chart.setOption(
    {
      animationDuration: 480,
      animationEasing: 'cubicOut',
      animationDurationUpdate: 420,
      animationEasingUpdate: 'cubicOut',
      grid: { left: 8, right: 14, top: 14, bottom: 6, containLabel: true },
      legend: { show: false },
      tooltip: {
        trigger: 'axis',
        confine: true,
        backgroundColor: pal.tooltipBg,
        borderColor: pal.tooltipBorder,
        textStyle: { color: pal.tooltipText, fontSize: 12 },
        axisPointer: {
          type: 'line',
          lineStyle: { color: pal.pointer, width: 1, type: 'dashed' },
        },
        extraCssText:
          'backdrop-filter: blur(14px); border-radius: 12px; box-shadow: 0 8px 28px -6px rgba(15,23,42,.24); padding: 8px 12px;',
        valueFormatter: (v) => fmtVal(v),
      },
      xAxis: {
        type: 'category',
        boundaryGap: false,
        data: labels.value,
        axisLine: { lineStyle: { color: pal.axisLine } },
        axisTick: { show: false },
        axisLabel: { color: pal.axisLabel, fontSize: 11, hideOverlap: true, interval: labelInterval },
      },
      yAxis: {
        type: 'value',
        min: props.yMin ?? undefined,
        splitLine: { lineStyle: { color: pal.splitLine } },
        axisLabel: {
          color: pal.axisLabel,
          fontSize: 11,
          formatter: (v) => (props.yFormatter ? props.yFormatter(v) : v),
        },
      },
      series: props.series.map((s) => ({
        name: s.name,
        type: 'line',
        data: s.data,
        connectNulls: false,
        showSymbol: (s.data?.length || 0) <= 3,
        symbolSize: 5,
        smooth: 0.3,
        sampling: 'lttb',
        lineStyle: {
          width: 2.4,
          color: s.color,
          shadowColor: hexA(s.color, 0.28),
          shadowBlur: 7,
          shadowOffsetY: 3,
        },
        itemStyle: { color: s.color },
        areaStyle: s.fill
          ? {
              color: {
                type: 'linear',
                x: 0,
                y: 0,
                x2: 0,
                y2: 1,
                colorStops: [
                  { offset: 0, color: hexA(s.color, 0.22) },
                  { offset: 1, color: hexA(s.color, 0.015) },
                ],
              },
            }
          : undefined,
        emphasis: { focus: 'series' },
      })),
    },
    { notMerge: schemaChanged },
  )
}

let ro = null

onMounted(() => {
  chart = echarts.init(chartDom.value)
  if (props.group) {
    chart.group = props.group
    echarts.connect(props.group)
  }
  render()
  ro = new ResizeObserver(() => chart?.resize())
  if (chartDom.value?.parentElement) ro.observe(chartDom.value.parentElement)
  window.addEventListener('resize', onResize)
})

function onResize() {
  chart?.resize()
}

onUnmounted(() => {
  window.removeEventListener('resize', onResize)
  ro?.disconnect()
  chart?.dispose()
  chart = null
})

watch(() => props.series, render)
watch(() => props.timestamps, render)
watch(() => props.xLabels, render)
watch(() => props.yFormatter, render)
watch(() => props.yMin, render)
watch(currentThemeId, render)
</script>

<template>
  <div
    ref="chartDom"
    class="chart-box"
    :style="{ height: height + 'px', minHeight: height + 'px' }"
    role="img"
    :aria-label="a11yLabel"
  />
</template>
