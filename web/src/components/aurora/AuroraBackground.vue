<!-- ============================================================
     多主题动态背景画布：随 data-theme 自动切换氛围层
     ============================================================ -->
<script setup>
import { computed } from 'vue'
import { currentThemeId } from '../../theme'

const mode = computed(() => currentThemeId.value || 'classic')
</script>

<template>
  <div class="aurora" :class="`aurora--${mode}`" aria-hidden="true">
    <div class="aurora__base" />
    <div class="aurora__blob aurora__blob--a" />
    <div class="aurora__blob aurora__blob--b" />
    <div class="aurora__blob aurora__blob--c" />
    <div class="aurora__beam" />
    <div class="aurora__dots" />
  </div>
</template>

<style scoped>
.aurora {
  position: fixed;
  inset: 0;
  z-index: var(--bt-z-background);
  overflow: hidden;
  pointer-events: none;
  transition: opacity 0.25s ease;
}

.aurora__base {
  position: absolute;
  inset: 0;
  background: linear-gradient(160deg, #e8f0fd 0%, #f1edfc 50%, #eaf6f3 100%);
  transition: background 0.3s ease;
}

.aurora__blob {
  position: absolute;
  border-radius: 50%;
  filter: blur(78px);
  opacity: 0.72;
  will-change: transform;
  transform: translateZ(0);
}

.aurora__blob--a {
  width: 58vw;
  height: 58vw;
  max-width: 780px;
  max-height: 780px;
  min-width: 320px;
  min-height: 320px;
  top: -16%;
  left: -8%;
  background: radial-gradient(circle, rgba(114, 178, 255, 0.62), transparent 68%);
  animation: aurora-drift-a 38s ease-in-out infinite;
}

.aurora__blob--b {
  width: 52vw;
  height: 52vw;
  max-width: 700px;
  max-height: 700px;
  min-width: 300px;
  min-height: 300px;
  top: 8%;
  right: -12%;
  background: radial-gradient(circle, rgba(196, 168, 255, 0.56), transparent 68%);
  animation: aurora-drift-b 44s ease-in-out infinite;
}

.aurora__blob--c {
  width: 48vw;
  height: 48vw;
  max-width: 660px;
  max-height: 660px;
  min-width: 280px;
  min-height: 280px;
  bottom: -8%;
  left: 24%;
  background: radial-gradient(circle, rgba(116, 227, 200, 0.54), transparent 68%);
  animation: aurora-drift-c 48s ease-in-out infinite;
}

.aurora__beam {
  position: absolute;
  inset: 0;
  background: radial-gradient(
    ellipse 55% 42% at 50% -10%,
    rgba(56, 189, 248, 0.2),
    rgba(139, 92, 246, 0.08) 55%,
    transparent 75%
  );
  animation: aurora-beam 7s ease-in-out infinite;
}

.aurora__dots {
  position: absolute;
  inset: 0;
  background-image: radial-gradient(circle, rgba(51, 65, 110, 0.09) 1px, transparent 1px);
  background-size: 26px 26px;
  mask-image: linear-gradient(180deg, rgba(0, 0, 0, 0.7), transparent 68%);
  -webkit-mask-image: linear-gradient(180deg, rgba(0, 0, 0, 0.7), transparent 68%);
}

/* Toy Studio：暖白手账纸点阵 + 克制的积木水彩晕染 */
.aurora--toy .aurora__base {
  background: #f6f3eb;
}

.aurora--toy .aurora__blob {
  filter: blur(90px);
  opacity: 0.48;
  animation: none;
}

.aurora--toy .aurora__blob--a {
  background: radial-gradient(circle, rgba(147, 197, 253, 0.55), transparent 68%);
}

.aurora--toy .aurora__blob--b {
  background: radial-gradient(circle, rgba(254, 215, 170, 0.55), transparent 68%);
}

.aurora--toy .aurora__blob--c {
  background: radial-gradient(circle, rgba(167, 243, 208, 0.45), transparent 68%);
}

.aurora--toy .aurora__beam {
  opacity: 0;
  animation: none;
}

.aurora--toy .aurora__dots {
  background-image: radial-gradient(circle, rgba(38, 50, 77, 0.09) 1.25px, transparent 1.25px);
  background-size: 22px 22px;
  mask-image: none;
  -webkit-mask-image: none;
}

/* Midnight Dark：深空极夜晕染与星点网格 */
.aurora--midnight .aurora__base {
  background: linear-gradient(160deg, #090e1a 0%, #0f172a 55%, #0b1324 100%);
}

.aurora--midnight .aurora__blob {
  opacity: 0.36;
}

.aurora--midnight .aurora__blob--a {
  background: radial-gradient(circle, rgba(14, 165, 233, 0.38), transparent 68%);
}

.aurora--midnight .aurora__blob--b {
  background: radial-gradient(circle, rgba(99, 102, 241, 0.34), transparent 68%);
}

.aurora--midnight .aurora__blob--c {
  background: radial-gradient(circle, rgba(16, 185, 129, 0.24), transparent 68%);
}

.aurora--midnight .aurora__dots {
  background-image: radial-gradient(circle, rgba(148, 163, 184, 0.14) 1px, transparent 1px);
}

@keyframes aurora-drift-a {
  0%,
  100% {
    transform: translate(0, 0) scale(1);
  }
  33% {
    transform: translate(5vw, 3vh) scale(1.07);
  }
  66% {
    transform: translate(-3vw, 5vh) scale(0.96);
  }
}

@keyframes aurora-drift-b {
  0%,
  100% {
    transform: translate(0, 0) scale(1);
  }
  50% {
    transform: translate(-6vw, 6vh) scale(1.09);
  }
}

@keyframes aurora-drift-c {
  0%,
  100% {
    transform: translate(0, 0) scale(1);
  }
  40% {
    transform: translate(4vw, -5vh) scale(1.06);
  }
  75% {
    transform: translate(-4vw, -2vh) scale(0.95);
  }
}

@keyframes aurora-beam {
  0%,
  100% {
    opacity: 0.75;
  }
  50% {
    opacity: 1;
  }
}

@media (prefers-reduced-motion: reduce) {
  .aurora__blob,
  .aurora__beam {
    animation: none;
  }
}
</style>
