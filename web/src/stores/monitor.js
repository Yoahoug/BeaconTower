// ============================================================
// BeaconTower · 监控数据 Store（Pinia）
// - 首屏并行拉取 /public/servers、/public/summary、/public/recent?limit=40
//   真实回填总览吞吐/功耗历史及每节点 CPU/功耗 Sparkline，杜绝伪造平线；
// - SSE 实时增量推流（断线自动指数退避重连 + 轮询兜底），按 sample.ts 去重；
// - 秒级精确刷新时钟 + 支持后端动态采集间隔 interval_s；
// - 支持手动暂停/恢复实时流与立即刷新，支持多维度排序与过滤。
// ============================================================
import { defineStore } from 'pinia'
import { http } from '../api/http'
import { monitorClient } from '../api/monitor'

const HISTORY_LEN = 40
const SSE_RETRY_BASE_MS = 3000
const SSE_RETRY_MAX_MS = 30000
const FRP_REFRESH_MS = 60000
const WG_REFRESH_MS = 60000

const OFFLINE_CACHE_KEY = 'beacontower.snapshot.v1'
const OFFLINE_CACHE_MAX_AGE_S = 7 * 86400

const GB = 1024 ** 3
const DAY_S = 86400

function num(v, d = 0) {
  const n = Number(v)
  return Number.isFinite(n) ? n : d
}

function round1(v) {
  return Math.round(num(v, 0) * 10) / 10
}

function str(v, d = '') {
  return typeof v === 'string' ? v : d
}

function arr(v) {
  return Array.isArray(v) ? v.filter((x) => typeof x === 'string') : []
}

// 从 /public/recent 的真实历史样本重建总览多节点对齐序列
function buildOverviewSeries(recentMap, intervalS, limit = HISTORY_LEN) {
  let step = Math.max(5, num(intervalS, 10))
  const diffs = []
  for (const rawPts of Object.values(recentMap || {})) {
    if (!Array.isArray(rawPts) || rawPts.length < 2) continue
    for (let i = 1; i < rawPts.length; i++) {
      const dt = num(rawPts[i].ts, 0) - num(rawPts[i - 1].ts, 0)
      if (dt >= 4 && dt <= 600) diffs.push(dt)
    }
  }
  if (diffs.length) {
    diffs.sort((a, b) => a - b)
    const medianGap = diffs[Math.floor(diffs.length / 2)]
    if (medianGap > 0 && medianGap < step) {
      step = Math.max(5, Math.round(medianGap))
    }
  }
  const perServer = new Map()
  const activeBuckets = new Set()

  for (const [sidStr, rawPts] of Object.entries(recentMap || {})) {
    const sid = Number(sidStr)
    if (!Array.isArray(rawPts) || !rawPts.length) continue
    const buckets = new Map()
    for (const p of rawPts) {
      const ts = num(p.ts, 0)
      if (ts <= 0) continue
      const b = Math.round(ts / step) * step
      buckets.set(b, {
        ts,
        cpu: round1(p.cpu_pct),
        netIn: num(p.net_in_bps, 0),
        netOut: num(p.net_out_bps, 0),
        power: p.power_w == null ? null : round1(p.power_w),
      })
      activeBuckets.add(b)
    }
    if (buckets.size) perServer.set(sid, buckets)
  }

  const sortedBuckets = Array.from(activeBuckets).sort((a, b) => a - b).slice(-limit)
  if (!sortedBuckets.length) {
    return { timestamps: [], netUp: [], netDown: [], watts: [] }
  }

  const timestamps = []
  const netUp = []
  const netDown = []
  const watts = []
  const lastSeen = new Map()

  for (const b of sortedBuckets) {
    let up = 0
    let down = 0
    let watt = 0
    let wattCount = 0

    for (const [sid, buckets] of perServer.entries()) {
      let sample = buckets.get(b)
      if (sample) {
        lastSeen.set(sid, { bucket: b, sample })
      } else {
        const prev = lastSeen.get(sid)
        // 允许单轮轻量抖动延用最近 1.8 个周期内的样本，避免某台晚到 1 秒引起总量骤跌
        if (prev && b - prev.bucket <= step * 1.8) {
          sample = prev.sample
        }
      }
      if (sample) {
        up += sample.netOut
        down += sample.netIn
        if (sample.power != null) {
          watt += sample.power
          wattCount++
        }
      }
    }

    timestamps.push(b)
    netUp.push(Math.round(up))
    netDown.push(Math.round(down))
    watts.push(wattCount > 0 ? round1(watt) : 0)
  }

  return { timestamps, netUp, netDown, watts }
}

