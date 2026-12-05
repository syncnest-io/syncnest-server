<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import type { Timestamp } from '@bufbuild/protobuf/wkt'
import {
  Activity,
  AlertCircle,
  ChevronDown,
  Cloud,
  Eye,
  EyeOff,
  Folder,
  FolderSync,
  Gauge,
  HardDrive,
  LayoutDashboard,
  LoaderCircle,
  LogIn,
  LogOut,
  Pencil,
  Plus,
  RefreshCw,
  Save,
  Search,
  Settings,
  ShieldCheck,
  UsersRound,
  X,
} from '@lucide/vue'
import {
  Code,
  ConnectError,
  authApi,
  directoryApi,
  userApi,
  type User,
  type UserFolder,
  type UserSummary,
} from './api'

type AuthState = 'checking' | 'anonymous' | 'authenticated'
type LoadState = 'idle' | 'loading' | 'loaded' | 'error'
type UserSort = 'name' | 'folders'
type UserFormMode = 'create' | 'edit'

const authState = ref<AuthState>('checking')
const directoryState = ref<LoadState>('idle')
const folderState = ref<LoadState>('idle')
const user = ref<User | null>(null)
const users = ref<UserSummary[]>([])
const folders = ref<UserFolder[]>([])
const selectedUserId = ref('')
const username = ref('')
const password = ref('')
const showPassword = ref(false)
const submitting = ref(false)
const errorMessage = ref('')
const directoryError = ref('')
const searchQuery = ref('')
const roleFilter = ref('all')
const userSort = ref<UserSort>('name')
const userFormMode = ref<UserFormMode>('create')
const userDialogOpen = ref(false)
const userFormSubmitting = ref(false)
const userFormError = ref('')
const showUserPassword = ref(false)
const userForm = reactive({
  id: '',
  username: '',
  displayName: '',
  role: 'user',
  status: 'enabled',
  password: '',
})
let folderRequest = 0

const initials = computed(() => userInitials(user.value))
const selectedSummary = computed(() => users.value.find((item) => item.user?.id === selectedUserId.value))
const selectedUser = computed(() => selectedSummary.value?.user)
const selectedInitials = computed(() => userInitials(selectedUser.value))
const totalFolderCount = computed(() => users.value.reduce((total, item) => total + item.folderCount, 0n))

const filteredUsers = computed(() => {
  const query = searchQuery.value.trim().toLocaleLowerCase()
  const result = users.value.filter((item) => {
    const current = item.user
    if (!current) return false
    const matchesRole = roleFilter.value === 'all' || current.role === roleFilter.value
    const matchesQuery = !query
      || current.displayName.toLocaleLowerCase().includes(query)
      || current.username.toLocaleLowerCase().includes(query)
    return matchesRole && matchesQuery
  })
  return result.sort((left, right) => {
    if (userSort.value === 'folders') {
      const folderDifference = Number(right.folderCount - left.folderCount)
      if (folderDifference !== 0) return folderDifference
    }
    const leftName = left.user?.displayName || left.user?.username || ''
    const rightName = right.user?.displayName || right.user?.username || ''
    return leftName.localeCompare(rightName, 'zh-CN')
  })
})

const filteredFolders = computed(() => {
  const query = searchQuery.value.trim().toLocaleLowerCase()
  if (!query) return folders.value
  return folders.value.filter((item) => item.name.toLocaleLowerCase().includes(query))
})

watch(roleFilter, async () => {
  if (directoryState.value !== 'loaded') return
  if (filteredUsers.value.some((item) => item.user?.id === selectedUserId.value)) return
  const nextUserId = filteredUsers.value[0]?.user?.id || ''
  selectedUserId.value = nextUserId
  await loadFolders(nextUserId)
})

watch(searchQuery, async (value) => {
  if (directoryState.value !== 'loaded' || !value.trim() || filteredUsers.value.length === 0) return
  if (filteredUsers.value.some((item) => item.user?.id === selectedUserId.value)) return
  await selectUser(filteredUsers.value[0]?.user?.id || '')
})

