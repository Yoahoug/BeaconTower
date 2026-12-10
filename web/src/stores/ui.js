import { defineStore } from 'pinia'

const VIEW_KEY = 'bt.overview.view'
const SIDE_KEY = 'bt.sidebar.collapsed'

let toastTimer = null
let taskTimer = null
let taskSeq = 0

function readLocal(key, fallback) {
  try {
    const v = localStorage.getItem(key)
    return v !== null ? v : fallback
  } catch {
    return fallback
  }
}

export const useUiStore = defineStore('ui', {
  state: () => ({
    sidebarCollapsed: readLocal(SIDE_KEY, '0') === '1',
    viewMode: readLocal(VIEW_KEY, 'cards') === 'table' ? 'table' : 'cards',
    drawerOpen: false,
    toast: '',
    toastTone: 'info',
    activeTasks: [],
  }),
  actions: {
    notify(msg, opts = {}) {
      const tone = typeof opts === 'string' ? opts : opts.tone || 'info'
      const duration = typeof opts === 'object' && opts.duration ? opts.duration : 3200
      this.toast = String(msg || '')
      this.toastTone = tone
      if (toastTimer) clearTimeout(toastTimer)
      if (this.toast) {
        toastTimer = setTimeout(() => {
          this.toast = ''
        }, duration)
      }
    },
    clearToast() {
      if (toastTimer) clearTimeout(toastTimer)
      this.toast = ''
    },
    toggleSidebar() {
      this.sidebarCollapsed = !this.sidebarCollapsed
      this.persist()
    },
    setViewMode(mode) {
      this.viewMode = mode === 'table' ? 'table' : 'cards'
      this.persist()
    },
    setDrawer(on) {
      this.drawerOpen = Boolean(on)
    },
    persist() {
      try {
        localStorage.setItem(SIDE_KEY, this.sidebarCollapsed ? '1' : '0')
        localStorage.setItem(VIEW_KEY, this.viewMode)
      } catch {
        /* ignore */
      }
    },
    startTask(label, stage = '') {
      taskSeq += 1
      const id = `t_${taskSeq}`
      this.activeTasks.push({
        id,
        label: label || '后台处理中',
        stage: stage || '',
        startedAt: Date.now(),
        elapsedS: 0,
      })
      if (!taskTimer) {
        taskTimer = setInterval(() => {
          const now = Date.now()
          for (const t of this.activeTasks) {
            t.elapsedS = Math.max(0, Math.floor((now - t.startedAt) / 1000))
          }
          if (!this.activeTasks.length) {
            clearInterval(taskTimer)
            taskTimer = null
          }
        }, 1000)
      }
      return id
    },
    updateTask(id, patch) {
      const t = this.activeTasks.find((x) => x.id === id)
      if (!t) return
      if (patch?.label !== undefined) t.label = patch.label
      if (patch?.stage !== undefined) t.stage = patch.stage
    },
    finishTask(id) {
      this.activeTasks = this.activeTasks.filter((x) => x.id !== id)
      if (!this.activeTasks.length && taskTimer) {
        clearInterval(taskTimer)
        taskTimer = null
      }
    },
    async withTask(label, fn, stage = '') {
      const id = this.startTask(label, stage)
      try {
        return await fn((nextStage, nextLabel) =>
          this.updateTask(id, { stage: nextStage, ...(nextLabel ? { label: nextLabel } : {}) }),
        )
      } finally {
        this.finishTask(id)
      }
    },
  },
})
