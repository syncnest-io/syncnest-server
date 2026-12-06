<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import type { Timestamp } from '@bufbuild/protobuf/wkt'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import {
  Activity,
  AlertCircle,
  ArrowUpToLine,
  CheckCircle2,
  ChevronDown,
  Cloud,
  Database,
  Eye,
  EyeOff,
  Folder,
  FolderSync,
  File,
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
  Server,
  Settings,
  ShieldCheck,
  Clock3,
  UserCheck,
  UsersRound,
  X,
} from '@lucide/vue'
import {
  Code,
  ConnectError,
  authApi,
  directoryApi,
  overviewApi,
  transferApi,
  userApi,
  type TransferActivity,
  type GetOverviewResponse,
  type User,
  type UserFolder,
  type UserSummary,
} from './api'
import { isWorkspaceView, type WorkspaceView } from './router'

type AuthState = 'checking' | 'anonymous' | 'authenticated'
type LoadState = 'idle' | 'loading' | 'loaded' | 'error'
type UserSort = 'name' | 'folders'
type UserStatusFilter = 'all' | 'enabled' | 'disabled'
type UserFormMode = 'create' | 'edit'
type TransferStatusFilter = 'all' | 'active' | 'completed' | 'problem'
type OverviewRefreshInterval = 1000 | 5000 | 15000 | 30000 | 60000

const overviewRefreshStorageKey = 'syncnest_overview_refresh_interval'
const overviewRefreshOptions: { value: OverviewRefreshInterval; label: string }[] = [
  { value: 1000, label: '1 秒' },
  { value: 5000, label: '5 秒' },
  { value: 15000, label: '15 秒' },
  { value: 30000, label: '30 秒' },
  { value: 60000, label: '1 分钟' },
]

function storedOverviewRefreshInterval(): OverviewRefreshInterval {
  const stored = Number(localStorage.getItem(overviewRefreshStorageKey))
  return overviewRefreshOptions.some((option) => option.value === stored)
    ? stored as OverviewRefreshInterval
    : 5000
}

const authState = ref<AuthState>('checking')
const route = useRoute()
const router = useRouter()
const activeView = computed<WorkspaceView>(() => isWorkspaceView(route.name) ? route.name : 'overview')
const overviewState = ref<LoadState>('idle')
const directoryState = ref<LoadState>('idle')
const folderState = ref<LoadState>('idle')
const transferState = ref<LoadState>('idle')
const user = ref<User | null>(null)
const users = ref<UserSummary[]>([])
const folders = ref<UserFolder[]>([])
const transferActivities = ref<TransferActivity[]>([])
const overview = ref<GetOverviewResponse | null>(null)
const overviewRefreshing = ref(false)
const overviewRefreshFailed = ref(false)
const overviewRefreshInterval = ref<OverviewRefreshInterval>(storedOverviewRefreshInterval())
const selectedUserId = ref('')
const username = ref('')
const password = ref('')
const showPassword = ref(false)
const submitting = ref(false)
const errorMessage = ref('')
const directoryError = ref('')
const transferError = ref('')
const overviewError = ref('')
const searchQuery = ref('')
const transferQuery = ref('')
const transferStatus = ref<TransferStatusFilter>('all')
const roleFilter = ref('all')
const userStatusFilter = ref<UserStatusFilter>('all')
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
let overviewRequest: Promise<void> | null = null

