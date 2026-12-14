<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { Activity, Gauge, LayoutDashboard, LogOut, Settings, SlidersHorizontal, UsersRound } from '@lucide/vue'
import { useAuthStore } from '../../stores/auth'
import { useNavigationStore } from '../../stores/navigation'
import { userInitials } from '../../utils/user'

const router = useRouter()
const auth = useAuthStore()
const navigation = useNavigationStore()
const initials = computed(() => userInitials(auth.user.value))

async function logout() {
  await auth.logout()
  navigation.reset()
  await router.replace({ name: 'login' })
}
</script>

<template>
  <aside class="sidebar">
    <div class="brand-lockup sidebar-brand"><div class="brand-mark"><img src="/brand/syncnest-mark.png" alt="" /></div><div><strong>SyncNest</strong><span>管理控制台</span></div></div>
    <nav aria-label="主导航">
      <span class="nav-label">工作区</span>
      <RouterLink class="nav-item" active-class="nav-item-active" :to="{ name: 'overview' }"><LayoutDashboard :size="18" />概览<span v-if="navigation.metrics.overviewIssues" class="nav-count nav-count-alert">{{ navigation.metrics.overviewIssues }}</span></RouterLink>
      <RouterLink class="nav-item" active-class="nav-item-active" :to="{ name: 'directory' }"><UsersRound :size="18" />用户管理<span v-if="navigation.metrics.users" class="nav-count">{{ navigation.metrics.users }}</span></RouterLink>
      <RouterLink class="nav-item" active-class="nav-item-active" :to="{ name: 'transfers' }"><Activity :size="18" />传输活动<span v-if="navigation.metrics.activeTransfers" class="nav-count">{{ navigation.metrics.activeTransfers }}</span></RouterLink>
      <span class="nav-label nav-label-spaced">系统</span>
      <RouterLink class="nav-item" active-class="nav-item-active" :to="{ name: 'service-status' }"><Gauge :size="18" />服务状态</RouterLink>
      <RouterLink class="nav-item" active-class="nav-item-active" :to="{ name: 'policy' }"><SlidersHorizontal :size="18" />策略设置</RouterLink>
      <RouterLink class="nav-item" active-class="nav-item-active" :to="{ name: 'settings' }"><Settings :size="18" />设置</RouterLink>
    </nav>
    <div class="sidebar-user">
      <span class="avatar avatar-admin">{{ initials }}</span>
      <div><strong>{{ auth.user.value?.displayName || auth.user.value?.username }}</strong><span>@{{ auth.user.value?.username }}</span></div>
      <button class="icon-button icon-button-dark" type="button" title="退出登录" aria-label="退出登录" @click="logout"><LogOut :size="17" /></button>
    </div>
  </aside>
</template>