// 后端单节点 → 前端卡片数据模型
function adaptServer(raw, prev, recentPts = null) {
  const m = raw.metrics || {}
  const p = raw.profile || {}
  const online = raw.status === 'online'
  const memTotalGB = num(p.mem_total, 0) / GB
  const diskTotalGB = num(p.disk_total, 0) / GB
  const cpu = online ? round1(m.cpu_pct) : 0
  const pw = raw.power || null
  const rapl = !!pw
  const metricTs = num(m.ts, 0)
  const lastSeen = num(raw.last_seen, 0) || metricTs

  let cpuHistory = prev?.cpuHistory ? prev.cpuHistory.slice() : []
  let powerHistory = prev?.powerHistory ? prev.powerHistory.slice() : []
  let lastSampleTs = prev?._lastSampleTs || 0

  if (Array.isArray(recentPts) && recentPts.length && !cpuHistory.length) {
    cpuHistory = recentPts.slice(-HISTORY_LEN).map((pt) => round1(pt.cpu_pct))
    powerHistory = recentPts
      .slice(-HISTORY_LEN)
      .filter((pt) => pt.power_w != null)
      .map((pt) => round1(pt.power_w))
    const lastRecentTs = num(recentPts[recentPts.length - 1]?.ts, 0)
    if (lastRecentTs > lastSampleTs) lastSampleTs = lastRecentTs
  }

  // 仅在新采样时间戳到达时追加走势，避免 fetchAll + SSE snapshot 双推重复点
  if (online && metricTs > 0 && metricTs > lastSampleTs) {
    cpuHistory.push(cpu)
    while (cpuHistory.length > HISTORY_LEN) cpuHistory.shift()
    if (rapl) {
      powerHistory.push(round1(pw.total_w))
      while (powerHistory.length > HISTORY_LEN) powerHistory.shift()
    }
    lastSampleTs = metricTs
  } else if (online && !cpuHistory.length) {
    cpuHistory.push(cpu)
    if (rapl) powerHistory.push(round1(pw.total_w))
  }

  return {
    id: raw.id,
    name: str(raw.name, `节点 ${raw.id}`),
    isSelf: !!raw.is_self,
    region: str(raw.region, '未定位'),
    regionSource: str(raw.region_source, 'auto'),
    tags: arr(raw.tags),
    notePublic: str(raw.note_public, ''),
    online,
    lastSeen,
    _lastSampleTs: lastSampleTs,
    profile: {
      os: [str(p.os), str(p.os_version)].filter(Boolean).join(' ') || '—',
      arch: str(p.arch, '—'),
      cores: num(p.cpu_cores, 0),
      virt: str(p.virt, '—'),
      netIfaces: str(p.net_ifaces, ''),
    },
    metrics: {
      ts: metricTs,
      cpu,
      memUsed: online ? num(m.mem_used, 0) / GB : 0,
      memTotal: memTotalGB,
      diskUsed: online ? num(m.disk_used, 0) / GB : 0,
      diskTotal: diskTotalGB,
      netUp: online ? num(m.net_out_bps, 0) : 0,
      netDown: online ? num(m.net_in_bps, 0) : 0,
      tcp: online ? Math.round(num(m.tcp_conns, 0)) : 0,
      udp: online ? Math.round(num(m.udp_conns, 0)) : 0,
      load: [num(m.load1, 0), num(m.load5, 0), num(m.load15, 0)],
      uptimeDays: online ? num(m.uptime_s, 0) / DAY_S : 0,
      processes: online ? Math.round(num(m.processes, 0)) : 0,
    },
    power: {
      enabled: true,
      rapl,
      powerSource: str(pw?.power_source, 'ac'),
      watts: { total: round1(pw?.total_w), cpu: round1(pw?.cpu_w), dram: round1(pw?.dram_w) },
      baseLoadW: 0,
      baseLoadSource: 'default',
      tempC: pw?.temp_c ?? null,
      freqMhz: num(pw?.freq_mhz, 0),
      energy: rapl
        ? {
            todayKwh: pw?.today_kwh ?? null,
            weekKwh: 0,
            monthKwh: num(pw?.month_kwh, 0),
            avgWatts: round1(pw?.total_w),
            estCostToday: 0,
            estCostMonth: pw?.est_cost_month ?? null,
            pricePerKwh: 0,
          }
        : null,
    },
    powerHistory,
    cpuHistory,
    trafficToday: raw.traffic_today
      ? { in: num(raw.traffic_today.in_total, 0), out: num(raw.traffic_today.out_total, 0) }
      : null,
  }
}

