<template>
  <span class="status-badge" :class="`status-badge--${tone}`">
    <span
      v-if="dot"
      class="pulse-dot"
      :class="{ 'pulse-dot--still': !pulse }"
      aria-hidden="true"
    />
    <span><slot>{{ label }}</slot></span>
  </span>
</template>

<script setup>
defineProps({
  tone: { type: String, default: 'muted' }, // success | warn | danger | info | muted
  label: { type: String, default: '' },
  dot: { type: Boolean, default: true },
  pulse: { type: Boolean, default: false },
})
</script>
