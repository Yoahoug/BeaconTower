<template>
  <Teleport to="body">
    <Transition name="modal">
      <div
        v-if="open"
        class="bt-modal-mask"
        role="dialog"
        aria-modal="true"
        :aria-label="title || '对话框'"
        @click.self="onBackdrop"
      >
        <div
          class="bt-modal"
          :class="[
            size === 'sm' ? 'bt-modal--sm' : '',
            size === 'lg' ? 'bt-modal--lg' : '',
            size === 'xl' ? 'bt-modal--xl' : '',
          ]"
          @click.stop
        >
          <div class="bt-modal__head">
            <div style="min-width: 0">
              <div class="bt-modal__title">
                <slot name="title">{{ title }}</slot>
              </div>
              <p v-if="subtitle" class="bt-modal__head-sub">{{ subtitle }}</p>
            </div>
            <button
              v-if="closable"
              type="button"
              class="bt-modal__close"
              aria-label="关闭窗口"
              @click="requestClose"
            >
              <AppIcon name="close" />
            </button>
          </div>

          <div v-if="confirmDiscard" class="bt-dirty-bar" role="alert">
            <span>
              {{ draftSaved ? '当前存在未保存修改（草稿已本地暂存，重新打开可恢复），确定关闭吗？' : '当前有未保存修改，确定放弃修改并关闭窗口吗？' }}
            </span>
            <div class="bt-dirty-bar__actions">
              <button type="button" class="bt-btn bt-btn--default bt-btn--sm" @click="confirmDiscard = false">
                继续编辑
              </button>
              <button type="button" class="bt-btn bt-btn--danger bt-btn--sm" @click="forceClose">
                {{ draftSaved ? '暂存并关闭' : '放弃并关闭' }}
              </button>
            </div>
          </div>

          <div class="bt-modal__body">
            <slot />
          </div>

          <div v-if="$slots.footer" class="bt-modal__foot">
            <slot name="footer" />
          </div>
        </div>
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
  size: { type: String, default: 'md' }, // sm | md | lg | xl
  closable: { type: Boolean, default: true },
  // 表单弹窗默认禁止点击空白遮罩误关闭，避免填写半天的数据直接丢失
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
  margin: 0 0 10px;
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
