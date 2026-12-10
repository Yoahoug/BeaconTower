<script setup>
import { onMounted, onUnmounted, computed } from 'vue'
import AppIcon from './AppIcon.vue'
import { THEMES, currentThemeId, switchTheme } from '../theme'
import { useUiStore } from '../stores/ui'

const props = defineProps({
  open: { type: Boolean, default: false },
})
const emit = defineEmits(['close'])
const ui = useUiStore()

const activeId = computed(() => currentThemeId.value)

function pick(t) {
  if (t.id === activeId.value) {
    emit('close')
    return
  }
  switchTheme(t.id)
  ui.notify(`已切换至「${t.name}」`)
  emit('close')
}

function onKey(e) {
  if (props.open && e.key === 'Escape') emit('close')
}

onMounted(() => window.addEventListener('keydown', onKey))
onUnmounted(() => window.removeEventListener('keydown', onKey))
</script>

<template>
  <Teleport to="body">
    <Transition name="modal">
      <div
        v-if="open"
        class="bt-modal-mask"
        role="dialog"
        aria-modal="true"
        aria-label="主题切换中心"
        @click.self="emit('close')"
      >
        <div class="bt-modal bt-modal--lg theme-modal">
          <div class="bt-modal__head">
            <div>
              <h3 class="bt-modal__title">外观与主题风格</h3>
              <p class="bt-modal__head-sub">即时切换视觉风格，不刷新页面且保留当前编辑状态</p>
            </div>
            <button type="button" class="bt-modal__close" aria-label="关闭主题中心" @click="emit('close')">
              <AppIcon name="close" />
            </button>
          </div>

          <div class="bt-modal__body">
            <div class="theme-grid">
              <button
                v-for="t in THEMES"
                :key="t.id"
                type="button"
                class="theme-tile"
                :class="{ 'is-active': t.id === activeId }"
                @click="pick(t)"
              >
                <div class="theme-preview" :style="{ background: t.preview.bg, borderColor: t.preview.border }">
                  <div class="theme-preview__side" :style="{ background: t.preview.sidebar, borderColor: t.preview.border }">
                    <span class="theme-preview__dot" :style="{ background: t.preview.accent }" />
                    <span class="theme-preview__line" :style="{ background: t.preview.accent }" />
                    <span class="theme-preview__line is-muted" :style="{ background: t.preview.ink }" />
                  </div>
                  <div class="theme-preview__main">
                    <div class="theme-preview__kpis">
                      <span class="theme-preview__box" :style="{ background: t.preview.card, borderColor: t.preview.border }">
                        <i :style="{ background: t.preview.accent }" />
                      </span>
                      <span class="theme-preview__box" :style="{ background: t.preview.card, borderColor: t.preview.border }">
                        <i :style="{ background: t.preview.accent2 }" />
                      </span>
                    </div>
                    <div class="theme-preview__chart" :style="{ background: t.preview.card, borderColor: t.preview.border }">
                      <span class="theme-preview__wave" :style="{ background: `linear-gradient(90deg, ${t.preview.accent}, ${t.preview.accent2})` }" />
                    </div>
                  </div>
                </div>

                <div class="theme-tile__meta">
                  <div class="theme-tile__head">
                    <span class="theme-tile__name">{{ t.name }}</span>
                    <span class="bt-tag" :class="t.id === activeId ? 'bt-tag--success' : 'bt-tag--outline'">
                      {{ t.id === activeId ? '当前使用' : t.badge }}
                    </span>
                  </div>
                  <p class="theme-tile__desc">{{ t.subtitle }}</p>
                </div>
              </button>
            </div>
          </div>

          <div class="bt-modal__foot">
            <span class="bt-hint" style="margin-right: auto">
              选择将自动记住于本地浏览器（?theme= 参数同样支持直达）
            </span>
            <button type="button" class="bt-btn bt-btn--default bt-btn--sm" @click="emit('close')">完成</button>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.theme-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--bt-space-3);
}

@media (max-width: 780px) {
  .theme-grid {
    grid-template-columns: 1fr;
  }
}

.theme-tile {
  display: flex;
  flex-direction: column;
  gap: var(--bt-space-3);
  padding: var(--bt-space-3);
  border-radius: var(--bt-radius-md);
  border: 1.5px solid var(--bt-border);
  background: var(--bt-bg-subtle);
  text-align: left;
  cursor: pointer;
  color: var(--bt-text-1);
  transition: transform 0.16s ease, border-color 0.16s ease, box-shadow 0.16s ease;
}

.theme-tile:hover {
  transform: translateY(-2px);
  border-color: var(--bt-brand-500);
  box-shadow: var(--bt-shadow-card);
}

.theme-tile.is-active {
  border-color: var(--bt-brand-500);
  background: var(--bt-bg-active);
  box-shadow: var(--bt-shadow-glow-brand);
}

.theme-preview {
  display: flex;
  gap: 8px;
  height: 92px;
  padding: 8px;
  border-radius: 10px;
  border: 1px solid;
  overflow: hidden;
}

.theme-preview__side {
  width: 28px;
  border-radius: 6px;
  border: 1px solid;
  padding: 6px 4px;
  display: flex;
  flex-direction: column;
  gap: 5px;
  align-items: center;
}

.theme-preview__dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
}

.theme-preview__line {
  width: 100%;
  height: 4px;
  border-radius: 99px;
}

.theme-preview__line.is-muted {
  opacity: 0.24;
}

.theme-preview__main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.theme-preview__kpis {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 6px;
}

.theme-preview__box {
  height: 24px;
  border-radius: 5px;
  border: 1px solid;
  padding: 5px;
  display: flex;
  align-items: center;
}

.theme-preview__box i {
  display: block;
  width: 65%;
  height: 4px;
  border-radius: 99px;
}

.theme-preview__chart {
  flex: 1;
  border-radius: 6px;
  border: 1px solid;
  padding: 8px;
  display: flex;
  align-items: flex-end;
}

.theme-preview__wave {
  width: 100%;
  height: 5px;
  border-radius: 99px;
  opacity: 0.85;
}

.theme-tile__meta {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.theme-tile__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  flex-wrap: wrap;
}

.theme-tile__name {
  font-size: var(--bt-font-sm);
  font-weight: var(--bt-weight-semibold);
  color: var(--bt-text-1);
}

.theme-tile__desc {
  font-size: var(--bt-font-xs);
  color: var(--bt-text-3);
  line-height: 1.45;
}
</style>