const initials = computed(() => userInitials(user.value))
const selectedSummary = computed(() => users.value.find((item) => item.user?.id === selectedUserId.value))
const selectedUser = computed(() => selectedSummary.value?.user)
const selectedInitials = computed(() => userInitials(selectedUser.value))
const totalFolderCount = computed(() => users.value.reduce((total, item) => total + item.folderCount, 0n))
const enabledUserCount = computed(() => users.value.filter((item) => userStatus(item.user) === 'enabled').length)
const disabledUserCount = computed(() => users.value.filter((item) => userStatus(item.user) === 'disabled').length)
const activeTransferCount = computed(() => transferActivities.value.filter((item) => isActiveTransfer(item.status)).length)
const completedTransferCount = computed(() => transferActivities.value.filter((item) => item.status === 'completed').length)
const problemTransferCount = computed(() => transferActivities.value.filter((item) => isProblemTransfer(item.status)).length)
const overviewIssueCount = computed(() => {
  const content = overview.value?.content
  const uploads = overview.value?.uploads
  return Number((content?.pendingBlobCount ?? 0n)
    + (content?.failedBlobCount ?? 0n)
    + (uploads?.failed24hCount ?? 0n)
    + (uploads?.expired24hCount ?? 0n))
})
const physicalStoragePercent = computed(() => {
  const logical = overview.value?.content?.logicalStorageBytes ?? 0n
  const physical = overview.value?.content?.physicalStorageBytes ?? 0n
  if (logical === 0n) return 0
  return Math.min(100, Math.round(Number(physical * 100n / logical)))
})
const overviewRefreshLabel = computed(() => overviewRefreshOptions.find((option) => option.value === overviewRefreshInterval.value)?.label ?? '5 秒')

const filteredTransferActivities = computed(() => {
  const query = transferQuery.value.trim().toLocaleLowerCase()
  return transferActivities.value.filter((item) => {
    const matchesQuery = !query
      || item.fileName.toLocaleLowerCase().includes(query)
      || item.ownerUsername.toLocaleLowerCase().includes(query)
      || item.ownerDisplayName.toLocaleLowerCase().includes(query)
    if (!matchesQuery || transferStatus.value === 'all') return matchesQuery
    if (transferStatus.value === 'active') return isActiveTransfer(item.status)
    if (transferStatus.value === 'problem') return isProblemTransfer(item.status)
    return item.status === 'completed'
  })
})

const filteredUsers = computed(() => {
  const query = searchQuery.value.trim().toLocaleLowerCase()
  const result = users.value.filter((item) => {
    const current = item.user
    if (!current) return false
    const matchesRole = roleFilter.value === 'all' || current.role === roleFilter.value
    const matchesStatus = userStatusFilter.value === 'all' || userStatus(current) === userStatusFilter.value
    const matchesQuery = !query
      || current.displayName.toLocaleLowerCase().includes(query)
      || current.username.toLocaleLowerCase().includes(query)
    return matchesRole && matchesStatus && matchesQuery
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
  return folders.value
})

watch([roleFilter, userStatusFilter], async () => {
  if (directoryState.value !== 'loaded') return
  if (filteredUsers.value.some((item) => item.user?.id === selectedUserId.value)) return
  const nextUserId = filteredUsers.value[0]?.user?.id || ''
  selectedUserId.value = nextUserId
  await loadFolders(nextUserId)
})

watch(searchQuery, async () => {
  if (directoryState.value !== 'loaded') return
  if (filteredUsers.value.some((item) => item.user?.id === selectedUserId.value)) return
  const nextUserId = filteredUsers.value[0]?.user?.id || ''
  selectedUserId.value = nextUserId
  await loadFolders(nextUserId)
})

watch(overviewRefreshInterval, (interval) => {
  localStorage.setItem(overviewRefreshStorageKey, String(interval))
})

watch([authState, activeView, overviewRefreshInterval], ([auth, view, interval], _, onCleanup) => {
  if (auth !== 'authenticated' || view !== 'overview') return
  const timer = window.setInterval(() => void loadOverview(true), interval)
  onCleanup(() => window.clearInterval(timer))
}, { immediate: true })

watch([authState, activeView], ([auth, view]) => {
  if (auth === 'authenticated') void loadView(view)
}, { immediate: true })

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
    users.value = []
    folders.value = []
    transferActivities.value = []
    overview.value = null
    overviewState.value = 'idle'
    transferState.value = 'idle'
    selectedUserId.value = ''
    username.value = ''
    password.value = ''
    authState.value = 'anonymous'
    void router.replace({ name: 'overview' })
  }
}

