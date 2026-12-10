<template>
  <AppModal
    :open="open"
    :title="title"
    :closable="!busy"
    size="sm"
    @close="!busy && $emit('cancel')"
  >
    <p class="bt-modal__desc">{{ message }}</p>
    <AsyncProgress
      v-if="busy"
      :active="busy"
      :title="progressTitle || '正在执行操作，请稍候…'"
      :stage="progressStage"
      style="margin-top: 12px"
    />
    <template #footer>
      <button type="button" class="bt-btn bt-btn--ghost" :disabled="busy" @click="$emit('cancel')">
        取消
      </button>
      <button
        type="button"
        class="bt-btn"
        :class="danger ? 'bt-btn--danger' : 'bt-btn--primary'"
        :disabled="busy"
        @click="$emit('confirm')"
      >
        {{ busy ? '处理中…' : confirmText }}
      </button>
    </template>
  </AppModal>
</template>

<script setup>
import AppModal from './AppModal.vue'
import AsyncProgress from './AsyncProgress.vue'

defineProps({
  open: { type: Boolean, required: true },
  title: { type: String, default: '确认操作' },
  message: { type: String, required: true },
  confirmText: { type: String, default: '确认' },
  danger: { type: Boolean, default: false },
  busy: { type: Boolean, default: false },
  progressTitle: { type: String, default: '' },
  progressStage: { type: String, default: '' },
})
defineEmits(['confirm', 'cancel'])
</script>
