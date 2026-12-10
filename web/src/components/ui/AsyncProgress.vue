<template>
  <div v-if="active" class="bt-async-box" role="status" aria-live="polite">
    <div class="bt-async-box__head">
      <span class="bt-async-box__dot" aria-hidden="true" />
      <span class="bt-async-box__title">{{ title }}</span>
      <span class="bt-async-box__time tnum">已耗时 {{ shownElapsed }}s</span>
    </div>
    <div class="bt-async-bar" aria-hidden="true">
      <div
        class="bt-async-bar__fill"
        :class="{ 'is-indeterminate': percent == null }"
        :style="percent != null ? { width: `${Math.max(4, Math.min(100, percent))}%` } : undefined"
      />
    </div>
    <p v-if="stage || hint" class="bt-async-box__sub">
      <span v-if="stage">{{ stage }}</span>
      <span v-if="stage && hint"> · </span>
      <span v-if="hint">{{ hint }}</span>
    </p>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'

const props = defineProps({
  active: { type: Boolean, default: false },
  title: { type: String, default: '正在处理请求，请稍候…' },
  stage: { type: String, default: '' },
  hint: { type: String, default: '' },
  percent: { type: Number, default: null },
  elapsedS: { type: Number, default: null },
})

const localElapsed = ref(0)
let timer = null

function stopTimer() {
  if (timer) {
    clearInterval(timer)
    timer = null
  }
}

watch(
  () => props.active,
  (on) => {
    stopTimer()
    localElapsed.value = 0
    if (on && props.elapsedS == null) {
      timer = setInterval(() => {
        localElapsed.value += 1
      }, 1000)
    }
  },
  { immediate: true },
)

onBeforeUnmount(stopTimer)

const shownElapsed = computed(() => (props.elapsedS != null ? props.elapsedS : localElapsed.value))
</script>

<style scoped>
.bt-async-box {
  display: flex;
  flex-direction: column;
  gap: 7px;
  padding: 10px 12px;
  border-radius: var(--bt-radius-md);
  border: 1px solid rgba(14, 165, 233, 0.28);
  background: var(--bt-brand-50, rgba(14, 165, 233, 0.08));
}

.bt-async-box__head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  font-size: var(--bt-font-xs);
}

.bt-async-box__dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
  background: var(--bt-brand-500);
  animation: bt-async-pulse 1.2s ease-in-out infinite;
}

.bt-async-box__title {
  flex: 1;
  min-width: 0;
  font-weight: var(--bt-weight-semibold);
  color: var(--bt-text-1);
}

.bt-async-box__time {
  flex-shrink: 0;
  font-size: 11px;
  font-weight: var(--bt-weight-semibold);
  color: var(--bt-brand-600);
}

.bt-async-bar {
  position: relative;
  height: 6px;
  border-radius: 99px;
  overflow: hidden;
  background: rgba(148, 163, 184, 0.22);
}

.bt-async-bar__fill {
  height: 100%;
  border-radius: 99px;
  background: var(--bt-brand-gradient);
  transition: width 0.25s ease;
}

.bt-async-bar__fill.is-indeterminate {
  width: 42%;
  animation: bt-async-slide 1.25s ease-in-out infinite;
}

.bt-async-box__sub {
  margin: 0;
  font-size: 11.5px;
  line-height: 1.45;
  color: var(--bt-text-3);
}

@keyframes bt-async-slide {
  0% {
    transform: translateX(-110%);
  }
  100% {
    transform: translateX(260%);
  }
}

@keyframes bt-async-pulse {
  0%,
  100% {
    opacity: 0.45;
    transform: scale(0.9);
  }
  50% {
    opacity: 1;
    transform: scale(1.15);
  }
}
</style>
