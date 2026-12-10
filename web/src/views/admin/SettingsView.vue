<!-- 采集与展示设置（v2.0：玻璃卡分组 + 首屏分层淡入） -->
<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import AppIcon from '../../components/AppIcon.vue'
import AsyncProgress from '../../components/ui/AsyncProgress.vue'
import StateError from '../../components/ui/StateError.vue'
import StateSkeleton from '../../components/ui/StateSkeleton.vue'
import { useAdminStore } from '../../stores/admin'
import { useUiStore } from '../../stores/ui'
import { snapshotJson } from '../../composables/useDraft'

const admin = useAdminStore()
const ui = useUiStore()

const origSnap = ref('')
const origData = ref(null)

onMounted(async () => {
  await admin.loadSettings()
  if (admin.settings) {
    origData.value = JSON.parse(snapshotJson(admin.settings) || 'null')
    origSnap.value = snapshotJson(admin.settings)
  }
})

watch(
  () => admin.settings,
  (s) => {
    if (s && !origSnap.value) {
      origData.value = JSON.parse(snapshotJson(s) || 'null')
      origSnap.value = snapshotJson(s)
    }
  },
)

const isDirty = computed(() => {
  if (!admin.settings || !origSnap.value) return false
  return snapshotJson(admin.settings) !== origSnap.value
})

const valid = computed(() => {
  const s = admin.settings
  if (!s) return false
  return Number(s.interval_s) >= 5 && Number(s.retention_days) >= 1 && Number(s.electric_price) >= 0
})

function resetChanges() {
  if (!origData.value || !admin.settings) return
  Object.assign(admin.settings, JSON.parse(JSON.stringify(origData.value)))
  admin.settingsError = ''
}

async function save() {
  if (!admin.settings || !isDirty.value) return
  if (admin.settings.interval_s < 5) {
    admin.settingsError = '采集间隔不能小于 5 秒'
    return
  }
  await ui.withTask('保存系统采集与展示设置', async () => {
    await admin.saveSettings()
  })
  if (!admin.settingsError) {
    origData.value = JSON.parse(snapshotJson(admin.settings) || 'null')
    origSnap.value = snapshotJson(admin.settings)
    ui.notify('设置已保存', { tone: 'success' })
  }
}
</script>

<template>
  <div class="settings-stack">
    <div class="page-head">
      <div>
        <h1>采集与展示</h1>
        <p class="page-head__desc">采集间隔 / 功耗展示 / 公开页与 SSH 安全</p>
      </div>
    </div>

    <StateSkeleton v-if="admin.settingsLoading" :rows="5" />
    <StateError v-else-if="admin.settingsError && !admin.settings" :message="admin.settingsError" @retry="admin.loadSettings()" />
    <template v-else-if="admin.settings">
      <section class="bt-card bt-enter" style="--i: 0" aria-labelledby="set-collect">
        <div class="bt-card__head"><div id="set-collect" class="bt-card__title">采集</div></div>
        <div class="bt-card__body">
          <div class="bt-form-grid">
            <label class="bt-field">
              <span class="bt-field__label">采集间隔（秒，≥5）</span>
              <input v-model.number="admin.settings.interval_s" class="bt-input" type="number" min="5" max="300" required />
            </label>
            <label class="bt-field">
              <span class="bt-field__label">历史数据保留（天）</span>
              <input v-model.number="admin.settings.retention_days" class="bt-input" type="number" min="1" max="365" />
            </label>
          </div>
          <p class="sec-hint">面板按此间隔 SSH 拉取一轮指标（含功耗采样），间隔越小曲线越细、目标机开销略增。</p>
        </div>
      </section>

      <section class="bt-card bt-enter" style="--i: 1" aria-labelledby="set-power">
        <div class="bt-card__head"><div id="set-power" class="bt-card__title">功耗展示</div></div>
        <div class="bt-card__body">
          <div class="bt-form-grid">
            <label class="bt-check span-2">
              <input v-model="admin.settings.show_power_public" type="checkbox" />
              <span>公开页显示功耗与用电数据（无功耗传感器的主机自动显示“不可用”）</span>
            </label>
            <label class="bt-check span-2">
              <input v-model="admin.settings.show_cost_public" type="checkbox" />
              <span>公开页显示电费估算（按下方电价折算）</span>
            </label>
            <label class="bt-field">
              <span class="bt-field__label">电价（元 / kWh）</span>
              <input v-model.number="admin.settings.electric_price" class="bt-input" type="number" min="0" max="99" step="0.01" />
            </label>
          </div>
          <p class="sec-hint">功耗来自服务器硬件电源传感器实时读数，含整机待机基础功耗。</p>
        </div>
      </section>

      <section class="bt-card bt-enter" style="--i: 2" aria-labelledby="set-public">
        <div class="bt-card__head"><div id="set-public" class="bt-card__title">公开页面</div></div>
        <div class="bt-card__body">
          <div class="bt-form-grid">
            <label class="bt-field span-2">
              <span class="bt-field__label">站点标题</span>
              <input v-model="admin.settings.site_title" class="bt-input" type="text" />
            </label>
            <label class="bt-check span-2">
              <input v-model="admin.settings.open_7d_history" type="checkbox" />
              <span>对访客开放 7 天历史曲线（默认仅登录可见）</span>
            </label>
            <label class="bt-check span-2">
              <input v-model="admin.settings.private_mode" type="checkbox" />
              <span>完全私有模式（未登录访客无法查看任何监控页面）</span>
            </label>
          </div>
        </div>
      </section>

      <section class="bt-card bt-enter" style="--i: 3" aria-labelledby="set-ssh">
        <div class="bt-card__head"><div id="set-ssh" class="bt-card__title">SSH 安全</div></div>
        <div class="bt-card__body">
          <label class="bt-check">
            <input v-model="admin.settings.strict_host_key" type="checkbox" />
            <span>严格校验服务器指纹（指纹变化时自动拒绝连接；关闭时首次接入自动信任记录）</span>
          </label>
          <p class="sec-hint">服务器指纹可在「节点管理 → 详情」查看，确认无误后建议开启严格校验。</p>
        </div>
      </section>

      <Transition name="page-sub">
        <div v-if="admin.settingsError" class="bt-alert bt-alert--error" role="alert">
          <AppIcon name="warn" aria-hidden="true" />{{ admin.settingsError }}
        </div>
      </Transition>

      <AsyncProgress
        v-if="admin.settingsSaving"
        :active="admin.settingsSaving"
        title="正在保存系统配置并应用采集节奏"
      />

      <div class="settings-save no-print">
        <button
          class="bt-btn bt-btn--ghost"
          type="button"
          :disabled="!isDirty || admin.settingsSaving"
          @click="resetChanges"
        >
          还原更改
        </button>
        <button
          class="bt-btn bt-btn--primary"
          type="button"
          :disabled="admin.settingsSaving || !isDirty || !valid"
          @click="save"
        >
          <AppIcon :name="admin.settingsSaved && !isDirty ? 'check' : 'sliders'" :class="{ 'is-spin': admin.settingsSaving }" aria-hidden="true" />
          {{ admin.settingsSaving ? '保存中…' : !isDirty ? '已是最新' : '保存设置' }}
        </button>
      </div>
    </template>
  </div>
</template>
