<!-- 安全与账号：改密 + 安全机制说明 -->
<script setup>
import { computed, ref } from 'vue'
import AppIcon from '../../components/AppIcon.vue'
import AsyncProgress from '../../components/ui/AsyncProgress.vue'
import { authClient, passwordStrength } from '../../api/auth'
import { useUiStore } from '../../stores/ui'

const ui = useUiStore()

const oldPw = ref('')
const newPw = ref('')
const confirmPw = ref('')
const error = ref('')
const ok = ref(false)
const busy = ref(false)
const strength = ref({ ok: false })

const mismatch = computed(() => !!(confirmPw.value && confirmPw.value !== newPw.value))
const canSubmit = computed(() => !busy.value && oldPw.value.length > 0 && strength.value.ok && newPw.value === confirmPw.value)

function onNewPw() {
  strength.value = passwordStrength(newPw.value)
  ok.value = false
}

async function submit() {
  error.value = ''
  if (newPw.value !== confirmPw.value) {
    error.value = '两次输入的新密码不一致'
    return
  }
  busy.value = true
  try {
    await authClient.changePassword({ old_password: oldPw.value, new_password: newPw.value })
    ok.value = true
    oldPw.value = newPw.value = confirmPw.value = ''
    ui.notify('密码已更新')
  } catch (e) {
    error.value = e?.message || '修改失败'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="settings-stack">
    <div class="page-head">
      <div>
        <h1>安全与账号</h1>
        <p class="page-head__desc">密码 / 会话 / 严格模式</p>
      </div>
    </div>

    <section class="bt-card bt-enter" style="--i: 0" aria-labelledby="sec-pw">
      <div class="bt-card__head"><div id="sec-pw" class="bt-card__title">修改管理员密码</div></div>
      <div class="bt-card__body">
        <form class="bt-form-grid" @submit.prevent="submit">
          <label class="bt-field">
            <span class="bt-field__label">旧密码</span>
            <input v-model="oldPw" class="bt-input" type="password" autocomplete="current-password" :disabled="busy" required />
          </label>
          <label class="bt-field">
            <span class="bt-field__label">新密码</span>
            <input v-model="newPw" class="bt-input" type="password" autocomplete="new-password" :disabled="busy" required @input="onNewPw" />
          </label>
          <label class="bt-field">
            <span class="bt-field__label">确认新密码</span>
            <input v-model="confirmPw" class="bt-input" type="password" autocomplete="new-password" :disabled="busy" required />
          </label>
          <div class="span-2 bt-pw-rules" aria-label="新密码强度">
            <span class="bt-pw-rule" :class="{ 'is-ok': strength.length }">至少 10 位</span>
            <span class="bt-pw-rule" :class="{ 'is-ok': strength.lower }">小写字母</span>
            <span class="bt-pw-rule" :class="{ 'is-ok': strength.upper }">大写字母</span>
            <span class="bt-pw-rule" :class="{ 'is-ok': strength.digit }">数字</span>
            <span class="bt-pw-rule" :class="{ 'is-ok': strength.symbol }">符号</span>
          </div>
          <Transition name="page-sub">
            <div v-if="error" class="span-2 bt-alert bt-alert--error" role="alert">
              <AppIcon name="warn" aria-hidden="true" />{{ error }}
            </div>
          </Transition>
          <Transition name="page-sub">
            <div v-if="ok" class="span-2 bt-alert bt-alert--success" role="status">
              <AppIcon name="check" aria-hidden="true" />密码已更新
            </div>
          </Transition>
          <div v-if="mismatch" class="span-2 bt-alert bt-alert--error" role="alert">
            <AppIcon name="warn" aria-hidden="true" />两次输入的新密码不一致
          </div>
          <AsyncProgress
            v-if="busy"
            :active="busy"
            class="span-2"
            title="正在安全更新登录密码"
          />
          <div class="span-2">
            <button class="bt-btn bt-btn--primary" type="submit" :disabled="!canSubmit">
              <AppIcon v-if="busy" name="refresh" class="is-spin" aria-hidden="true" />
              {{ busy ? '提交中…' : '更新密码' }}
            </button>
          </div>
        </form>
      </div>
    </section>

    <section class="bt-card bt-enter" style="--i: 1" aria-labelledby="sec-mech">
      <div class="bt-card__head"><div id="sec-mech" class="bt-card__title">安全机制</div></div>
      <div class="bt-card__body">
        <ul class="bt-mech-list">
          <li><AppIcon name="shield" aria-hidden="true" />节点连接凭据全程密文存储，与业务库独立隔离</li>
          <li><AppIcon name="shield" aria-hidden="true" />管理员密码与登录状态均经过高强度加密校验，严防恶意篡改或劫持</li>
          <li><AppIcon name="shield" aria-hidden="true" />登录与改密连续失败触发递增冷却：5 分钟 → 15 分钟 → 1 小时 → 24 小时</li>
          <li><AppIcon name="shield" aria-hidden="true" />服务器监控仅执行预设安全只读检查，保障远端主机安全</li>
        </ul>
      </div>
    </section>
  </div>
</template>
