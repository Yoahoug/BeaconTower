<template>
  <Teleport to="body">
    <Transition name="drawer">
      <div
        v-if="open"
        class="bt-drawer-mask"
        role="dialog"
        aria-modal="true"
        :aria-label="title"
        @click.self="onBackdrop"
      >
        <aside class="bt-drawer" :style="{ '--drawer-w': width }" @click.stop>
          <header class="bt-drawer__head">
            <div style="min-width: 0">
              <div class="bt-drawer__title">
                <slot name="title">{{ title }}</slot>
              </div>
              <p v-if="subtitle" class="bt-drawer__sub">{{ subtitle }}</p>
            </div>
            <button
              v-if="closable"
              type="button"
              class="bt-modal__close"
              aria-label="关闭抽屉"
              @click="requestClose"
            >
              <AppIcon name="close" />
            </button>
          </header>

          <div v-if="confirmDiscard" class="bt-dirty-bar" role="alert">
            <span>{{ draftSaved ? '抽屉内有未保存修改（草稿已暂存），确定关闭吗？' : '当前有未保存修改，确定放弃并关闭抽屉吗？' }}</span>
            <div class="bt-dirty-bar__actions">
              <button type="button" class="bt-btn bt-btn--default bt-btn--sm" @click="confirmDiscard = false">
                继续编辑
              </button>
              <button type="button" class="bt-btn bt-btn--danger bt-btn--sm" @click="forceClose">
                {{ draftSaved ? '暂存并关闭' : '放弃并关闭' }}
              </button>
            </div>
          </div>

          <div class="bt-drawer__body">
            <slot />
          </div>
          <footer v-if="$slots.footer" class="bt-drawer__foot">
            <slot name="footer" />
          </footer>
        </aside>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import { onBeforeUnmount, ref, watch } from 'vue'
import AppIcon from '../AppIcon.vue'

const props = defineProps({
  open: { type: Boolean, default: false },
  title: { type: String, default: '' },
  subtitle: { type: String, default: '' },
  width: { type: String, default: '600px' },
  closable: { type: Boolean, default: true },
  closeOnBackdrop: { type: Boolean, default: false },
  dirty: { type: Boolean, default: false },
  draftSaved: { type: Boolean, default: false },
})

const emit = defineEmits(['close'])
const confirmDiscard = ref(false)

function requestClose() {
  if (!props.closable) return
  if (props.dirty && !confirmDiscard.value) {
    confirmDiscard.value = true
    return
  }
  confirmDiscard.value = false
  emit('close')
}

function forceClose() {
  confirmDiscard.value = false
  emit('close')
}

function onBackdrop() {
  if (props.closable && props.closeOnBackdrop && !props.dirty) {
    emit('close')
  }
}

function onKeyDown(e) {
  if (e.key === 'Escape' && props.open && props.closable) {
    requestClose()
  }
}

watch(
  () => props.open,
  (val) => {
    confirmDiscard.value = false
    if (val) {
      window.addEventListener('keydown', onKeyDown)
    } else {
      window.removeEventListener('keydown', onKeyDown)
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeyDown)
})
</script>

<style scoped>
.bt-dirty-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 12px;
  padding: 10px 14px;
  margin: 0 var(--bt-space-5) 8px;
  border-radius: var(--bt-radius-md);
  background: var(--bt-warning-100);
  border: 1px solid rgba(217, 119, 6, 0.35);
  color: var(--bt-text-1);
  font-size: var(--bt-font-xs);
}

.bt-dirty-bar__actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
</style>
