<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { AlertCircle, ChevronDown, LoaderCircle, Plus, RefreshCw, Search } from '@lucide/vue'
import UserDetail from '../components/users/UserDetail.vue'
import UserDialog from '../components/users/UserDialog.vue'
import UserList from '../components/users/UserList.vue'
import { useUsers } from '../composables/useUsers'
import type { User } from '../gen/admin/v1/admin_pb'
import { useAuthStore } from '../stores/auth'
import type { UserFormMode } from '../types/ui'
import { formatCount } from '../utils/format'

const router = useRouter()
const auth = useAuthStore()
const directory = useUsers()
const dialogOpen = ref(false)
const dialogMode = ref<UserFormMode>('create')

function openCreateUser() {
  dialogMode.value = 'create'
  dialogOpen.value = true
}

function openEditUser() {
  if (!directory.selectedSummary.value?.user) return
  dialogMode.value = 'edit'
  dialogOpen.value = true
}

async function handleSaved(saved: User, requiresLogin: boolean) {
  dialogOpen.value = false
  if (requiresLogin) {
    await auth.logout()
    await router.replace({ name: 'login' })
    return
  }
  if (saved.id === auth.user.value?.id) auth.replaceUser(saved)
  directory.selectedUserId.value = saved.id
  await directory.load(saved.id)
}
</script>

<template>
  <main id="directory" class="workspace">
    <header class="topbar">
      <div><span class="eyebrow">账户与权限</span><h1>用户管理</h1><p>创建账户、修改用户资料和控制登录状态</p></div>
      <div class="topbar-actions">
        <label class="global-search"><Search :size="17" /><input v-model="directory.searchQuery.value" type="search" placeholder="搜索用户名或显示名称" aria-label="搜索用户" /></label>
        <label class="role-filter"><select v-model="directory.roleFilter.value" aria-label="按角色筛选"><option value="all">全部角色</option><option value="admin">管理员</option><option value="user">普通用户</option></select><ChevronDown :size="15" aria-hidden="true" /></label>
        <label class="role-filter"><select v-model="directory.statusFilter.value" aria-label="按账户状态筛选"><option value="all">全部状态</option><option value="enabled">已启用</option><option value="disabled">已停用</option></select><ChevronDown :size="15" aria-hidden="true" /></label>
        <button class="topbar-primary" type="button" @click="openCreateUser"><Plus :size="17" />新建用户</button>
      </div>
    </header>
    <div v-if="directory.state.value === 'loaded'" class="overview-strip"><div class="overview-copy"><span class="live-dot"></span><strong>{{ directory.users.value.length }} 个账户</strong><span>{{ directory.enabledUserCount.value }} 个已启用</span><span>{{ directory.disabledUserCount.value }} 个已停用</span></div><span>共管理 {{ formatCount(directory.totalFolderCount.value) }} 个文件夹</span></div>
    <section v-if="directory.state.value === 'loading'" class="directory-message" aria-live="polite"><LoaderCircle class="spin" :size="22" /><div><strong>正在加载用户列表</strong><span>正在汇总账户状态和内容使用情况</span></div></section>
    <section v-else-if="directory.state.value === 'error'" class="directory-message directory-message-error" role="alert"><AlertCircle :size="22" /><div><strong>{{ directory.errorMessage.value }}</strong><span>请检查服务状态或使用管理员账户登录</span></div><button class="secondary-button" type="button" @click="directory.load()"><RefreshCw :size="16" />重试</button></section>
    <section v-else class="master-detail" aria-label="用户管理详情">
      <UserList :users="directory.filteredUsers.value" :total="directory.users.value.length" :selected-user-id="directory.selectedUserId.value" :sort="directory.sort.value" :status-filter="directory.statusFilter.value" @select="directory.selectUser" @update:sort="directory.sort.value = $event" />
      <UserDetail :summary="directory.selectedSummary.value" :folders="directory.folders.value" :folder-state="directory.folderState.value" @edit="openEditUser" @reload-folders="directory.loadFolders" />
    </section>
    <UserDialog :open="dialogOpen" :mode="dialogMode" :selected-user="directory.selectedSummary.value?.user" :current-user="auth.user.value" @close="dialogOpen = false" @saved="handleSaved" />
  </main>
</template>