async function selectView(view: WorkspaceView) {
  await router.push({ name: view })
}

async function loadView(view: WorkspaceView) {
  if (view === 'overview' && overviewState.value === 'idle') await loadOverview()
  if (view === 'directory' && directoryState.value === 'idle') await loadDirectory()
  if (view === 'transfers' && transferState.value === 'idle') await loadTransferActivities()
}

async function loadOverview(background = false) {
  if (overviewRequest) return overviewRequest
  overviewRequest = (async () => {
    const keepCurrentData = background && overview.value !== null
    overviewRefreshing.value = keepCurrentData
    if (!keepCurrentData) overviewState.value = 'loading'
    overviewError.value = ''
    try {
      overview.value = await overviewApi.get()
      overviewState.value = 'loaded'
      overviewRefreshFailed.value = false
    } catch (error) {
      overviewRefreshFailed.value = keepCurrentData
      if (!keepCurrentData) {
        overview.value = null
        overviewState.value = 'error'
        overviewError.value = error instanceof ConnectError && error.code === Code.PermissionDenied
          ? '当前账户没有查看系统概览的管理员权限'
          : '系统概览加载失败，请稍后重试'
      }
    } finally {
      overviewRefreshing.value = false
      overviewRequest = null
    }
  })()
  return overviewRequest
}

