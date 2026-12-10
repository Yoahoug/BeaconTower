// 数值与时间格式化工具：保持展示客观、精准、单位一致

export function fmtBps(bps) {
  const n = Number(bps)
  if (bps == null || !Number.isFinite(n)) return '—'
  if (n <= 0) return '0 B/s'
  const units = ['B/s', 'KB/s', 'MB/s', 'GB/s']
  let i = 0
  let v = n
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${v >= 100 ? Math.round(v) : v.toFixed(1)} ${units[i]}`
}

export function fmtGB(gb, digits = 1) {
  const n = Number(gb)
  if (!Number.isFinite(n)) return '—'
  if (n >= 1024) return `${(n / 1024).toFixed(2)} TB`
  return `${n.toFixed(digits)} GB`
}

// 紧凑容量写法：2G / 340G / 1.2T
export function fmtSizeShort(gb) {
  const n = Number(gb)
  if (!Number.isFinite(n)) return '—'
  if (n >= 1024) return `${(n / 1024).toFixed(1)}T`
  return `${Math.round(n)}G`
}

// 字节总量：820 MB / 3.4 GB / 1.2 TB
export function fmtBytes(b) {
  if (b == null || !Number.isFinite(Number(b))) return '—'
  if (b <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  let v = Number(b)
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${v >= 100 ? Math.round(v) : v.toFixed(1)} ${units[i]}`
}

export function fmtUptime(days) {
  if (!days || days <= 0) return '—'
  if (days < 1) {
    const hours = Math.max(1, Math.floor(days * 24))
    return `${hours} 小时`
  }
  if (days < 365) return `${Math.floor(days)} 天`
  const years = Math.floor(days / 365)
  const rest = Math.floor(days % 365)
  return `${years} 年 ${rest} 天`
}

export function agoText(seconds) {
  const s = Math.max(0, Math.floor(Number(seconds) || 0))
  if (s < 5) return '刚刚'
  if (s < 60) return `${s} 秒前`
  if (s < 3600) return `${Math.floor(s / 60)} 分钟前`
  if (s < 86400) return `${Math.floor(s / 3600)} 小时前`
  return `${Math.floor(s / 86400)} 天前`
}

export function fmtTimeClock(ts, showSeconds = true) {
  const d = new Date(Number(ts) * 1000)
  if (!Number.isFinite(d.getTime()) || ts <= 0) return '—'
  const hh = String(d.getHours()).padStart(2, '0')
  const mm = String(d.getMinutes()).padStart(2, '0')
  const ss = String(d.getSeconds()).padStart(2, '0')
  return showSeconds ? `${hh}:${mm}:${ss}` : `${hh}:${mm}`
}

export function fmtDurationSec(sec) {
  const s = Math.max(0, Math.floor(Number(sec) || 0))
  if (s < 60) return `${s} 秒`
  if (s < 3600) return `${Math.floor(s / 60)} 分钟`
  if (s < 86400) return `${(s / 3600).toFixed(1)} 小时`
  return `${Math.floor(s / 86400)} 天`
}

export function fmtWatts(w) {
  if (w == null || !Number.isFinite(Number(w))) return '—'
  const n = Number(w)
  if (n <= 0) return '0 W'
  if (n >= 1000) return `${(n / 1000).toFixed(2)} kW`
  return `${n >= 100 ? Math.round(n) : n.toFixed(1)} W`
}

export function fmtKwh(kwh) {
  if (kwh == null || !Number.isFinite(Number(kwh)) || kwh < 0) return '—'
  const n = Number(kwh)
  if (n >= 100) return `${Math.round(n)} kWh`
  if (n >= 10) return `${n.toFixed(1)} kWh`
  return `${n.toFixed(n >= 1 ? 2 : 3)} kWh`
}

export function fmtCost(cny) {
  if (cny == null || !Number.isFinite(Number(cny))) return '—'
  return `¥${Number(cny).toFixed(2)}`
}

export function fmtGhz(mhz) {
  if (!mhz || mhz <= 0) return '—'
  return `${(mhz / 1000).toFixed(2)} GHz`
}
