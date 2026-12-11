<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { AlertCircle, CheckCircle2, KeyRound, LoaderCircle, LogOut, RefreshCw, ShieldCheck, X } from '@lucide/vue'
import { ConnectError } from '@connectrpc/connect'
import { authApi } from '../api/auth'
import { useAuthStore } from '../stores/auth'
import type { Session } from '../gen/admin/v1/admin_pb'
import { formatDateTime } from '../utils/format'

const auth = useAuthStore()
const sessions = ref<Session[]>([])
const loadingSessions = ref(true)
const sessionError = ref('')
const passwordForm = ref({ current: '', next: '', confirm: '' })
const passwordBusy = ref(false)
const passwordMessage = ref('')
const passwordError = ref('')
const revokeBusy = ref('')
const revokeOthersBusy = ref(false)
const revokeMessage = ref('')

const otherSessions = computed(() => sessions.value.filter((session) => !session.current))

function errorMessage(error: unknown, fallback: string): string {
  if (error instanceof ConnectError) return error.message || fallback
  return fallback
}

async function loadSessions() {
  loadingSessions.value = true
  sessionError.value = ''
  try {
    sessions.value = await authApi.listSessions()
  } catch (error) {
    sessionError.value = errorMessage(error, '无法加载登录会话')
  } finally {
    loadingSessions.value = false
  }
}

async function changePassword() {
  passwordMessage.value = ''
  passwordError.value = ''
  if (passwordForm.value.next.length < 8) {
    passwordError.value = '新密码至少需要 8 个字符'
    return
  }
  if (passwordForm.value.next !== passwordForm.value.confirm) {
    passwordError.value = '两次输入的新密码不一致'
    return
  }
  passwordBusy.value = true
  try {
    const updated = await authApi.changePassword(passwordForm.value.current, passwordForm.value.next)
    auth.replaceUser(updated)
    passwordForm.value = { current: '', next: '', confirm: '' }
    passwordMessage.value = '密码已更新，其他登录会话已退出'
    await loadSessions()
  } catch (error) {
    passwordError.value = errorMessage(error, '密码更新失败')
  } finally {
    passwordBusy.value = false
  }
}

async function revokeSession(session: Session) {
  revokeBusy.value = session.id
  revokeMessage.value = ''
  try {
    await authApi.revokeSession(session.id)
    revokeMessage.value = '会话已退出'
    await loadSessions()
  } catch (error) {
    sessionError.value = errorMessage(error, '退出会话失败')
  } finally {
    revokeBusy.value = ''
  }
}

async function revokeOthers() {
  revokeOthersBusy.value = true
  revokeMessage.value = ''
  try {
    await authApi.revokeOtherSessions()
    revokeMessage.value = '其他会话已全部退出'
    await loadSessions()
  } catch (error) {
    sessionError.value = errorMessage(error, '退出其他会话失败')
  } finally {
    revokeOthersBusy.value = false
  }
}

onMounted(loadSessions)
</script>

<template>
  <main id="settings" class="workspace settings-workspace">
    <header class="topbar">
      <div><span class="eyebrow">账户与安全</span><h1>设置</h1><p>管理管理员密码和当前账户的登录会话</p></div>
    </header>

    <div class="settings-grid">
      <section class="settings-panel" aria-labelledby="password-title">
        <header class="settings-panel-heading"><div><span class="panel-kicker">登录凭据</span><h2 id="password-title">修改密码</h2></div><KeyRound :size="19" /></header>
        <p class="settings-help">修改密码后，其他设备上的登录会话会立即失效。</p>
        <form class="settings-form" @submit.prevent="changePassword">
          <div class="field-group"><label for="current-password">当前密码</label><input id="current-password" v-model="passwordForm.current" type="password" autocomplete="current-password" required /></div>
          <div class="field-group"><label for="new-password">新密码</label><input id="new-password" v-model="passwordForm.next" type="password" autocomplete="new-password" minlength="8" required /><small>至少 8 个字符</small></div>
          <div class="field-group"><label for="confirm-password">确认新密码</label><input id="confirm-password" v-model="passwordForm.confirm" type="password" autocomplete="new-password" required /></div>
          <p v-if="passwordError" class="settings-error" role="alert"><AlertCircle :size="16" />{{ passwordError }}</p>
          <p v-if="passwordMessage" class="settings-success" role="status"><CheckCircle2 :size="16" />{{ passwordMessage }}</p>
          <button class="primary-button settings-submit" type="submit" :disabled="passwordBusy"><LoaderCircle v-if="passwordBusy" class="spin" :size="16" /><ShieldCheck v-else :size="16" />{{ passwordBusy ? '正在更新' : '更新密码' }}</button>
        </form>
      </section>

      <section class="settings-panel settings-sessions-panel" aria-labelledby="sessions-title">
        <header class="settings-panel-heading"><div><span class="panel-kicker">访问控制</span><h2 id="sessions-title">登录会话</h2></div><button class="icon-button" type="button" title="刷新会话" aria-label="刷新会话" :disabled="loadingSessions" @click="loadSessions"><RefreshCw :class="{ spin: loadingSessions }" :size="18" /></button></header>
        <div class="session-toolbar"><p class="settings-help">查看并退出仍在使用的管理后台会话。</p><button v-if="otherSessions.length" class="secondary-button" type="button" :disabled="revokeOthersBusy" @click="revokeOthers"><LoaderCircle v-if="revokeOthersBusy" class="spin" :size="15" /><LogOut v-else :size="15" />退出其他会话</button></div>
        <p v-if="sessionError" class="settings-error" role="alert"><AlertCircle :size="16" />{{ sessionError }}</p>
        <p v-if="revokeMessage" class="settings-success" role="status"><CheckCircle2 :size="16" />{{ revokeMessage }}</p>
        <div v-if="loadingSessions" class="settings-loading"><LoaderCircle class="spin" :size="20" />正在加载会话</div>
        <div v-else-if="!sessions.length" class="settings-empty">当前没有可用的登录会话</div>
        <div v-else class="session-list">
          <article v-for="session in sessions" :key="session.id" class="session-row">
            <span class="session-icon"><ShieldCheck :size="17" /></span>
            <div class="session-copy"><strong>{{ session.label }} <span v-if="session.current" class="session-current">当前会话</span></strong><span>最近活动 {{ formatDateTime(session.lastSeenAt) }}</span><small>将于 {{ formatDateTime(session.expiresAt) }} 过期</small></div>
            <button v-if="!session.current" class="icon-button session-revoke" type="button" title="退出此会话" aria-label="退出此会话" :disabled="revokeBusy === session.id" @click="revokeSession(session)"><LoaderCircle v-if="revokeBusy === session.id" class="spin" :size="16" /><X v-else :size="17" /></button>
          </article>
        </div>
      </section>
    </div>
  </main>
</template>