async function loadTransferActivities() {
  transferState.value = 'loading'
  transferError.value = ''
  try {
    transferActivities.value = await transferApi.listActivities()
    transferState.value = 'loaded'
  } catch (error) {
    transferActivities.value = []
    transferState.value = 'error'
    transferError.value = error instanceof ConnectError && error.code === Code.PermissionDenied
      ? '当前账户没有查看传输活动的管理员权限'
      : '传输活动加载失败，请稍后重试'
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

function userStatusLabel(status?: string): string {
  return status === 'disabled' ? '已停用' : '已启用'
}

function isActiveTransfer(status: string): boolean {
  return status === 'initiated' || status === 'uploading' || status === 'completing'
}

function isProblemTransfer(status: string): boolean {
  return status === 'failed' || status === 'expired' || status === 'aborted'
}

function transferStatusLabel(status: string): string {
  const labels: Record<string, string> = {
    initiated: '等待上传',
    uploading: '上传中',
    completing: '正在提交',
    completed: '已完成',
    aborted: '已取消',
    expired: '已过期',
    failed: '失败',
  }
  return labels[status] || status || '未知'
}

function transferProgress(item: TransferActivity): number {
  if (item.status === 'completed') return 100
  if (item.expectedBytes === 0n) return 0
  return Math.min(100, Number(item.transferredBytes * 100n / item.expectedBytes))
}

function transferOwner(item: TransferActivity): string {
  return item.ownerDisplayName || item.ownerUsername || `用户 ${item.ownerId}`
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

function formatCount(value?: bigint | number): string {
  return new Intl.NumberFormat('zh-CN').format(value ?? 0)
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

function formatDateTime(value?: Timestamp): string {
  const date = timestampDate(value)
  if (!date) return '—'
  return new Intl.DateTimeFormat('zh-CN', {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  }).format(date)
}

function formatUptime(value?: Timestamp): string {
  const startedAt = timestampDate(value)
  if (!startedAt) return '暂无启动信息'
  const totalMinutes = Math.max(0, Math.floor((Date.now() - startedAt.getTime()) / 60_000))
  const days = Math.floor(totalMinutes / 1440)
  const hours = Math.floor((totalMinutes % 1440) / 60)
  const minutes = totalMinutes % 60
  if (days > 0) return `${days} 天 ${hours} 小时`
  if (hours > 0) return `${hours} 小时 ${minutes} 分钟`
  return `${minutes} 分钟`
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
        <RouterLink class="nav-item" :class="{ 'nav-item-active': activeView === 'overview' }" :to="{ name: 'overview' }" :aria-current="activeView === 'overview' ? 'page' : undefined"><LayoutDashboard :size="18" />概览<span v-if="overviewIssueCount" class="nav-count nav-count-alert">{{ overviewIssueCount }}</span></RouterLink>
        <RouterLink class="nav-item" :class="{ 'nav-item-active': activeView === 'directory' }" :to="{ name: 'directory' }" :aria-current="activeView === 'directory' ? 'page' : undefined"><UsersRound :size="18" />用户管理<span v-if="users.length" class="nav-count">{{ users.length }}</span></RouterLink>
        <RouterLink class="nav-item" :class="{ 'nav-item-active': activeView === 'transfers' }" :to="{ name: 'transfers' }" :aria-current="activeView === 'transfers' ? 'page' : undefined"><Activity :size="18" />传输活动<span v-if="activeTransferCount" class="nav-count">{{ activeTransferCount }}</span></RouterLink>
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

    <main v-if="activeView === 'overview'" id="overview" class="workspace overview-workspace">
      <header class="topbar overview-topbar">
        <div><span class="eyebrow">系统快照</span><h1>概览</h1><p>账户、内容存储与上传服务的实时运行状态</p></div>
        <div class="auto-refresh-control">
          <span class="auto-refresh-status" :class="{ 'auto-refresh-status-error': overviewRefreshFailed }">
            <i></i>{{ overviewRefreshing ? '正在更新' : overviewRefreshFailed ? '自动更新失败' : '自动刷新已开启' }}
          </span>
          <label class="overview-refresh-select" title="设置自动刷新频率">
            <RefreshCw :class="{ spin: overviewRefreshing }" :size="15" aria-hidden="true" />
            <select v-model.number="overviewRefreshInterval" aria-label="自动刷新频率">
              <option v-for="option in overviewRefreshOptions" :key="option.value" :value="option.value">每 {{ option.label }}</option>
            </select>
            <ChevronDown :size="14" aria-hidden="true" />
          </label>
        </div>
      </header>

      <section v-if="overviewState === 'loading'" class="directory-message" aria-live="polite"><LoaderCircle class="spin" :size="22" /><div><strong>正在加载系统概览</strong><span>正在聚合账户、存储和上传状态</span></div></section>
      <section v-else-if="overviewState === 'error'" class="directory-message directory-message-error" role="alert"><AlertCircle :size="22" /><div><strong>{{ overviewError }}</strong><span>请检查服务状态或管理员权限</span></div><button class="secondary-button" type="button" @click="loadOverview()"><RefreshCw :size="16" />重试</button></section>

      <template v-else-if="overview">
        <section class="overview-hero-metrics" aria-label="核心指标">
          <article><span class="metric-icon metric-icon-green"><UsersRound :size="19" /></span><div><small>用户总数</small><strong>{{ formatCount(overview.users?.totalCount) }}</strong><span>{{ formatCount(overview.users?.enabledCount) }} 个已启用</span></div></article>
          <article><span class="metric-icon metric-icon-blue"><File :size="19" /></span><div><small>文件总数</small><strong>{{ formatCount(overview.content?.fileCount) }}</strong><span>{{ formatCount(overview.content?.folderCount) }} 个同步文件夹</span></div></article>
          <article><span class="metric-icon metric-icon-amber"><HardDrive :size="19" /></span><div><small>逻辑存储</small><strong>{{ formatBytes(overview.content?.logicalStorageBytes) }}</strong><span>{{ formatCount(overview.content?.blobCount) }} 个就绪 Blob</span></div></article>
          <article :class="{ 'overview-metric-warning': overviewIssueCount > 0 }"><span class="metric-icon" :class="overviewIssueCount > 0 ? 'metric-icon-red' : 'metric-icon-green'"><AlertCircle v-if="overviewIssueCount > 0" :size="19" /><CheckCircle2 v-else :size="19" /></span><div><small>需要关注</small><strong>{{ formatCount(overviewIssueCount) }}</strong><span>{{ overviewIssueCount ? '存在待检查项目' : '当前未发现异常' }}</span></div></article>
        </section>

        <div class="overview-grid">
          <section class="overview-panel storage-panel" aria-labelledby="storage-overview-title">
            <header class="overview-panel-heading"><div><span class="panel-kicker">存储</span><h2 id="storage-overview-title">空间与去重</h2></div><Database :size="19" /></header>
            <div class="storage-comparison">
              <div class="storage-value"><span>逻辑文件用量</span><strong>{{ formatBytes(overview.content?.logicalStorageBytes) }}</strong></div>
              <div class="storage-value"><span>实际 Blob 占用</span><strong>{{ formatBytes(overview.content?.physicalStorageBytes) }}</strong></div>
              <div class="storage-track" aria-hidden="true"><i :style="{ width: `${physicalStoragePercent}%` }"></i></div>
              <p>实际占逻辑用量的 {{ physicalStoragePercent }}%，已通过内容复用节省 <strong>{{ formatBytes(overview.content?.deduplicatedBytes) }}</strong></p>
            </div>
            <dl class="storage-states"><div><dt>就绪 Blob</dt><dd>{{ formatCount(overview.content?.blobCount) }}</dd></div><div><dt>等待处理</dt><dd>{{ formatCount(overview.content?.pendingBlobCount) }}</dd></div><div><dt>删除中</dt><dd>{{ formatCount(overview.content?.deletingBlobCount) }}</dd></div></dl>
          </section>

          <section class="overview-panel upload-panel" aria-labelledby="upload-overview-title">
            <header class="overview-panel-heading"><div><span class="panel-kicker">最近 24 小时</span><h2 id="upload-overview-title">上传运行情况</h2></div><Activity :size="19" /></header>
            <div class="upload-primary"><span class="metric-icon metric-icon-blue"><Clock3 :size="18" /></span><div><strong>{{ formatCount(overview.uploads?.activeCount) }}</strong><span>当前进行中的上传</span></div></div>
            <dl class="upload-outcomes"><div><dt><i class="outcome-dot outcome-good"></i>已完成</dt><dd>{{ formatCount(overview.uploads?.completed24hCount) }}</dd></div><div><dt><i class="outcome-dot outcome-bad"></i>失败</dt><dd>{{ formatCount(overview.uploads?.failed24hCount) }}</dd></div><div><dt><i class="outcome-dot outcome-muted"></i>已过期</dt><dd>{{ formatCount(overview.uploads?.expired24hCount) }}</dd></div><div><dt><i class="outcome-dot outcome-muted"></i>已取消</dt><dd>{{ formatCount(overview.uploads?.aborted24hCount) }}</dd></div></dl>
            <button class="overview-link-button" type="button" @click="selectView('transfers')">查看传输活动<ArrowUpToLine :size="15" /></button>
          </section>

          <section class="overview-panel attention-panel" aria-labelledby="attention-title">
            <header class="overview-panel-heading"><div><span class="panel-kicker">待处理</span><h2 id="attention-title">异常提醒</h2></div><AlertCircle :size="19" /></header>
            <div v-if="overviewIssueCount === 0" class="overview-empty-state"><CheckCircle2 :size="24" /><strong>运行正常</strong><span>当前没有失败 Blob 或上传异常</span></div>
            <div v-else class="attention-list">
              <div v-if="overview.content?.failedBlobCount" class="attention-row"><span class="attention-icon"><Database :size="16" /></span><span><strong>{{ formatCount(overview.content.failedBlobCount) }} 个 Blob 处理失败</strong><small>需要检查对象存储和校验日志</small></span><AlertCircle :size="16" /></div>
              <div v-if="overview.content?.pendingBlobCount" class="attention-row"><span class="attention-icon attention-icon-warn"><Clock3 :size="16" /></span><span><strong>{{ formatCount(overview.content.pendingBlobCount) }} 个 Blob 等待就绪</strong><small>持续积压时应检查上传完成流程</small></span><Clock3 :size="16" /></div>
              <button v-if="overview.uploads?.failed24hCount" type="button" @click="selectView('transfers')"><span class="attention-icon"><ArrowUpToLine :size="16" /></span><span><strong>{{ formatCount(overview.uploads.failed24hCount) }} 个上传在 24 小时内失败</strong><small>打开传输活动查看具体文件和用户</small></span><Activity :size="16" /></button>
              <button v-if="overview.uploads?.expired24hCount" type="button" @click="selectView('transfers')"><span class="attention-icon attention-icon-warn"><Clock3 :size="16" /></span><span><strong>{{ formatCount(overview.uploads.expired24hCount) }} 个上传已过期</strong><small>可能由客户端中断或网络问题导致</small></span><Activity :size="16" /></button>
            </div>
          </section>

          <section class="overview-panel system-panel" aria-labelledby="system-title">
            <header class="overview-panel-heading"><div><span class="panel-kicker">服务</span><h2 id="system-title">运行状态</h2></div><Server :size="19" /></header>
            <div class="system-health"><span class="health-indicator"></span><div><strong>管理服务可用</strong><span>{{ overview.system?.serviceName || 'syncnest-admin' }}</span></div></div>
            <dl class="system-facts"><div><dt>版本</dt><dd>{{ overview.system?.version || 'development' }}</dd></div><div><dt>已运行</dt><dd>{{ formatUptime(overview.system?.startedAt) }}</dd></div><div><dt>启动时间</dt><dd>{{ formatDateTime(overview.system?.startedAt) }}</dd></div><div><dt>管理员</dt><dd><UserCheck :size="14" />{{ formatCount(overview.users?.adminCount) }}</dd></div></dl>
          </section>
        </div>
        <p class="overview-generated"><span :class="{ 'refresh-live': !overviewRefreshFailed }"></span>统计生成于 {{ formatDateTime(overview.generatedAt) }} · 每 {{ overviewRefreshLabel }}自动更新</p>
      </template>
    </main>

    <main v-else-if="activeView === 'directory'" id="directory" class="workspace">
      <header class="topbar">
        <div><span class="eyebrow">账户与权限</span><h1>用户管理</h1><p>创建账户、修改用户资料和控制登录状态</p></div>
        <div class="topbar-actions">
          <label class="global-search"><Search :size="17" /><input v-model="searchQuery" type="search" placeholder="搜索用户名或显示名称" aria-label="搜索用户" /></label>
          <label class="role-filter"><select v-model="roleFilter" aria-label="按角色筛选"><option value="all">全部角色</option><option value="admin">管理员</option><option value="user">普通用户</option></select><ChevronDown :size="15" aria-hidden="true" /></label>
          <label class="role-filter"><select v-model="userStatusFilter" aria-label="按账户状态筛选"><option value="all">全部状态</option><option value="enabled">已启用</option><option value="disabled">已停用</option></select><ChevronDown :size="15" aria-hidden="true" /></label>
          <button class="topbar-primary" type="button" @click="openCreateUser"><Plus :size="17" />新建用户</button>
        </div>
      </header>

      <div v-if="directoryState === 'loaded'" class="overview-strip">
        <div class="overview-copy"><span class="live-dot"></span><strong>{{ users.length }} 个账户</strong><span>{{ enabledUserCount }} 个已启用</span><span>{{ disabledUserCount }} 个已停用</span></div>
        <span>共管理 {{ formatCount(totalFolderCount) }} 个文件夹</span>
      </div>

      <section v-if="directoryState === 'loading'" class="directory-message" aria-live="polite"><LoaderCircle class="spin" :size="22" /><div><strong>正在加载用户列表</strong><span>正在汇总账户状态和内容使用情况</span></div></section>
      <section v-else-if="directoryState === 'error'" class="directory-message directory-message-error" role="alert"><AlertCircle :size="22" /><div><strong>{{ directoryError }}</strong><span>请检查服务状态或使用管理员账户登录</span></div><button class="secondary-button" type="button" @click="loadDirectory"><RefreshCw :size="16" />重试</button></section>

      <section v-else class="master-detail" aria-label="用户管理详情">
        <aside class="user-panel">
          <header class="panel-heading">
            <div><h2>用户</h2><span>{{ users.length }} 个账户</span></div>
            <label class="compact-select"><select v-model="userSort" aria-label="用户排序"><option value="name">按名称</option><option value="folders">按文件夹数</option></select><ChevronDown :size="14" aria-hidden="true" /></label>
          </header>
          <div v-if="filteredUsers.length" class="user-list">
            <button v-for="item in filteredUsers" :key="item.user?.id" class="user-row" :class="{ 'user-row-selected': item.user?.id === selectedUserId, 'user-row-disabled': userStatus(item.user) === 'disabled' }" type="button" @click="selectUser(item.user?.id || '')">
              <span class="avatar">{{ userInitials(item.user) }}</span>
              <span class="user-copy"><strong>{{ item.user?.displayName || item.user?.username }}</strong><small>@{{ item.user?.username }}</small></span>
              <span class="user-meta"><span>{{ formatCount(item.folderCount) }} 个文件夹</span><small>{{ roleLabel(item.user?.role) }} · {{ userStatusLabel(userStatus(item.user)) }}</small></span>
            </button>
          </div>
          <div v-else class="panel-empty">没有匹配的用户</div>
          <footer class="user-panel-footer"><span>显示 {{ filteredUsers.length }} / {{ users.length }}</span><span>{{ userStatusFilter === 'all' ? '全部状态' : userStatusLabel(userStatusFilter) }}</span></footer>
        </aside>

        <div v-if="selectedSummary" class="detail-panel">
          <section class="profile-band" aria-labelledby="selected-user">
            <div class="profile-identity"><span class="avatar avatar-large">{{ selectedInitials }}</span><div><div class="name-line"><h2 id="selected-user">{{ selectedUser?.displayName || selectedUser?.username }}</h2><span class="role-badge"><ShieldCheck :size="14" />{{ roleLabel(selectedUser?.role) }}</span></div><p>@{{ selectedUser?.username }} · ID {{ selectedUser?.id }}</p></div></div>
            <button class="profile-edit-button" type="button" title="编辑用户资料和账户状态" @click="openEditUser"><Pencil :size="16" />编辑用户</button>
            <dl class="profile-facts"><div><dt>账户状态</dt><dd :class="userStatus(selectedUser) === 'disabled' ? 'status-muted' : 'status-good'"><span></span>{{ userStatusLabel(userStatus(selectedUser)) }}</dd></div><div><dt>创建时间</dt><dd>{{ formatDate(selectedSummary.createdAt) }}</dd></div><div><dt>内容更新</dt><dd>{{ formatRelative(selectedSummary.lastContentUpdatedAt) }}</dd></div></dl>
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
            <div v-else-if="!filteredFolders.length" class="folder-message"><Folder :size="21" />该用户尚未添加文件夹</div>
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

    <main v-else id="transfers" class="workspace transfer-workspace">
      <header class="topbar transfer-topbar">
        <div><span class="eyebrow">运行记录</span><h1>传输活动</h1><p>查看桌面客户端最近的文件上传进度与结果</p></div>
        <div class="topbar-actions">
          <label class="global-search"><Search :size="17" /><input v-model="transferQuery" type="search" placeholder="搜索文件或用户" aria-label="搜索传输活动" /></label>
          <label class="role-filter"><select v-model="transferStatus" aria-label="按传输状态筛选"><option value="all">全部状态</option><option value="active">进行中</option><option value="completed">已完成</option><option value="problem">异常</option></select><ChevronDown :size="15" aria-hidden="true" /></label>
          <button class="secondary-button transfer-refresh" type="button" :disabled="transferState === 'loading'" @click="loadTransferActivities"><LoaderCircle v-if="transferState === 'loading'" class="spin" :size="16" /><RefreshCw v-else :size="16" />刷新</button>
        </div>
      </header>

      <div class="overview-strip transfer-notice">
        <div class="overview-copy"><span class="live-dot"></span><strong>上传活动</strong><span>显示最近 {{ transferActivities.length }} 条记录</span></div>
        <span>下载审计尚未启用</span>
      </div>

      <section class="transfer-metrics" aria-label="传输活动概况">
        <div><span class="metric-icon metric-icon-blue"><Activity :size="18" /></span><span><strong>{{ formatCount(transferActivities.length) }}</strong><small>最近记录</small></span></div>
        <div><span class="metric-icon metric-icon-amber"><Clock3 :size="18" /></span><span><strong>{{ formatCount(activeTransferCount) }}</strong><small>进行中</small></span></div>
        <div><span class="metric-icon metric-icon-green"><CheckCircle2 :size="18" /></span><span><strong>{{ formatCount(completedTransferCount) }}</strong><small>已完成</small></span></div>
        <div><span class="metric-icon metric-icon-red"><AlertCircle :size="18" /></span><span><strong>{{ formatCount(problemTransferCount) }}</strong><small>异常或取消</small></span></div>
      </section>

      <section v-if="transferState === 'loading'" class="directory-message" aria-live="polite"><LoaderCircle class="spin" :size="22" /><div><strong>正在加载传输活动</strong><span>正在读取最近的上传会话</span></div></section>
      <section v-else-if="transferState === 'error'" class="directory-message directory-message-error" role="alert"><AlertCircle :size="22" /><div><strong>{{ transferError }}</strong><span>请检查服务状态或管理员权限</span></div><button class="secondary-button" type="button" @click="loadTransferActivities"><RefreshCw :size="16" />重试</button></section>
      <section v-else class="transfer-section" aria-labelledby="transfer-list-title">
        <header class="transfer-section-heading"><div><h2 id="transfer-list-title">最近活动</h2><p>按创建时间从新到旧排列</p></div><span>{{ filteredTransferActivities.length }} 条</span></header>
        <div v-if="!filteredTransferActivities.length" class="transfer-empty"><ArrowUpToLine :size="25" /><strong>{{ transferActivities.length ? '没有匹配的活动' : '暂无上传活动' }}</strong><span>{{ transferActivities.length ? '尝试调整搜索词或状态筛选' : '桌面客户端开始上传后，任务会显示在这里' }}</span></div>
        <div v-else class="transfer-table" role="table" aria-label="传输活动列表">
          <div class="transfer-table-head" role="row"><span role="columnheader">文件</span><span role="columnheader">用户</span><span role="columnheader">进度</span><span role="columnheader">大小</span><span role="columnheader">创建时间</span><span role="columnheader">状态</span></div>
          <div v-for="item in filteredTransferActivities" :key="item.id" class="transfer-row" role="row">
            <div class="transfer-file" role="cell"><span class="transfer-file-icon"><ArrowUpToLine :size="18" /></span><span><strong>{{ item.fileName || '未命名文件' }}</strong><small>上传 ID {{ item.id }} · 文件夹 {{ item.folderId }}</small></span></div>
            <div class="transfer-owner" role="cell"><strong>{{ transferOwner(item) }}</strong><small>@{{ item.ownerUsername || item.ownerId }}</small></div>
            <div class="transfer-progress" role="cell"><div><i :style="{ width: `${transferProgress(item)}%` }"></i></div><span>{{ transferProgress(item) }}%</span></div>
            <span class="tabular transfer-size" role="cell">{{ formatBytes(item.transferredBytes) }} / {{ formatBytes(item.expectedBytes) }}</span>
            <span class="transfer-time" role="cell" :title="formatDateTime(item.createdAt)">{{ formatRelative(item.createdAt) }}</span>
            <span role="cell"><span class="transfer-status" :class="`transfer-status-${item.status}`"><i></i>{{ transferStatusLabel(item.status) }}</span></span>
          </div>
        </div>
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
