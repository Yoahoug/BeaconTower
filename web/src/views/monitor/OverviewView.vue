<!-- ============================================================
     总览页（Sky Glass v3.0）
     - 8 枚客观指标卡 + 真实历史回填的全网趋势（含均值/峰值与时间轴）
     - 网格卡片 / 紧凑表格双视图切换 + 多维度排序 + 状态统计过滤
     ============================================================ -->
<script setup>
import { computed, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { useMonitorStore } from '../../stores/monitor'
import { useUiStore } from '../../stores/ui'
import NodeCard from '../../components/monitor/NodeCard.vue'
import TrendChart from '../../components/charts/TrendChart.vue'
import TweenNumber from '../../components/ui/TweenNumber.vue'
import StatusBadge from '../../components/ui/StatusBadge.vue'
import StateEmpty from '../../components/ui/StateEmpty.vue'
import StateError from '../../components/ui/StateError.vue'
import StateSkeleton from '../../components/ui/StateSkeleton.vue'
import AppIcon from '../../components/AppIcon.vue'
import { fmtBps, fmtWatts, fmtKwh, fmtCost, agoText, fmtBytes, fmtSizeShort, fmtUptime } from '../../utils/format'

const monitor = useMonitorStore()
const ui = useUiStore()
const router = useRouter()

const chartTab = ref('all') // all | net | power

const netSeries = computed(() => [
  { name: '上行', color: '#0ea5e9', data: monitor.netUp, fill: true },
  { name: '下行', color: '#8b5cf6', data: monitor.netDown, fill: true },
])

const powerSeries = computed(() => [
  { name: '全网功率', color: '#f59e0b', data: monitor.watts, fill: true },
])

function statsOf(arr) {
  const nums = (arr || []).filter((v) => v != null && Number.isFinite(Number(v))).map(Number)
  if (!nums.length) return { avg: 0, max: 0 }
  const sum = nums.reduce((a, b) => a + b, 0)
  return { avg: sum / nums.length, max: Math.max(...nums) }
}

const netUpStats = computed(() => statsOf(monitor.netUp))
const netDownStats = computed(() => statsOf(monitor.netDown))
const wattStats = computed(() => statsOf(monitor.watts))

const statusCounts = computed(() => ({
  all: monitor.servers.length,
  online: monitor.summary.online,
  offline: monitor.summary.offline,
}))
</script>

<template>
  <div>
    <div class="page-head">
      <div>
        <h1>服务器状态总览</h1>
        <p class="page-head__desc tnum">
          共 {{ monitor.summary.total }} 个节点 · 每 {{ monitor.intervalS }} 秒自动采集 ·
          更新于 {{ agoText(monitor.secondsSinceUpdate) }}
        </p>
      </div>
    </div>

    <StateSkeleton v-if="monitor.status === 'loading'" :rows="5" />
    <div v-else-if="monitor.status === 'error' && monitor.needLogin" class="bt-card">
      <StateEmpty
        title="需登录查看"
        :desc="monitor.error || '私有模式下总览仅管理员可见，登录后继续浏览。'"
      >
        <RouterLink class="bt-btn bt-btn--primary bt-btn--sm" to="/admin/login">前往登录</RouterLink>
      </StateEmpty>
    </div>
    <StateError
      v-else-if="monitor.status === 'error'"
      :message="monitor.error || '数据加载失败'"
      @retry="monitor.retry()"
    />

    <template v-else>
      <section class="kpi-strip tnum" aria-label="全网关键指标">
        <div class="kpi-card kpi-card--violet spot bt-enter" style="--i: 0" v-spotlight>
          <div class="kpi-card__label"><AppIcon name="layers" aria-hidden="true" />服务器总数</div>
          <div class="kpi-card__value">
            <TweenNumber :value="monitor.summary.total" />
          </div>
          <div class="kpi-card__sub">全部纳管节点</div>
        </div>

        <div
          class="kpi-card spot bt-enter"
          style="--i: 1"
          :class="monitor.summary.offline ? 'kpi-card--danger' : 'kpi-card--success'"
          v-spotlight
        >
          <div class="kpi-card__label"><AppIcon name="globe" aria-hidden="true" />在线节点</div>
          <div class="kpi-card__value">
            <TweenNumber :value="monitor.summary.online" /><span class="unit"> / {{ monitor.summary.total }}</span>
          </div>
          <div class="kpi-card__sub">
            {{ monitor.summary.offline ? `${monitor.summary.offline} 台离线` : '全部在线' }}
          </div>
        </div>

        <div class="kpi-card kpi-card--brand spot bt-enter" style="--i: 2" v-spotlight>
          <div class="kpi-card__label"><AppIcon name="arrow-up" aria-hidden="true" />全网上行</div>
          <div class="kpi-card__value">
            <TweenNumber :value="monitor.summary.upBps" :format="fmtBps" />
          </div>
          <div class="kpi-card__sub">实时物理口出站</div>
        </div>

        <div class="kpi-card kpi-card--violet spot bt-enter" style="--i: 3" v-spotlight>
          <div class="kpi-card__label"><AppIcon name="arrow-down" aria-hidden="true" />全网下行</div>
          <div class="kpi-card__value">
            <TweenNumber :value="monitor.summary.downBps" :format="fmtBps" />
          </div>
          <div class="kpi-card__sub">实时物理口入站</div>
        </div>

        <div class="kpi-card kpi-card--success spot bt-enter" style="--i: 4" v-spotlight>
          <div class="kpi-card__label"><AppIcon name="calendar" aria-hidden="true" />今日流量</div>
          <div class="kpi-card__value">
            <TweenNumber
              v-if="monitor.summary.dayMeasured"
              :value="monitor.summary.dayIn + monitor.summary.dayOut"
              :format="fmtBytes"
            />
            <template v-else>—</template>
          </div>
          <div class="kpi-card__sub">
            <template v-if="monitor.summary.dayMeasured">
              ↑ {{ fmtBytes(monitor.summary.dayOut) }} · ↓ {{ fmtBytes(monitor.summary.dayIn) }}
            </template>
            <template v-else>按日流量记录累积中</template>
          </div>
        </div>

        <div class="kpi-card kpi-card--warn spot bt-enter" style="--i: 5" v-spotlight>
          <div class="kpi-card__label"><AppIcon name="bolt" aria-hidden="true" />实时功耗</div>
          <div class="kpi-card__value">
            <TweenNumber
              v-if="monitor.summary.measuredCount"
              :value="monitor.summary.watts"
              :format="fmtWatts"
            />
            <template v-else>—</template>
          </div>
          <div class="kpi-card__sub">
            {{ monitor.summary.measuredCount ? `${monitor.summary.measuredCount} 台硬件可测` : '暂无可测机型' }}
          </div>
        </div>

        <div class="kpi-card kpi-card--brand spot bt-enter" style="--i: 6" v-spotlight>
          <div class="kpi-card__label"><AppIcon name="sparkles" aria-hidden="true" />本月用电</div>
          <div class="kpi-card__value">
            <TweenNumber
              v-if="monitor.summary.measuredCount"
              :value="monitor.summary.monthKwh"
              :format="fmtKwh"
            />
            <template v-else>—</template>
          </div>
          <div class="kpi-card__sub">
            {{ monitor.summary.measuredCount ? '基于硬件传感器实时累计' : '暂无可测机型' }}
          </div>
        </div>

        <div class="kpi-card kpi-card--violet spot bt-enter" style="--i: 7" v-spotlight>
          <div class="kpi-card__label"><AppIcon name="calendar" aria-hidden="true" />本月电费</div>
          <div class="kpi-card__value">
            <TweenNumber
              v-if="monitor.summary.costMeasured"
              :value="monitor.summary.estCostMonth"
              :format="fmtCost"
            />
            <template v-else>—</template>
          </div>
          <div class="kpi-card__sub">
            <template v-if="!monitor.summary.measuredCount">暂无可测机型</template>
            <template v-else-if="monitor.summary.costMeasured">按当前设定电价估算</template>
            <template v-else>电费未公开</template>
          </div>
        </div>
      </section>

      <!-- 全网趋势：真实样本点 + 时间戳 + 客观统计 -->
      <section class="bt-card trend-panel" aria-label="全网趋势">
        <div class="bt-card__head">
          <div>
            <div class="bt-card__title">
              全网实时走势 · 最近 {{ monitor.timestamps.length }} 次采集
            </div>
          </div>
          <div class="bt-seg" role="group" aria-label="趋势视图切换">
            <button
              type="button"
              class="bt-seg__item"
              :aria-pressed="chartTab === 'all'"
              @click="chartTab = 'all'"
            >
              全部
            </button>
            <button
              type="button"
              class="bt-seg__item"
              :aria-pressed="chartTab === 'net'"
              @click="chartTab = 'net'"
            >
              仅吞吐
            </button>
            <button
              v-if="monitor.summary.measuredCount"
              type="button"
              class="bt-seg__item"
              :aria-pressed="chartTab === 'power'"
              @click="chartTab = 'power'"
            >
              仅功耗
            </button>
          </div>
        </div>
        <div class="bt-card__body">
          <div class="chart-stats-bar tnum">
            <span><i class="lg up" style="display:inline-block;margin-right:6px" />上行当前 <strong>{{ fmtBps(monitor.summary.upBps) }}</strong> · 均值 <strong>{{ fmtBps(netUpStats.avg) }}</strong> · 峰值 <strong>{{ fmtBps(netUpStats.max) }}</strong></span>
            <span><i class="lg down" style="display:inline-block;margin-right:6px" />下行当前 <strong>{{ fmtBps(monitor.summary.downBps) }}</strong> · 均值 <strong>{{ fmtBps(netDownStats.avg) }}</strong> · 峰值 <strong>{{ fmtBps(netDownStats.max) }}</strong></span>
            <span v-if="monitor.summary.measuredCount">
              <i class="lg power" style="display:inline-block;margin-right:6px" />功耗当前 <strong>{{ fmtWatts(monitor.summary.watts) }}</strong> · 均值 <strong>{{ fmtWatts(wattStats.avg) }}</strong> · 峰值 <strong>{{ fmtWatts(wattStats.max) }}</strong>
            </span>
          </div>

          <TrendChart
            v-if="chartTab !== 'power'"
            :series="netSeries"
            :timestamps="monitor.timestamps"
            :height="chartTab === 'net' ? 280 : 210"
            group="overview"
            label="全网吞吐趋势"
            :y-formatter="fmtBps"
          />

          <template v-if="monitor.summary.measuredCount && chartTab !== 'net'">
            <div v-if="chartTab === 'all'" class="trend-legend tnum" style="margin: 12px 0 4px">
              <span><i class="lg power" />全网实测功耗 · {{ monitor.summary.watts.toFixed(1) }} W</span>
            </div>
            <TrendChart
              :series="powerSeries"
              :timestamps="monitor.timestamps"
              :height="chartTab === 'power' ? 250 : 120"
              group="overview"
              label="全网功耗趋势"
              :y-formatter="(v) => `${Number(v).toFixed(1)} W`"
            />
          </template>
        </div>
      </section>

      <!-- 搜索 + 状态筛选 + 排序 + 视图切换 -->
      <div class="node-toolbar" role="search">
        <input
          :value="monitor.query"
          type="search"
          class="bt-input node-search"
          placeholder="搜索名称 / 地区 / 标签"
          aria-label="搜索节点"
          @input="monitor.setQuery($event.target.value)"
        />
        <div class="bt-seg" role="group" aria-label="按状态筛选">
          <button
            type="button"
            class="bt-seg__item tnum"
            :aria-pressed="monitor.statusFilter === 'all'"
            @click="monitor.setStatusFilter('all')"
          >
            全部 ({{ statusCounts.all }})
          </button>
          <button
            type="button"
            class="bt-seg__item tnum"
            :aria-pressed="monitor.statusFilter === 'online'"
            @click="monitor.setStatusFilter('online')"
          >
            在线 ({{ statusCounts.online }})
          </button>
          <button
            type="button"
            class="bt-seg__item tnum"
            :aria-pressed="monitor.statusFilter === 'offline'"
            @click="monitor.setStatusFilter('offline')"
          >
            离线 ({{ statusCounts.offline }})
          </button>
        </div>

        <div class="node-toolbar-sort">
          <select
            :value="monitor.sortBy"
            class="bt-input"
            style="width: auto; min-width: 126px"
            aria-label="排序方式"
            @change="monitor.setSortBy($event.target.value)"
          >
            <option value="default">默认排序</option>
            <option value="cpu">按 CPU 降序</option>
            <option value="mem">按内存占比</option>
            <option value="net">按实时吞吐</option>
            <option value="power">按整机功耗</option>
          </select>

          <div class="bt-seg" role="group" aria-label="布局模式">
            <button
              type="button"
              class="bt-seg__item"
              :aria-pressed="ui.viewMode === 'grid'"
              title="卡片网格视图"
              @click="ui.setViewMode('grid')"
            >
              <AppIcon name="grid" />
            </button>
            <button
              type="button"
              class="bt-seg__item"
              :aria-pressed="ui.viewMode === 'compact'"
              title="紧凑表格视图"
              @click="ui.setViewMode('compact')"
            >
              <AppIcon name="list" />
            </button>
          </div>
        </div>
      </div>

      <!-- 节点列表 -->
      <template v-if="monitor.filteredServers.length">
        <div v-if="ui.viewMode === 'grid'" class="node-grid">
          <NodeCard
            v-for="(s, i) in monitor.filteredServers"
            :key="s.id"
            :server="s"
            :last-updated="monitor.secondsSinceUpdate"
            :style="{ '--i': Math.min(i, 11) }"
            class="bt-enter"
          />
        </div>

        <div v-else class="bt-table-wrap bt-enter">
          <table class="bt-table tnum">
            <thead>
              <tr>
                <th>节点</th>
                <th>状态</th>
                <th class="num">CPU</th>
                <th class="num">内存</th>
                <th class="num">磁盘</th>
                <th class="num">上行</th>
                <th class="num">下行</th>
                <th class="num">今日流量</th>
                <th class="num">功耗</th>
                <th class="num">在线时长</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="s in monitor.filteredServers"
                :key="s.id"
                style="cursor: pointer"
                @click="router.push(`/server/${s.id}`)"
              >
                <td>
                  <strong>{{ s.name }}</strong>
                  <div style="font-size: 11px; color: var(--bt-text-3)">
                    {{ s.region }} · {{ s.profile.cores }}核 · {{ s.profile.os }}
                  </div>
                </td>
                <td>
                  <StatusBadge
                    :tone="s.online ? 'success' : 'danger'"
                    :label="s.online ? '在线' : '离线'"
                    :pulse="s.online"
                  />
                </td>
                <td class="num">{{ s.online ? `${s.metrics.cpu.toFixed(1)}%` : '—' }}</td>
                <td class="num">
                  {{
                    s.online && s.metrics.memTotal
                      ? `${fmtSizeShort(s.metrics.memUsed)} / ${fmtSizeShort(s.metrics.memTotal)}`
                      : '—'
                  }}
                </td>
                <td class="num">
                  {{
                    s.online && s.metrics.diskTotal
                      ? `${fmtSizeShort(s.metrics.diskUsed)} / ${fmtSizeShort(s.metrics.diskTotal)}`
                      : '—'
                  }}
                </td>
                <td class="num">{{ s.online ? fmtBps(s.metrics.netUp) : '—' }}</td>
                <td class="num">{{ s.online ? fmtBps(s.metrics.netDown) : '—' }}</td>
                <td class="num">
                  {{ s.trafficToday ? fmtBytes(s.trafficToday.in + s.trafficToday.out) : '—' }}
                </td>
                <td class="num">
                  {{ s.online && s.power?.rapl ? fmtWatts(s.power.watts.total) : '—' }}
                </td>
                <td class="num">{{ s.online ? fmtUptime(s.metrics.uptimeDays) : '—' }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>

      <div v-else class="bt-card">
        <StateEmpty title="没有匹配的节点" desc="尝试更换关键词或状态筛选。" icon="search">
          <button
            class="bt-btn bt-btn--default bt-btn--sm"
            type="button"
            @click="monitor.setQuery(''); monitor.setStatusFilter('all')"
          >
            <AppIcon name="refresh" aria-hidden="true" />清除筛选
          </button>
        </StateEmpty>
      </div>
    </template>
  </div>
</template>
