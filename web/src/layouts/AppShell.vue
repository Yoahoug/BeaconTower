<!-- ============================================================
     应用骨架（Sky Glass v3.0）
     - 浮动侧栏 + 悬浮顶栏 + 主内容 + 页脚 + 移动端 TabBar
     - 顶栏集成：实时流状态指示、暂停/恢复控制、手刷按钮、动态刷新时间
     - 分级全局轻提示（info/success/warn/error）
     ============================================================ -->
<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import AppIcon from '../components/AppIcon.vue'
import TabBar from '../components/TabBar.vue'
import InstallHint from '../components/InstallHint.vue'
import ThemeCenter from '../components/ThemeCenter.vue'
import StatusBadge from '../components/ui/StatusBadge.vue'
import AsyncProgress from '../components/ui/AsyncProgress.vue'
import { getCachedStatus, resetAuthCache } from '../api/auth'
import { useMonitorStore } from '../stores/monitor'
import { useUiStore } from '../stores/ui'
import { currentThemeId } from '../theme'
import { agoText } from '../utils/format'

const route = useRoute()
const router = useRouter()
const monitor = useMonitorStore()
const ui = useUiStore()

const crumbs = computed(() => route.meta.breadcrumb || [{ label: '总览' }])
const refreshing = ref(false)

const staleText = computed(() => {
  if (!monitor.stale) return ''
  const t = monitor.staleAt ? new Date(monitor.staleAt * 1000) : null
  const hm = t
    ? `${String(t.getHours()).padStart(2, '0')}:${String(t.getMinutes()).padStart(2, '0')}`
    : ''
  return t ? `离线快照 ${hm}` : '离线快照'
})

const streamMeta = computed(() => {
  if (monitor.paused) return { tone: 'muted', label: '已暂停', pulse: false }
  if (monitor.streamStatus === 'live') return { tone: 'success', label: '实时更新', pulse: true }
  if (monitor.streamStatus === 'polling') return { tone: 'info', label: '定时同步', pulse: true }
  return { tone: 'muted', label: '连接中', pulse: false }
})

const adminNav = [
  { to: '/admin/servers', label: '节点管理', icon: 'server' },
  { to: '/admin/mesh', label: 'WG 组网', icon: 'layers' },
  { to: '/admin/frp', label: '内网穿透', icon: 'tunnel' },
  { to: '/admin/patrol', label: '安全巡检', icon: 'shield' },
  { to: '/admin/settings', label: '采集与展示', icon: 'sliders' },
  { to: '/admin/security', label: '安全与账号', icon: 'key' },
  { to: '/admin/audit', label: '审计日志', icon: 'log' },
]

const themeBadgeLabel = computed(() => {
  if (currentThemeId.value === 'toy') return 'BeaconTower · 潮玩'
  if (currentThemeId.value === 'midnight') return 'BeaconTower · 极夜'
  return 'BeaconTower · 晴空'
})

const inAdmin = computed(() => route.meta.requiresAuth === true)
const adminName = ref('')

function isActiveAdmin(to) {
  return route.path === to || route.path.startsWith(`${to}/`)
}

watch(
  inAdmin,
  async (on) => {
    if (!on) {
      adminName.value = ''
      return
    }
    try {
      adminName.value = (await getCachedStatus())?.username || ''
    } catch {
      adminName.value = ''
    }
  },
  { immediate: true },
)

async function manualRefresh() {
  if (refreshing.value) return
  refreshing.value = true
  try {
    await monitor.refreshNow()
  } finally {
    window.setTimeout(() => {
      refreshing.value = false
    }, 320)
  }
}

async function logout() {
  try {
    const { useAdminStore } = await import('../stores/admin')
    await useAdminStore().logout()
  } catch {
    resetAuthCache()
    ui.notify('退出失败，请重试', { tone: 'error' })
    return
  }
  resetAuthCache()
  ui.notify('已退出登录', { tone: 'success' })
  router.push('/admin/login')
}

function toggleDrawer() {
  ui.setDrawer(!ui.drawerOpen)
}

function closeDrawer() {
  ui.setDrawer(false)
}

function onKey(e) {
  if (e.key === 'Escape' && ui.drawerOpen) closeDrawer()
  if (e.key === 'Escape') themeCenterOpen.value = false
}

const mqMobile = window.matchMedia('(max-width: 720px)')
function onViewportChange(e) {
  if (!e.matches) closeDrawer()
}

