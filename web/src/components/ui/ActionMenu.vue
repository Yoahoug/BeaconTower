<template>
  <button
    ref="triggerEl"
    type="button"
    class="bt-btn bt-btn--ghost bt-btn--sm"
    :class="triggerClass"
    :aria-expanded="open"
    aria-haspopup="menu"
    @click.stop="toggle"
  >
    <slot name="trigger">
      <AppIcon name="more" />
      <span v-if="label">{{ label }}</span>
    </slot>
  </button>

  <Teleport to="body">
    <Transition name="pop">
      <div
        v-if="open"
        ref="menuEl"
        class="bt-pop-menu"
        role="menu"
        :style="{ left: `${pos.left}px`, top: `${pos.top}px` }"
        @click.stop
      >
        <template v-for="(item, idx) in items" :key="item.key || idx">
          <div v-if="item.divider" class="bt-pop-menu__sep" role="separator" />
          <button
            v-else
            type="button"
            role="menuitem"
            class="bt-pop-menu__item"
            :class="{ 'bt-pop-menu__item--danger': item.danger }"
            :disabled="!!item.disabled"
            @click="choose(item)"
          >
            <AppIcon v-if="item.icon" :name="item.icon" />
            <span>{{ item.label }}</span>
          </button>
        </template>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import { nextTick, onBeforeUnmount, ref } from 'vue'
import AppIcon from '../AppIcon.vue'

const props = defineProps({
  items: { type: Array, default: () => [] }, // [{ key?, label, icon?, danger?, disabled?, divider?, action? }]
  label: { type: String, default: '' },
  align: { type: String, default: 'right' }, // left | right
  triggerClass: { type: String, default: '' },
})

const emit = defineEmits(['select'])

const open = ref(false)
const triggerEl = ref(null)
const menuEl = ref(null)
const pos = ref({ left: 0, top: 0 })

function reposition() {
  const tr = triggerEl.value
  const mn = menuEl.value
  if (!tr || !mn) return
  const r = tr.getBoundingClientRect()
  const mw = mn.offsetWidth || 184
  const mh = mn.offsetHeight || 160
  let left = props.align === 'right' ? r.right - mw : r.left
  left = Math.max(8, Math.min(left, window.innerWidth - mw - 8))
  let top = r.bottom + 6
  if (top + mh > window.innerHeight - 8 && r.top - mh - 6 > 8) {
    top = r.top - mh - 6
  }
  pos.value = { left, top }
}

function close() {
  if (!open.value) return
  open.value = false
  unbind()
}

function onDocClick(e) {
  if (triggerEl.value?.contains(e.target) || menuEl.value?.contains(e.target)) return
  close()
}

function onKey(e) {
  if (e.key === 'Escape') close()
}

function onScroll() {
  close()
}

function bind() {
  window.addEventListener('click', onDocClick, true)
  window.addEventListener('keydown', onKey)
  window.addEventListener('scroll', onScroll, true)
  window.addEventListener('resize', close)
}

function unbind() {
  window.removeEventListener('click', onDocClick, true)
  window.removeEventListener('keydown', onKey)
  window.removeEventListener('scroll', onScroll, true)
  window.removeEventListener('resize', close)
}

async function toggle() {
  if (open.value) {
    close()
    return
  }
  open.value = true
  bind()
  await nextTick()
  reposition()
}

function choose(item) {
  if (item.disabled) return
  close()
  if (typeof item.action === 'function') item.action()
  emit('select', item.key || item.label)
}

onBeforeUnmount(unbind)
</script>
