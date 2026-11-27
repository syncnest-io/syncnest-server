<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  CheckCircle2,
  Cloud,
  Eye,
  EyeOff,
  LayoutDashboard,
  LoaderCircle,
  LogIn,
  LogOut,
  Server,
  ShieldCheck,
  UserRound,
} from '@lucide/vue'
import { Code, ConnectError, authApi, type User } from './api'

type AuthState = 'checking' | 'anonymous' | 'authenticated'

const authState = ref<AuthState>('checking')
const user = ref<User | null>(null)
const username = ref('')
const password = ref('')
const showPassword = ref(false)
const submitting = ref(false)
const errorMessage = ref('')

const initials = computed(() => {
  const source = user.value?.displayName || user.value?.username || ''
  return source.trim().slice(0, 2).toUpperCase()
})

onMounted(async () => {
  try {
    user.value = await authApi.currentUser()
    authState.value = 'authenticated'
  } catch {
    authState.value = 'anonymous'
  }
})

async function login() {
  if (submitting.value) return
  submitting.value = true
  errorMessage.value = ''
  try {
    user.value = await authApi.login(username.value, password.value)
    password.value = ''
    authState.value = 'authenticated'
  } catch (error) {
    errorMessage.value = error instanceof ConnectError && error.code === Code.Unauthenticated
      ? '用户名或密码错误'
      : '暂时无法登录，请稍后重试'
  } finally {
    submitting.value = false
  }
}

async function logout() {
  try {
    await authApi.logout()
  } finally {
    user.value = null
    username.value = ''
    password.value = ''
    authState.value = 'anonymous'
  }
}
</script>

<template>
  <main v-if="authState === 'checking'" class="loading-screen" aria-live="polite">
    <div class="brand-mark"><Cloud :size="24" stroke-width="2" /></div>
    <LoaderCircle class="spin" :size="22" />
    <span>正在载入</span>
  </main>

  <main v-else-if="authState === 'anonymous'" class="login-shell">
    <section class="brand-pane" aria-labelledby="brand-title">
      <div class="brand-lockup">
        <div class="brand-mark brand-mark-dark"><Cloud :size="25" stroke-width="2" /></div>
        <div>
          <h1 id="brand-title">SyncNest</h1>
          <p>管理控制台</p>
        </div>
      </div>
      <div class="brand-status">
        <ShieldCheck :size="19" />
        <div>
          <strong>安全会话</strong>
          <span>受保护的管理入口</span>
        </div>
      </div>
    </section>

    <section class="login-pane">
      <form class="login-form" @submit.prevent="login">
        <header class="form-header">
          <span class="eyebrow">账户登录</span>
          <h2>欢迎回来</h2>
          <p>登录 SyncNest 管理控制台</p>
        </header>

        <div class="field-group">
          <label for="username">用户名</label>
          <div class="input-wrap">
            <UserRound :size="18" aria-hidden="true" />
            <input
              id="username"
              v-model.trim="username"
              name="username"
              autocomplete="username"
              placeholder="请输入用户名"
              required
              autofocus
            />
          </div>
        </div>

        <div class="field-group">
          <label for="password">密码</label>
          <div class="input-wrap">
            <ShieldCheck :size="18" aria-hidden="true" />
            <input
              id="password"
              v-model="password"
              name="password"
              :type="showPassword ? 'text' : 'password'"
              autocomplete="current-password"
              placeholder="请输入密码"
              required
            />
            <button
              class="icon-button"
              type="button"
              :title="showPassword ? '隐藏密码' : '显示密码'"
              :aria-label="showPassword ? '隐藏密码' : '显示密码'"
              @click="showPassword = !showPassword"
            >
              <EyeOff v-if="showPassword" :size="18" />
              <Eye v-else :size="18" />
            </button>
          </div>
        </div>

        <p v-if="errorMessage" class="error-message" role="alert">{{ errorMessage }}</p>

        <button class="primary-button" type="submit" :disabled="submitting">
          <LoaderCircle v-if="submitting" class="spin" :size="18" />
          <LogIn v-else :size="18" />
          {{ submitting ? '正在登录' : '登录' }}
        </button>
      </form>
    </section>
  </main>

  <div v-else class="app-shell">
    <aside class="sidebar">
      <div class="brand-lockup sidebar-brand">
        <div class="brand-mark"><Cloud :size="22" /></div>
        <div>
          <strong>SyncNest</strong>
          <span>管理控制台</span>
        </div>
      </div>
      <nav aria-label="主导航">
        <a class="nav-item nav-item-active" href="#overview" aria-current="page">
          <LayoutDashboard :size="18" />
          概览
        </a>
      </nav>
      <div class="sidebar-user">
        <span class="avatar avatar-small">{{ initials }}</span>
        <div>
          <strong>{{ user?.displayName }}</strong>
          <span>{{ user?.username }}</span>
        </div>
      </div>
    </aside>

    <main id="overview" class="workspace">
      <header class="topbar">
        <div>
          <span class="eyebrow">控制台</span>
          <h1>概览</h1>
        </div>
        <button class="secondary-button" type="button" @click="logout">
          <LogOut :size="17" />
          退出登录
        </button>
      </header>

      <section class="status-strip" aria-label="系统状态">
        <div>
          <CheckCircle2 :size="19" />
          <span>服务运行正常</span>
        </div>
        <span class="status-time">当前会话已认证</span>
      </section>

      <section class="content-section" aria-labelledby="account-title">
        <div class="section-heading">
          <div>
            <span class="eyebrow">账户</span>
            <h2 id="account-title">用户信息</h2>
          </div>
          <span class="role-badge"><ShieldCheck :size="15" /> 管理员</span>
        </div>

        <div class="account-layout">
          <div class="profile-summary">
            <span class="avatar">{{ initials }}</span>
            <div>
              <strong>{{ user?.displayName }}</strong>
              <span>@{{ user?.username }}</span>
            </div>
          </div>
          <dl class="detail-list">
            <div>
              <dt>用户 ID</dt>
              <dd>{{ user?.id }}</dd>
            </div>
            <div>
              <dt>用户名</dt>
              <dd>{{ user?.username }}</dd>
            </div>
            <div>
              <dt>角色</dt>
              <dd>{{ user?.role }}</dd>
            </div>
            <div>
              <dt>状态</dt>
              <dd class="active-value"><span></span>已启用</dd>
            </div>
          </dl>
        </div>
      </section>

      <section class="content-section service-section" aria-labelledby="service-title">
        <div class="service-icon"><Server :size="20" /></div>
        <div>
          <h2 id="service-title">管理服务</h2>
          <p>Admin API</p>
        </div>
        <span class="service-state"><span></span>在线</span>
      </section>
    </main>
  </div>
</template>
