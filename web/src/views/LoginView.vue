<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { Eye, EyeOff, LoaderCircle, LogIn, ShieldCheck, UsersRound } from '@lucide/vue'
import { Code, ConnectError } from '../api/connect'
import { useAuthStore } from '../stores/auth'

const router = useRouter()
const auth = useAuthStore()
const username = ref('')
const password = ref('')
const showPassword = ref(false)
const submitting = ref(false)
const errorMessage = ref('')

async function login() {
  if (submitting.value) return
  submitting.value = true
  errorMessage.value = ''
  try {
    await auth.login(username.value, password.value)
    password.value = ''
    await router.replace({ name: 'overview' })
  } catch (error) {
    errorMessage.value = error instanceof ConnectError && error.code === Code.Unauthenticated
      ? '用户名或密码错误'
      : '暂时无法登录，请稍后重试'
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <main class="login-shell">
    <section class="brand-pane" aria-labelledby="brand-title">
      <div class="brand-lockup"><div class="brand-mark brand-mark-dark"><img src="/brand/syncnest-mark.png" alt="" /></div><div><h1 id="brand-title">SyncNest</h1><p>管理控制台</p></div></div>
      <div class="brand-status"><ShieldCheck :size="19" /><div><strong>安全会话</strong><span>受保护的管理入口</span></div></div>
    </section>
    <section class="login-pane">
      <form class="login-form" @submit.prevent="login">
        <header class="form-header"><span class="eyebrow">账户登录</span><h2>欢迎回来</h2><p>登录 SyncNest 管理控制台</p></header>
        <div class="field-group"><label for="username">用户名</label><div class="input-wrap"><UsersRound :size="18" aria-hidden="true" /><input id="username" v-model.trim="username" name="username" autocomplete="username" placeholder="请输入用户名" required autofocus /></div></div>
        <div class="field-group">
          <label for="password">密码</label>
          <div class="input-wrap"><ShieldCheck :size="18" aria-hidden="true" /><input id="password" v-model="password" name="password" :type="showPassword ? 'text' : 'password'" autocomplete="current-password" placeholder="请输入密码" required /><button class="icon-button" type="button" :title="showPassword ? '隐藏密码' : '显示密码'" :aria-label="showPassword ? '隐藏密码' : '显示密码'" @click="showPassword = !showPassword"><EyeOff v-if="showPassword" :size="18" /><Eye v-else :size="18" /></button></div>
        </div>
        <p v-if="errorMessage" class="error-message" role="alert">{{ errorMessage }}</p>
        <button class="primary-button" type="submit" :disabled="submitting"><LoaderCircle v-if="submitting" class="spin" :size="18" /><LogIn v-else :size="18" />{{ submitting ? '正在登录' : '登录' }}</button>
      </form>
    </section>
  </main>
</template>
