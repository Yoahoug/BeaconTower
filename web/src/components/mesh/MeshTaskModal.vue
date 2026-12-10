<!-- ============================================================
     组网异步任务时间线弹窗（2s 轮询步骤执行与原始输出）
     ============================================================ -->
<script setup>
import AppModal from '../ui/AppModal.vue'
import AsyncProgress from '../ui/AsyncProgress.vue'
import StatusBadge from '../ui/StatusBadge.vue'
import AppIcon from '../AppIcon.vue'

defineProps({
  open: { type: Boolean, default: false },
  taskId: { type: Number, default: 0 },
  task: { type: Object, default: null },
  error: { type: String, default: '' },
})

defineEmits(['close'])

function taskStatusMeta(s) {
  switch (s) {
    case 'running': return { label: '执行中', tone: 'info', pulse: true }
    case 'done': return { label: '完成', tone: 'success', pulse: false }
    case 'partial': return { label: '部分成功', tone: 'warn', pulse: false }
    default: return { label: '失败', tone: 'danger', pulse: false }
  }
}

function stepMeta(s) {
  switch (s) {
    case 'ok': return { label: '成功', tone: 'success', pulse: false }
    case 'running': return { label: '进行中', tone: 'info', pulse: true }
    case 'failed': return { label: '失败', tone: 'danger', pulse: false }
    case 'skipped': return { label: '跳过', tone: 'muted', pulse: false }
    default: return { label: '等待', tone: 'muted', pulse: false }
  }
}
</script>

<template>
  <AppModal
    :open="open"
    size="lg"
    :close-on-backdrop="!!task && task.status !== 'running'"
    @close="$emit('close')"
  >
    <template #title>
      <div style="display:flex;align-items:center;gap:10px">
        <span>编排任务 #{{ taskId }}</span>
        <StatusBadge
          v-if="task"
          :tone="taskStatusMeta(task.status).tone"
          :label="taskStatusMeta(task.status).label"
          :pulse="taskStatusMeta(task.status).pulse"
        />
      </div>
    </template>

    <AsyncProgress
      v-if="task?.status === 'running'"
      :active="true"
      title="WireGuard 编排任务执行中"
      stage="正在逐步骤通过 SSH 下发与校验远端节点状态…"
      style="margin-bottom: 12px"
    />

    <div class="bt-step-list">
      <div v-for="st in task?.steps || []" :key="st.id" class="bt-step-item" style="flex-direction:column;gap:6px">
        <div style="display:flex;align-items:center;gap:8px">
          <StatusBadge
            :tone="stepMeta(st.status).tone"
            :label="stepMeta(st.status).label"
            :pulse="stepMeta(st.status).pulse"
          />
          <strong style="font-size:13px">{{ st.title }}</strong>
        </div>
        <pre v-if="st.log" class="task-log mono">{{ st.log }}</pre>
      </div>
      <div v-if="error" class="bt-alert bt-alert--error" role="alert">
        <AppIcon name="warn" />{{ error }}
      </div>
      <div v-if="!task && !error" class="bt-text-muted" style="padding:18px;text-align:center">正在获取任务执行进度…</div>
    </div>

    <template #footer>
      <button class="bt-btn bt-btn--ghost" type="button" @click="$emit('close')">关闭</button>
    </template>
  </AppModal>
</template>

<style scoped>
.task-log {
  width: 100%;
  margin: 0;
  padding: 8px 10px;
  border-radius: var(--bt-radius-xs);
  background: rgba(16, 26, 46, 0.05);
  font-size: 11px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-all;
  max-height: 180px;
  overflow-y: auto;
}
</style>