const themeCenterOpen = ref(false)
watch(() => route.fullPath, closeDrawer)

onMounted(() => {
  monitor.start()
  window.addEventListener('keydown', onKey)
  mqMobile.addEventListener('change', onViewportChange)
})

onUnmounted(() => {
  monitor.stop()
  window.removeEventListener('keydown', onKey)
  mqMobile.removeEventListener('change', onViewportChange)
})
</script>

<template>
  <a class="skip-link" href="#main-content">跳到主内容</a>
  <div class="app-shell">
    <Transition name="modal">
      <div v-if="ui.drawerOpen" class="app-scrim" @click="closeDrawer" aria-hidden="true" />
    </Transition>

    <aside class="app-sidebar" :class="{ 'is-open': ui.drawerOpen }" aria-label="主导航">
      <RouterLink to="/" class="app-brand" @click="closeDrawer">
        <span class="app-brand__logo bt-beacon-glow" aria-hidden="true"><AppIcon name="beacon" /></span>
        <span class="app-brand__text">
          <span class="app-brand__name">BeaconTower</span>
          <span class="app-brand__sub">信标塔 · 全网监控</span>
        </span>
      </RouterLink>

      <nav class="app-nav">
        <div class="app-nav__group">监控</div>
        <RouterLink
          to="/"
          class="app-nav__item"
          :class="{ 'is-active': route.path === '/' }"
          :aria-current="route.path === '/' ? 'page' : undefined"
          @click="closeDrawer"
        >
          <AppIcon name="dashboard" aria-hidden="true" />
          <span>状态总览</span>
        </RouterLink>
        <RouterLink
          to="/tunnels"
          class="app-nav__item"
          :class="{ 'is-active': route.path === '/tunnels' }"
          :aria-current="route.path === '/tunnels' ? 'page' : undefined"
          title="穿透状态"
          @click="closeDrawer"
        >
          <AppIcon name="tunnel" aria-hidden="true" />
          <span>穿透状态</span>
        </RouterLink>
        <RouterLink
          to="/mesh"
          class="app-nav__item"
          :class="{ 'is-active': route.path === '/mesh' }"
          :aria-current="route.path === '/mesh' ? 'page' : undefined"
          title="组网状态"
          @click="closeDrawer"
        >
          <AppIcon name="layers" aria-hidden="true" />
          <span>组网状态</span>
        </RouterLink>

        <template v-if="inAdmin">
          <div class="app-nav__group">管理面板</div>
          <RouterLink
            v-for="i in adminNav"
            :key="i.to"
            :to="i.to"
            class="app-nav__item"
            :class="{ 'is-active': isActiveAdmin(i.to) }"
            :aria-current="isActiveAdmin(i.to) ? 'page' : undefined"
            :title="i.label"
            @click="closeDrawer"
          >
            <AppIcon :name="i.icon" aria-hidden="true" />
            <span>{{ i.label }}</span>
          </RouterLink>
          <button class="app-nav__item app-nav__item--action" type="button" title="退出登录" @click="logout">
            <AppIcon name="logout" aria-hidden="true" />
            <span>退出登录</span>
          </button>
        </template>
      </nav>

      <div class="app-side-foot">
        <div v-if="inAdmin" class="app-side-user">
          <AppIcon name="user" aria-hidden="true" />
          <span>{{ adminName || '管理员' }}</span>
        </div>
        <div class="app-side-status" aria-label="全网实时状态">
          <span>节点在线</span>
          <strong class="ok tnum">{{ monitor.summary.online }} / {{ monitor.summary.total }}</strong>
          <span>实时功耗</span>
          <strong class="tnum">{{ monitor.summary.measuredCount ? `${monitor.summary.watts.toFixed(1)} W` : '—' }}</strong>
        </div>
        <button
          class="app-side-theme"
          type="button"
          title="切换视觉主题风格"
          @click="themeCenterOpen = true"
        >
          <AppIcon name="sparkles" aria-hidden="true" />
          <span>主题风格</span>
        </button>
        <div class="app-side-ver">{{ themeBadgeLabel }}</div>
      </div>
    </aside>

    <div class="app-main">
      <header class="app-topbar">
        <button
          class="bt-btn bt-btn--ghost bt-btn--sm app-topbar__menu-btn"
          type="button"
          :aria-expanded="ui.drawerOpen"
          aria-controls="main-content"
          aria-label="打开导航菜单"
          @click="toggleDrawer"
        >
          <AppIcon name="menu" />
        </button>

        <nav class="app-topbar__nav" aria-label="面包屑">
          <ol class="app-breadcrumb">
            <li v-for="(c, i) in crumbs" :key="i">
              <RouterLink v-if="c.to && i < crumbs.length - 1" :to="c.to">{{ c.label }}</RouterLink>
              <span v-else :aria-current="i === crumbs.length - 1 ? 'page' : undefined">{{ c.label }}</span>
            </li>
          </ol>
        </nav>

        <div class="app-topbar__spacer" />

        <div class="app-topbar__meta">
          <span v-if="staleText" class="bt-tag bt-tag--warning">
            <AppIcon name="warn" aria-hidden="true" />
            {{ staleText }}
          </span>
          <span class="hide-sm tnum" style="color: var(--bt-text-3)">
            每 {{ monitor.intervalS }} 秒 · 更新于 {{ agoText(monitor.secondsSinceUpdate) }}
          </span>
          <StatusBadge
            class="hide-sm"
            :tone="streamMeta.tone"
            :label="streamMeta.label"
            :pulse="streamMeta.pulse"
          />
          <button
            type="button"
            class="bt-btn bt-btn--ghost bt-btn--sm"
            :title="monitor.paused ? '恢复实时刷新' : '暂停实时刷新'"
            :aria-label="monitor.paused ? '恢复实时刷新' : '暂停实时刷新'"
            @click="monitor.togglePause()"
          >
            <AppIcon :name="monitor.paused ? 'play' : 'pause'" />
          </button>
          <button
            type="button"
            class="bt-btn bt-btn--ghost bt-btn--sm"
            title="立即刷新"
            aria-label="立即刷新"
            :disabled="refreshing"
            @click="manualRefresh"
          >
            <AppIcon name="refresh" :class="{ 'is-spin': refreshing }" />
          </button>
          <StatusBadge
            :tone="monitor.summary.offline ? 'danger' : 'success'"
            :label="monitor.summary.offline ? `${monitor.summary.offline} 台离线` : '全网正常'"
            :pulse="!monitor.summary.offline && monitor.summary.online > 0"
          />
        </div>
      </header>
      <div class="bt-progress" :class="{ 'is-busy': monitor.status === 'loading' || refreshing }" aria-hidden="true" />

      <main id="main-content" class="app-content" tabindex="-1">
        <RouterView v-slot="{ Component, route: r }">
          <Transition name="page" mode="out-in">
            <component :is="Component" :key="r.path" />
          </Transition>
        </RouterView>
      </main>

      <footer class="app-footer">
        <span>BeaconTower · 全网状态监控中心 · 公开页面已隐藏敏感地址与凭据</span>
        <span class="tnum">{{ themeBadgeLabel }}</span>
      </footer>
    </div>

    <ThemeCenter :open="themeCenterOpen" @close="themeCenterOpen = false" />
    <TabBar />

    <div v-if="ui.activeTasks.length" class="app-task-dock" aria-label="后台进行中的操作">
      <AsyncProgress
        v-for="task in ui.activeTasks"
        :key="task.id"
        :active="true"
        :title="task.label"
        :stage="task.stage"
        :elapsed-s="task.elapsedS"
      />
    </div>

    <Transition name="toast">
      <div
        v-if="ui.toast"
        class="app-toast"
        :class="`app-toast--${ui.toastTone}`"
        role="status"
        aria-live="polite"
      >
        <AppIcon
          :name="
            ui.toastTone === 'success'
              ? 'check'
              : ui.toastTone === 'error' || ui.toastTone === 'warn'
                ? 'warn'
                : 'info'
          "
        />
        <span>{{ ui.toast }}</span>
      </div>
    </Transition>

    <InstallHint />
  </div>
</template>

<style scoped>
.app-task-dock {
  position: fixed;
  right: 20px;
  bottom: 72px;
  z-index: var(--bt-z-toast);
  width: min(360px, calc(100vw - 32px));
  display: flex;
  flex-direction: column;
  gap: 8px;
  pointer-events: auto;
}

@media (max-width: 720px) {
  .app-task-dock {
    right: 16px;
    bottom: 84px;
  }
}
</style>
