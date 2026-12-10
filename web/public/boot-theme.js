// 首帧防闪烁主题启动脚本（满足 CSP default-src 'self'，不可内联）
// 优先级：?theme=<id>（同时持久写入 localStorage 并净化 URL）> localStorage > 默认 classic
;(function () {
  var KEY = 'beacontower_preferred_theme'
  var VALID = { classic: true, toy: true, midnight: true }
  var COLORS = { classic: '#e8f0fd', toy: '#f6f3eb', midnight: '#0b1120' }
  var chosen = ''

  try {
    var q = new URLSearchParams(window.location.search)
    var qTheme = q.get('theme')
    if (qTheme && VALID[qTheme]) {
      chosen = qTheme
      try {
        localStorage.setItem(KEY, qTheme)
      } catch (_) {}
      q.delete('theme')
      var qs = q.toString()
      var clean = window.location.pathname + (qs ? '?' + qs : '') + window.location.hash
      try {
        window.history.replaceState(null, '', clean)
      } catch (_) {}
    }
  } catch (_) {}

  if (!chosen) {
    try {
      var saved = localStorage.getItem(KEY)
      if (saved && VALID[saved]) chosen = saved
    } catch (_) {}
  }

  if (!chosen) chosen = 'classic'
  document.documentElement.dataset.theme = chosen

  var meta = document.querySelector('meta[name="theme-color"]')
  if (meta && COLORS[chosen]) {
    meta.setAttribute('content', COLORS[chosen])
  }
})()