onMounted(async () => {
  try {
    user.value = await authApi.currentUser()
    authState.value = 'authenticated'
    await loadDirectory()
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
    await loadDirectory()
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
    users.value = []
    folders.value = []
    selectedUserId.value = ''
    username.value = ''
    password.value = ''
    authState.value = 'anonymous'
  }
}

async function loadDirectory() {
  directoryState.value = 'loading'
  directoryError.value = ''
  try {
    users.value = await directoryApi.listUsers()
    directoryState.value = 'loaded'
    const selectedStillExists = users.value.some((item) => item.user?.id === selectedUserId.value)
    selectedUserId.value = selectedStillExists ? selectedUserId.value : filteredUsers.value[0]?.user?.id || ''
    await loadFolders(selectedUserId.value)
  } catch (error) {
    users.value = []
    folders.value = []
    selectedUserId.value = ''
    directoryState.value = 'error'
    directoryError.value = error instanceof ConnectError && error.code === Code.PermissionDenied
      ? '当前账户没有查看用户目录的管理员权限'
      : '用户与文件夹数据加载失败，请稍后重试'
  }
}

async function selectUser(userId: string) {
  if (selectedUserId.value === userId && folderState.value === 'loaded') return
  selectedUserId.value = userId
  await loadFolders(userId)
}

async function loadFolders(userId: string) {
  const request = ++folderRequest
  folders.value = []
  if (!userId) {
    folderState.value = 'loaded'
    return
  }
  folderState.value = 'loading'
  try {
    const result = await directoryApi.listUserFolders(userId)
    if (request !== folderRequest) return
    folders.value = result
    folderState.value = 'loaded'
  } catch {
    if (request !== folderRequest) return
    folderState.value = 'error'
  }
}

function userInitials(current?: User | null): string {
  const source = current?.displayName || current?.username || ''
  return Array.from(source.trim()).slice(0, 2).join('').toUpperCase()
}

function roleLabel(role?: string): string {
  return role === 'admin' ? '管理员' : '普通用户'
}

function userStatus(current?: User | null): string {
  return current?.status || 'enabled'
}

function statusLabel(status?: string): string {
  return status === 'disabled' ? '已停用' : '已启用'
}

function openCreateUser() {
  userFormMode.value = 'create'
  Object.assign(userForm, {
    id: '',
    username: '',
    displayName: '',
    role: 'user',
    status: 'enabled',
    password: '',
  })
  showUserPassword.value = false
  userFormError.value = ''
  userDialogOpen.value = true
}

function openEditUser() {
  if (!selectedUser.value) return
  userFormMode.value = 'edit'
  Object.assign(userForm, {
    id: selectedUser.value.id,
    username: selectedUser.value.username,
    displayName: selectedUser.value.displayName,
    role: selectedUser.value.role,
    status: userStatus(selectedUser.value),
    password: '',
  })
  showUserPassword.value = false
  userFormError.value = ''
  userDialogOpen.value = true
}

function closeUserDialog() {
  if (userFormSubmitting.value) return
  userDialogOpen.value = false
}

async function submitUserForm() {
  if (userFormSubmitting.value) return
  userFormSubmitting.value = true
  userFormError.value = ''
  try {
    let saved: User
    if (userFormMode.value === 'create') {
      saved = await userApi.createUser({
        username: userForm.username,
        password: userForm.password,
        displayName: userForm.displayName,
        role: userForm.role,
      })
    } else {
      saved = await userApi.updateUser({
        userId: userForm.id,
        password: userForm.password,
        displayName: userForm.displayName,
        role: userForm.role,
        status: userForm.status,
      })
    }
    if (saved.id === user.value?.id && userForm.password) {
      userDialogOpen.value = false
      await logout()
      return
    }
    if (saved.id === user.value?.id) user.value = saved
    selectedUserId.value = saved.id
    userDialogOpen.value = false
    await loadDirectory()
  } catch (error) {
    if (error instanceof ConnectError) {
      if (error.code === Code.AlreadyExists) userFormError.value = '该用户名已存在，请更换后重试'
      else if (error.code === Code.FailedPrecondition) userFormError.value = '不能停用当前账户或取消其管理员角色'
      else if (error.code === Code.InvalidArgument) userFormError.value = '请检查账户信息后重试'
      else if (error.code === Code.NotFound) userFormError.value = '该用户已不存在，请刷新列表'
      else userFormError.value = '保存失败，请稍后重试'
    } else {
      userFormError.value = '保存失败，请稍后重试'
    }
  } finally {
    userFormSubmitting.value = false
  }
}

function formatBytes(value?: bigint): string {
  if (value === undefined || value === 0n) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']
  let amount = Number(value)
  let unitIndex = 0
  while (amount >= 1024 && unitIndex < units.length - 1) {
    amount /= 1024
    unitIndex++
  }
  const digits = amount >= 100 || unitIndex === 0 ? 0 : amount >= 10 ? 1 : 2
  return `${amount.toFixed(digits)} ${units[unitIndex]}`
}

function formatCount(value?: bigint): string {
  return new Intl.NumberFormat('zh-CN').format(value ?? 0n)
}

function timestampDate(value?: Timestamp): Date | null {
  if (!value) return null
  return new Date(Number(value.seconds) * 1000 + Math.floor(value.nanos / 1_000_000))
}

function formatDate(value?: Timestamp): string {
  const date = timestampDate(value)
  if (!date) return '暂无记录'
  return new Intl.DateTimeFormat('zh-CN', { year: 'numeric', month: 'short', day: 'numeric' }).format(date)
}

function formatRelative(value?: Timestamp): string {
  const date = timestampDate(value)
  if (!date) return '暂无内容'
  const difference = Date.now() - date.getTime()
  if (difference >= 0 && difference < 60_000) return '刚刚'
  if (difference >= 0 && difference < 3_600_000) return `${Math.floor(difference / 60_000)} 分钟前`
  if (difference >= 0 && difference < 86_400_000) return `${Math.floor(difference / 3_600_000)} 小时前`
  if (difference >= 0 && difference < 604_800_000) return `${Math.floor(difference / 86_400_000)} 天前`
  return formatDate(value)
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
        <div><h1 id="brand-title">SyncNest</h1><p>管理控制台</p></div>
      </div>
      <div class="brand-status">
        <ShieldCheck :size="19" />
        <div><strong>安全会话</strong><span>受保护的管理入口</span></div>
      </div>
    </section>

    <section class="login-pane">
      <form class="login-form" @submit.prevent="login">
        <header class="form-header"><span class="eyebrow">账户登录</span><h2>欢迎回来</h2><p>登录 SyncNest 管理控制台</p></header>
        <div class="field-group">
          <label for="username">用户名</label>
          <div class="input-wrap"><UsersRound :size="18" aria-hidden="true" /><input id="username" v-model.trim="username" name="username" autocomplete="username" placeholder="请输入用户名" required autofocus /></div>
        </div>
        <div class="field-group">
          <label for="password">密码</label>
          <div class="input-wrap">
            <ShieldCheck :size="18" aria-hidden="true" />
            <input id="password" v-model="password" name="password" :type="showPassword ? 'text' : 'password'" autocomplete="current-password" placeholder="请输入密码" required />
            <button class="icon-button" type="button" :title="showPassword ? '隐藏密码' : '显示密码'" :aria-label="showPassword ? '隐藏密码' : '显示密码'" @click="showPassword = !showPassword"><EyeOff v-if="showPassword" :size="18" /><Eye v-else :size="18" /></button>
          </div>
        </div>
        <p v-if="errorMessage" class="error-message" role="alert">{{ errorMessage }}</p>
        <button class="primary-button" type="submit" :disabled="submitting"><LoaderCircle v-if="submitting" class="spin" :size="18" /><LogIn v-else :size="18" />{{ submitting ? '正在登录' : '登录' }}</button>
      </form>
    </section>
  </main>

  <div v-else class="app-shell">
    <aside class="sidebar">
      <div class="brand-lockup sidebar-brand"><div class="brand-mark"><Cloud :size="22" /></div><div><strong>SyncNest</strong><span>管理控制台</span></div></div>
      <nav aria-label="主导航">
        <span class="nav-label">工作区</span>
        <a class="nav-item" href="#" @click.prevent><LayoutDashboard :size="18" />概览</a>
        <a class="nav-item nav-item-active" href="#directory" aria-current="page"><UsersRound :size="18" />用户与文件夹<span v-if="users.length" class="nav-count">{{ users.length }}</span></a>
        <a class="nav-item" href="#" @click.prevent><Activity :size="18" />传输活动</a>
        <span class="nav-label nav-label-spaced">系统</span>
        <a class="nav-item" href="#" @click.prevent><Gauge :size="18" />服务状态</a>
        <a class="nav-item" href="#" @click.prevent><Settings :size="18" />设置</a>
      </nav>
      <div class="sidebar-user">
        <span class="avatar avatar-admin">{{ initials }}</span>
        <div><strong>{{ user?.displayName || user?.username }}</strong><span>@{{ user?.username }}</span></div>
        <button class="icon-button icon-button-dark" type="button" title="退出登录" aria-label="退出登录" @click="logout"><LogOut :size="17" /></button>
      </div>
    </aside>

    <main id="directory" class="workspace">
      <header class="topbar">
        <div><span class="eyebrow">管理</span><h1>用户与文件夹</h1><p>查看用户账户、已添加文件夹和内容使用情况</p></div>
        <div class="topbar-actions">
          <label class="global-search"><Search :size="17" /><input v-model="searchQuery" type="search" placeholder="搜索用户或文件夹" aria-label="搜索用户或文件夹" /></label>
          <label class="role-filter"><select v-model="roleFilter" aria-label="按角色筛选"><option value="all">全部角色</option><option value="admin">管理员</option><option value="user">普通用户</option></select><ChevronDown :size="15" aria-hidden="true" /></label>
          <button class="topbar-primary" type="button" @click="openCreateUser"><Plus :size="17" />新建用户</button>
        </div>
      </header>

      <div v-if="directoryState === 'loaded'" class="overview-strip">
        <div class="overview-copy"><span class="live-dot"></span><strong>已加载 {{ users.length }} 个账户</strong><span>共管理 {{ formatCount(totalFolderCount) }} 个文件夹</span></div>
        <span>数据来自 Admin API</span>
      </div>

      <section v-if="directoryState === 'loading'" class="directory-message" aria-live="polite"><LoaderCircle class="spin" :size="22" /><div><strong>正在加载用户目录</strong><span>正在汇总账户和文件夹数据</span></div></section>
      <section v-else-if="directoryState === 'error'" class="directory-message directory-message-error" role="alert"><AlertCircle :size="22" /><div><strong>{{ directoryError }}</strong><span>请检查服务状态或使用管理员账户登录</span></div><button class="secondary-button" type="button" @click="loadDirectory"><RefreshCw :size="16" />重试</button></section>

      <section v-else class="master-detail" aria-label="用户与文件夹详情">
        <aside class="user-panel">
          <header class="panel-heading">
            <div><h2>用户</h2><span>{{ users.length }} 个账户</span></div>
            <label class="compact-select"><select v-model="userSort" aria-label="用户排序"><option value="name">按名称</option><option value="folders">按文件夹数</option></select><ChevronDown :size="14" aria-hidden="true" /></label>
          </header>
          <div v-if="filteredUsers.length" class="user-list">
            <button v-for="item in filteredUsers" :key="item.user?.id" class="user-row" :class="{ 'user-row-selected': item.user?.id === selectedUserId, 'user-row-disabled': userStatus(item.user) === 'disabled' }" type="button" @click="selectUser(item.user?.id || '')">
              <span class="avatar">{{ userInitials(item.user) }}</span>
              <span class="user-copy"><strong>{{ item.user?.displayName || item.user?.username }}</strong><small>@{{ item.user?.username }}</small></span>
              <span class="user-meta"><span>{{ formatCount(item.folderCount) }} 个文件夹</span><small>{{ roleLabel(item.user?.role) }} · {{ statusLabel(userStatus(item.user)) }}</small></span>
            </button>
          </div>
          <div v-else class="panel-empty">没有匹配的用户</div>
          <footer class="user-panel-footer"><span>显示 {{ filteredUsers.length }} / {{ users.length }}</span><span>{{ roleFilter === 'all' ? '全部角色' : roleLabel(roleFilter) }}</span></footer>
        </aside>

        <div v-if="selectedSummary" class="detail-panel">
          <section class="profile-band" aria-labelledby="selected-user">
            <div class="profile-identity"><span class="avatar avatar-large">{{ selectedInitials }}</span><div><div class="name-line"><h2 id="selected-user">{{ selectedUser?.displayName || selectedUser?.username }}</h2><span class="role-badge"><ShieldCheck :size="14" />{{ roleLabel(selectedUser?.role) }}</span></div><p>@{{ selectedUser?.username }} · ID {{ selectedUser?.id }}</p></div><button class="profile-edit-button" type="button" title="编辑用户" aria-label="编辑用户" @click="openEditUser"><Pencil :size="16" /></button></div>
            <dl class="profile-facts"><div><dt>账户状态</dt><dd :class="userStatus(selectedUser) === 'disabled' ? 'status-muted' : 'status-good'"><span></span>{{ statusLabel(userStatus(selectedUser)) }}</dd></div><div><dt>创建时间</dt><dd>{{ formatDate(selectedSummary.createdAt) }}</dd></div><div><dt>内容更新</dt><dd>{{ formatRelative(selectedSummary.lastContentUpdatedAt) }}</dd></div></dl>
          </section>

          <section class="metrics" aria-label="用户存储概况">
            <div><span class="metric-icon metric-icon-green"><FolderSync :size="18" /></span><span><strong>{{ formatCount(selectedSummary.folderCount) }}</strong><small>已添加文件夹</small></span></div>
            <div><span class="metric-icon metric-icon-blue"><HardDrive :size="18" /></span><span><strong>{{ formatBytes(selectedSummary.storageBytes) }}</strong><small>已用空间</small></span></div>
            <div><span class="metric-icon metric-icon-amber"><Folder :size="18" /></span><span><strong>{{ formatCount(selectedSummary.fileCount) }}</strong><small>文件总数</small></span></div>
          </section>

          <section class="folder-section" aria-labelledby="folder-title">
            <header class="folder-heading"><div><h2 id="folder-title">已添加文件夹</h2><p>此用户在桌面客户端中添加的根目录</p></div><span class="folder-total">{{ filteredFolders.length }} 个目录</span></header>
            <div v-if="folderState === 'loading'" class="folder-message" aria-live="polite"><LoaderCircle class="spin" :size="20" />正在加载文件夹</div>
            <div v-else-if="folderState === 'error'" class="folder-message folder-message-error" role="alert"><AlertCircle :size="20" />文件夹加载失败<button type="button" @click="loadFolders(selectedUserId)">重试</button></div>
            <div v-else-if="!filteredFolders.length" class="folder-message"><Folder :size="21" />{{ searchQuery ? '没有匹配的文件夹' : '该用户尚未添加文件夹' }}</div>
            <div v-else class="folder-table" role="table" aria-label="已添加文件夹列表">
              <div class="folder-table-head" role="row"><span role="columnheader">文件夹</span><span role="columnheader">文件</span><span role="columnheader">大小</span><span role="columnheader">内容更新</span><span role="columnheader">修订</span><span role="columnheader">状态</span></div>
              <div v-for="item in filteredFolders" :key="item.id" class="folder-row" role="row">
                <div class="folder-name" role="cell"><span class="folder-icon"><Folder :size="19" /></span><span><strong>{{ item.name }}</strong><small>目录 ID {{ item.id }}</small></span></div>
                <span class="tabular" role="cell">{{ formatCount(item.fileCount) }}</span><span class="tabular" role="cell">{{ formatBytes(item.storageBytes) }}</span><span role="cell">{{ formatRelative(item.updatedAt || item.clientUpdatedAt) }}</span><span class="tabular" role="cell">#{{ formatCount(item.revision) }}</span><span role="cell"><span class="sync-state"><i></i>已收录</span></span>
              </div>
            </div>
          </section>
        </div>

        <div v-else class="detail-empty"><UsersRound :size="26" /><strong>暂无用户</strong><span>创建用户后，其文件夹信息会显示在这里</span></div>
      </section>
    </main>

    <Teleport to="body">
      <div v-if="userDialogOpen" class="dialog-backdrop" @click.self="closeUserDialog" @keydown.esc="closeUserDialog">
        <section class="user-dialog" role="dialog" aria-modal="true" :aria-labelledby="userFormMode === 'create' ? 'create-user-title' : 'edit-user-title'">
          <header class="dialog-header">
            <div><span class="eyebrow">账户管理</span><h2 :id="userFormMode === 'create' ? 'create-user-title' : 'edit-user-title'">{{ userFormMode === 'create' ? '新建用户' : '编辑用户' }}</h2><p>{{ userFormMode === 'create' ? '创建可登录桌面客户端的账户' : `更新 @${userForm.username} 的账户设置` }}</p></div>
            <button class="icon-button" type="button" title="关闭" aria-label="关闭" @click="closeUserDialog"><X :size="19" /></button>
          </header>

          <form class="user-form" @submit.prevent="submitUserForm">
            <div class="dialog-fields">
              <div class="field-group">
                <label for="managed-username">用户名</label>
                <div class="input-wrap"><UsersRound :size="18" aria-hidden="true" /><input id="managed-username" v-model.trim="userForm.username" name="managed-username" autocomplete="off" placeholder="例如 linyu" :disabled="userFormMode === 'edit'" required autofocus /></div>
              </div>
              <div class="field-group">
                <label for="managed-display-name">显示名称</label>
                <div class="input-wrap"><Pencil :size="17" aria-hidden="true" /><input id="managed-display-name" v-model.trim="userForm.displayName" name="managed-display-name" autocomplete="off" placeholder="用户显示名称" required /></div>
              </div>
              <div class="field-group">
                <label for="managed-password">{{ userFormMode === 'create' ? '初始密码' : '重置密码' }}<span v-if="userFormMode === 'edit'">留空则不修改</span></label>
                <div class="input-wrap"><ShieldCheck :size="18" aria-hidden="true" /><input id="managed-password" v-model="userForm.password" name="managed-password" :type="showUserPassword ? 'text' : 'password'" autocomplete="new-password" :placeholder="userFormMode === 'create' ? '设置初始密码' : '输入新密码'" :required="userFormMode === 'create'" /><button class="icon-button" type="button" :title="showUserPassword ? '隐藏密码' : '显示密码'" :aria-label="showUserPassword ? '隐藏密码' : '显示密码'" @click="showUserPassword = !showUserPassword"><EyeOff v-if="showUserPassword" :size="18" /><Eye v-else :size="18" /></button></div>
              </div>

              <fieldset class="form-fieldset">
                <legend>角色</legend>
                <div class="segmented-control" :class="{ 'control-disabled': userForm.id === user?.id }">
                  <button type="button" :class="{ active: userForm.role === 'user' }" :disabled="userForm.id === user?.id" @click="userForm.role = 'user'">普通用户</button>
                  <button type="button" :class="{ active: userForm.role === 'admin' }" :disabled="userForm.id === user?.id" @click="userForm.role = 'admin'">管理员</button>
                </div>
              </fieldset>

              <div v-if="userFormMode === 'edit'" class="status-control">
                <div><strong>允许登录</strong><span>{{ userForm.id === user?.id ? '当前账户必须保持启用' : '停用后，该用户的现有会话会失效' }}</span></div>
                <label class="switch"><input v-model="userForm.status" type="checkbox" true-value="enabled" false-value="disabled" :disabled="userForm.id === user?.id" /><span aria-hidden="true"></span></label>
              </div>
            </div>

            <p v-if="userFormError" class="error-message dialog-error" role="alert">{{ userFormError }}</p>
            <footer class="dialog-footer"><button class="dialog-cancel" type="button" @click="closeUserDialog">取消</button><button class="dialog-primary" type="submit" :disabled="userFormSubmitting"><LoaderCircle v-if="userFormSubmitting" class="spin" :size="17" /><Save v-else :size="17" />{{ userFormSubmitting ? '正在保存' : '保存用户' }}</button></footer>
          </form>
        </section>
      </div>
    </Teleport>
  </div>
</template>