export const useMonitorStore = defineStore('monitor', {
  state: () => ({
    servers: [],
    timestamps: [],
    netUp: [],
    netDown: [],
    watts: [],
    intervalS: 10,
    lastUpdatedAt: 0,
    secondsSinceUpdate: 0,
    status: 'loading', // loading | ready | error
    error: '',
    query: '',
    statusFilter: 'all', // all | online | offline
    sortBy: 'default', // default | cpu | mem | net | power

    paused: false,
    streamStatus: 'connecting', // connecting | live | polling | paused
    stale: false,
    staleAt: 0,
    needLogin: false,

    frp: null,
    frpStatus: 'idle',
    frpError: '',
    _frpTimer: 0,
    _frpBusy: false,

    wg: null,
    wgStatus: 'idle',
    wgError: '',
    _wgTimer: 0,
    _wgBusy: false,

    _recentSeeded: false,
    _recentByServer: {},
    _lastFrameSig: '',
    _timer: 0,
    _clock: 0,
    _boundVisibility: false,
    _sse: null,
    _sseRetryMs: SSE_RETRY_BASE_MS,
    _sseTimer: 0,
    _lastEventAt: 0,
    _polling: false,
  }),

  getters: {
    summary(state) {
      const online = state.servers.filter((s) => s.online)
      const measured = online.filter((s) => s.power?.rapl)
      return {
        total: state.servers.length,
        online: online.length,
        offline: state.servers.length - online.length,
        upBps: online.reduce((a, s) => a + s.metrics.netUp, 0),
        downBps: online.reduce((a, s) => a + s.metrics.netDown, 0),
        watts: measured.reduce((a, s) => a + s.power.watts.total, 0),
        measuredCount: measured.length,
        monthKwh: measured.reduce((a, s) => a + (s.power.energy?.monthKwh ?? 0), 0),
        estCostMonth: measured.reduce((a, s) => a + (s.power.energy?.estCostMonth ?? 0), 0),
        costMeasured: measured.some((s) => s.power.energy?.estCostMonth != null),
        dayIn: state.servers.reduce((a, s) => a + (s.trafficToday?.in ?? 0), 0),
        dayOut: state.servers.reduce((a, s) => a + (s.trafficToday?.out ?? 0), 0),
        dayMeasured: state.servers.some((s) => s.trafficToday),
      }
    },

    filteredServers(state) {
      const q = state.query.trim().toLowerCase()
      const list = state.servers.filter((s) => {
        if (state.statusFilter === 'online' && !s.online) return false
        if (state.statusFilter === 'offline' && s.online) return false
        if (!q) return true
        return (
          s.name.toLowerCase().includes(q) ||
          (s.region || '').toLowerCase().includes(q) ||
          (s.tags || []).join(' ').toLowerCase().includes(q)
        )
      })
      if (state.sortBy === 'default') return list
      const copy = list.slice()
      copy.sort((a, b) => {
        if (a.online !== b.online) return a.online ? -1 : 1
        switch (state.sortBy) {
          case 'cpu':
            return b.metrics.cpu - a.metrics.cpu
          case 'mem': {
            const ra = a.metrics.memTotal > 0 ? a.metrics.memUsed / a.metrics.memTotal : 0
            const rb = b.metrics.memTotal > 0 ? b.metrics.memUsed / b.metrics.memTotal : 0
            return rb - ra
          }
          case 'net':
            return b.metrics.netUp + b.metrics.netDown - (a.metrics.netUp + a.metrics.netDown)
          case 'power':
            return (b.power?.rapl ? b.power.watts.total : -1) - (a.power?.rapl ? a.power.watts.total : -1)
          default:
            return 0
        }
      })
      return copy
    },
  },

  actions: {
    start() {
      if (this._timer) return
      this._lastEventAt = Date.now()
      this.loadOfflineSnapshot()
      this.bootstrap()

      this._timer = window.setInterval(() => {
        if (document.hidden || this.paused) return
        const staleLimitMs = Math.max(25000, this.intervalS * 2500)
        const sseStale = Date.now() - this._lastEventAt > staleLimitMs
        if (!this._sse || sseStale) {
          this.streamStatus = this.paused ? 'paused' : 'polling'
          this.fetchAll()
        }
      }, 5000)

      // 精确 1 秒钟时钟：不再用每 5 秒 +1 的错误计数
      this._clock = window.setInterval(() => {
        if (this.lastUpdatedAt > 0) {
          this.secondsSinceUpdate = Math.max(0, Math.floor((Date.now() - this.lastUpdatedAt) / 1000))
        }
      }, 1000)

      if (!this._boundVisibility) {
        this._boundVisibility = true
        document.addEventListener('visibilitychange', this._onVisibility)
      }
      if (!this.paused) this.connectSSE()
    },

    stop() {
      window.clearInterval(this._timer)
      window.clearInterval(this._clock)
      window.clearTimeout(this._sseTimer)
      this._timer = 0
      this._clock = 0
      this._sseTimer = 0
      this.stopFrp()
      this.stopWg()
      this.closeSSE()
      document.removeEventListener('visibilitychange', this._onVisibility)
      this._boundVisibility = false
    },

    _onVisibility() {
      if (document.hidden) {
        this.closeSSE()
        return
      }
      if (!this.paused) {
        if (!this._sse) this.connectSSE()
        this.fetchAll()
      }
    },

    togglePause() {
      this.paused = !this.paused
      if (this.paused) {
        this.closeSSE()
        window.clearTimeout(this._sseTimer)
        this._sseTimer = 0
        this.streamStatus = 'paused'
      } else {
        this.streamStatus = 'connecting'
        this.fetchAll()
        this.connectSSE()
      }
    },

    async refreshNow() {
      await Promise.allSettled([this.fetchAll(), this.fetchRecent(true)])
    },

    setQuery(q) {
      this.query = q
    },

    setStatusFilter(f) {
      this.statusFilter = f
    },

    setSortBy(s) {
      this.sortBy = s
    },

    retry() {
      this.status = 'loading'
      this.error = ''
      this.needLogin = false
      this.bootstrap()
      if (!this.paused) this.connectSSE()
    },

    async bootstrap() {
      await Promise.allSettled([this.fetchRecent(true), this.fetchAll()])
    },

    async fetchRecent(forceOverview = false) {
      try {
        const d = await monitorClient.recent(HISTORY_LEN)
        if (!d) return
        if (d.interval_s && num(d.interval_s, 0) >= 5) {
          this.intervalS = num(d.interval_s, 10)
        }
        const srvMap = d.servers && typeof d.servers === 'object' ? d.servers : {}
        this._recentByServer = srvMap
        if (forceOverview || !this._recentSeeded) {
          const series = buildOverviewSeries(srvMap, this.intervalS, HISTORY_LEN)
          if (series.timestamps.length) {
            this.timestamps = series.timestamps
            this.netUp = series.netUp
            this.netDown = series.netDown
            this.watts = series.watts
            this._recentSeeded = true
          }
        }
        // 若 /public/servers 先到，立即为节点回填历史 sparkline
        if (this.servers.length) {
          this.servers = this.servers.map((s) => {
            const pts = srvMap[String(s.id)]
            if (!Array.isArray(pts) || !pts.length) return s
            if (s.cpuHistory.length > 1) return s
            const cpuHistory = pts.slice(-HISTORY_LEN).map((pt) => round1(pt.cpu_pct))
            const powerHistory = pts
              .slice(-HISTORY_LEN)
              .filter((pt) => pt.power_w != null)
              .map((pt) => round1(pt.power_w))
            const tailTs = num(pts[pts.length - 1]?.ts, 0)
            return {
              ...s,
              cpuHistory,
              powerHistory: powerHistory.length ? powerHistory : s.powerHistory,
              _lastSampleTs: Math.max(s._lastSampleTs || 0, tailTs),
            }
          })
        }
      } catch {
        /* recent 为增强能力；失败时仍靠实时流增量生长，不阻断页面 */
      }
    },

    async fetchAll() {
      if (this._polling) return
      this._polling = true
      try {
        const [list, sum] = await Promise.all([
          monitorClient.servers(),
          monitorClient.summary().catch(() => null),
        ])
        if (sum?.interval_s && num(sum.interval_s, 0) >= 5) {
          this.intervalS = num(sum.interval_s, 10)
        }
        this.applyList(Array.isArray(list) ? list : [])
        this.status = 'ready'
        this.error = ''
        this.needLogin = false
        this.stale = false
        this.saveOfflineSnapshot(list)
      } catch (e) {
        this.needLogin = e?.code === 'UNAUTHORIZED' && e?.status !== 1005 ? true : this.needLogin
        if (!this.servers.length) {
          if (this.stale) {
            this.status = 'ready'
            this.error = ''
          } else {
            this.status = 'error'
            this.error = e?.message || '数据加载失败'
          }
        }
      } finally {
        this._polling = false
      }
    },

    saveOfflineSnapshot(rawList) {
      if (!Array.isArray(rawList) || !rawList.length) return
      try {
        localStorage.setItem(
          OFFLINE_CACHE_KEY,
          JSON.stringify({ ts: Math.floor(Date.now() / 1000), servers: rawList }),
        )
      } catch {
        /* 忽略 */
      }
    },

    loadOfflineSnapshot() {
      let snap
      try {
        snap = JSON.parse(localStorage.getItem(OFFLINE_CACHE_KEY) || 'null')
      } catch {
        snap = null
      }
      if (!snap || !Array.isArray(snap.servers) || !snap.servers.length) return
      const ageS = Math.floor(Date.now() / 1000) - (snap.ts || 0)
      if (ageS < 0 || ageS > OFFLINE_CACHE_MAX_AGE_S) {
        try {
          localStorage.removeItem(OFFLINE_CACHE_KEY)
        } catch {
          /* 忽略 */
        }
        return
      }
      this.applyList(snap.servers, { fromCache: true, cacheTs: snap.ts })
      this.stale = true
      this.staleAt = snap.ts
      this.lastUpdatedAt = (snap.ts || 0) * 1000
      this.secondsSinceUpdate = Math.min(ageS, 3600)
    },

    applyList(list, opts = {}) {
      const fromCache = !!opts.fromCache
      if (!fromCache) {
        this.lastUpdatedAt = Date.now()
        this.secondsSinceUpdate = 0
      }

      const prevById = new Map(this.servers.map((s) => [s.id, s]))
      this.servers = list.map((raw) =>
        adaptServer(raw, prevById.get(raw.id), this._recentByServer[String(raw.id)]),
      )

      const onlineList = this.servers.filter((s) => s.online)
      const upTotal = Math.round(onlineList.reduce((a, s) => a + s.metrics.netUp, 0))
      const downTotal = Math.round(onlineList.reduce((a, s) => a + s.metrics.netDown, 0))
      const wattsTotal = round1(
        onlineList.filter((s) => s.power?.rapl).reduce((a, s) => a + s.power.watts.total, 0),
      )

      const maxMetricTs = onlineList.reduce((mx, s) => Math.max(mx, s.metrics.ts || 0), 0)
      const pointTs = fromCache
        ? num(opts.cacheTs, Math.floor(Date.now() / 1000))
        : maxMetricTs || Math.floor(Date.now() / 1000)

      const sig = `${onlineList.length}|${this.servers.length}|${maxMetricTs}|${upTotal}|${downTotal}|${wattsTotal}`

      if (fromCache) {
        if (!this.timestamps.length) {
          this.timestamps = [pointTs]
          this.netUp = [upTotal]
          this.netDown = [downTotal]
          this.watts = [wattsTotal]
          this._lastFrameSig = sig
        }
      } else if (sig !== this._lastFrameSig) {
        this._lastFrameSig = sig
        const lastTs = this.timestamps[this.timestamps.length - 1] || 0
        if (!this.timestamps.length) {
          this.timestamps = [pointTs]
          this.netUp = [upTotal]
          this.netDown = [downTotal]
          this.watts = [wattsTotal]
        } else if (pointTs > lastTs) {
          this.timestamps = [...this.timestamps, pointTs].slice(-HISTORY_LEN)
          this.netUp = [...this.netUp, upTotal].slice(-HISTORY_LEN)
          this.netDown = [...this.netDown, downTotal].slice(-HISTORY_LEN)
          this.watts = [...this.watts, wattsTotal].slice(-HISTORY_LEN)
        } else {
          // 同一采集时间戳（如首屏 servers + 紧接着 recent/summary 修正）仅就地更新尾点
          const idx = this.timestamps.length - 1
          this.netUp = [...this.netUp.slice(0, idx), upTotal]
          this.netDown = [...this.netDown.slice(0, idx), downTotal]
          this.watts = [...this.watts.slice(0, idx), wattsTotal]
        }
      }
      this.status = 'ready'
    },

    // ---------- 内网穿透摘要 ----------
    startFrp() {
      if (this._frpTimer) return
      this.fetchFrp()
      this._frpTimer = window.setInterval(() => {
        if (document.hidden) return
        this.fetchFrp()
      }, FRP_REFRESH_MS)
    },

    stopFrp() {
      window.clearInterval(this._frpTimer)
      this._frpTimer = 0
    },

    retryFrp() {
      this.frpStatus = 'loading'
      this.frpError = ''
      this.needLogin = false
      this.fetchFrp()
    },

    async fetchFrp() {
      if (this._frpBusy) return
      this._frpBusy = true
      if (!this.frp) this.frpStatus = 'loading'
      try {
        const d = await http.get('/v1/public/frp')
        this.frp = {
          platforms: Array.isArray(d?.platforms) ? d.platforms : [],
          summary: d?.summary || {},
        }
        this.frpStatus = 'ready'
        this.frpError = ''
      } catch (e) {
        this.needLogin = e?.code === 'UNAUTHORIZED' && e?.status !== 1005 ? true : this.needLogin
        if (!this.frp) {
          this.frpStatus = 'error'
          this.frpError = e?.message || '穿透数据加载失败'
        }
      } finally {
        this._frpBusy = false
      }
    },

    // ---------- WG 组网摘要 ----------
    startWg() {
      if (this._wgTimer) return
      this.fetchWg()
      this._wgTimer = window.setInterval(() => {
        if (document.hidden) return
        this.fetchWg()
      }, WG_REFRESH_MS)
    },

    stopWg() {
      window.clearInterval(this._wgTimer)
      this._wgTimer = 0
    },

    retryWg() {
      this.wgStatus = 'loading'
      this.wgError = ''
      this.needLogin = false
      this.fetchWg()
    },

    async fetchWg() {
      if (this._wgBusy) return
      this._wgBusy = true
      if (!this.wg) this.wgStatus = 'loading'
      try {
        const d = await http.get('/v1/public/wg')
        this.wg = {
          initialized: !!d?.initialized,
          hubs: Array.isArray(d?.hubs) ? d.hubs : [],
          peers: Array.isArray(d?.peers) ? d.peers : [],
          summary: d?.summary || {},
        }
        this.wgStatus = 'ready'
        this.wgError = ''
      } catch (e) {
        this.needLogin = e?.code === 'UNAUTHORIZED' && e?.status !== 1005 ? true : this.needLogin
        if (!this.wg) {
          this.wgStatus = 'error'
          this.wgError = e?.message || '组网数据加载失败'
        }
      } finally {
        this._wgBusy = false
      }
    },

    // ---------- SSE ----------
    connectSSE() {
      if (this._sse || this.paused || typeof EventSource === 'undefined') return
      this.streamStatus = 'connecting'
      let es
      try {
        es = new EventSource('/api/v1/public/stream')
      } catch {
        this.streamStatus = 'polling'
        return
      }
      this._sse = es
      es.addEventListener('snapshot', (ev) => {
        this._lastEventAt = Date.now()
        this.streamStatus = 'live'
        try {
          const list = JSON.parse(ev.data)
          if (Array.isArray(list)) {
            this.applyList(list)
            this.stale = false
          }
        } catch {
          /* 忽略 */
        }
        this._sseRetryMs = SSE_RETRY_BASE_MS
      })
      es.addEventListener('update', (ev) => {
        this._lastEventAt = Date.now()
        this.streamStatus = 'live'
        try {
          const list = JSON.parse(ev.data)
          if (Array.isArray(list)) {
            this.applyList(list)
            this.stale = false
          }
        } catch {
          /* 忽略 */
        }
      })
      es.onopen = () => {
        this._lastEventAt = Date.now()
        this._sseRetryMs = SSE_RETRY_BASE_MS
        this.streamStatus = 'live'
      }
      es.addEventListener('ping', () => {
        this._lastEventAt = Date.now()
        if (this.streamStatus !== 'paused') this.streamStatus = 'live'
      })
      es.onerror = () => {
        this.closeSSE()
        if (this.paused) return
        this.streamStatus = 'polling'
        window.clearTimeout(this._sseTimer)
        this._sseTimer = window.setTimeout(() => {
          this._sseTimer = 0
          if (!this.paused) {
            this.connectSSE()
            this.fetchAll()
          }
        }, this._sseRetryMs)
        this._sseRetryMs = Math.min(this._sseRetryMs * 2, SSE_RETRY_MAX_MS)
      }
    },

    closeSSE() {
      try {
        this._sse?.close()
      } catch {
        /* 忽略 */
      }
      this._sse = null
    },
  },
})
