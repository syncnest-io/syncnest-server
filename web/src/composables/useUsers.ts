import { computed, onMounted, ref, watch } from 'vue'
import { Code, ConnectError } from '../api/connect'
import { usersApi } from '../api/users'
import type { UserFolder, UserSummary } from '../gen/admin/v1/admin_pb'
import { useNavigationStore } from '../stores/navigation'
import type { LoadState, UserSort, UserStatusFilter } from '../types/ui'
import { userStatus } from '../utils/user'

export function useUsers() {
  const navigation = useNavigationStore()
  const state = ref<LoadState>('idle')
  const folderState = ref<LoadState>('idle')
  const users = ref<UserSummary[]>([])
  const folders = ref<UserFolder[]>([])
  const selectedUserId = ref('')
  const searchQuery = ref('')
  const roleFilter = ref('all')
  const statusFilter = ref<UserStatusFilter>('all')
  const sort = ref<UserSort>('name')
  const errorMessage = ref('')
  let folderRequest = 0

  const filteredUsers = computed(() => {
    const query = searchQuery.value.trim().toLocaleLowerCase()
    return users.value.filter((item) => {
      const current = item.user
      if (!current) return false
      const matchesRole = roleFilter.value === 'all' || current.role === roleFilter.value
      const matchesStatus = statusFilter.value === 'all' || userStatus(current) === statusFilter.value
      const matchesQuery = !query || current.displayName.toLocaleLowerCase().includes(query) || current.username.toLocaleLowerCase().includes(query)
      return matchesRole && matchesStatus && matchesQuery
    }).sort((left, right) => {
      if (sort.value === 'folders') {
        const difference = Number(right.folderCount - left.folderCount)
        if (difference !== 0) return difference
      }
      const leftName = left.user?.displayName || left.user?.username || ''
      const rightName = right.user?.displayName || right.user?.username || ''
      return leftName.localeCompare(rightName, 'zh-CN')
    })
  })
  const selectedSummary = computed(() => users.value.find((item) => item.user?.id === selectedUserId.value))
  const totalFolderCount = computed(() => users.value.reduce((total, item) => total + item.folderCount, 0n))
  const enabledUserCount = computed(() => users.value.filter((item) => userStatus(item.user) === 'enabled').length)
  const disabledUserCount = computed(() => users.value.filter((item) => userStatus(item.user) === 'disabled').length)

  async function loadFolders(userId: string) {
    const request = ++folderRequest
    folders.value = []
    if (!userId) {
      folderState.value = 'loaded'
      return
    }
    folderState.value = 'loading'
    try {
      const result = await usersApi.listFolders(userId)
      if (request !== folderRequest) return
      folders.value = result
      folderState.value = 'loaded'
    } catch {
      if (request !== folderRequest) return
      folderState.value = 'error'
    }
  }

  async function selectUser(userId: string) {
    if (selectedUserId.value === userId && folderState.value === 'loaded') return
    selectedUserId.value = userId
    await loadFolders(userId)
  }

  async function load(preferredUserId = selectedUserId.value) {
    state.value = 'loading'
    errorMessage.value = ''
    try {
      users.value = await usersApi.list()
      navigation.setUsers(users.value.length)
      state.value = 'loaded'
      const preferredExists = users.value.some((item) => item.user?.id === preferredUserId)
      selectedUserId.value = preferredExists ? preferredUserId : filteredUsers.value[0]?.user?.id || ''
      await loadFolders(selectedUserId.value)
    } catch (error) {
      users.value = []
      folders.value = []
      selectedUserId.value = ''
      navigation.setUsers(0)
      state.value = 'error'
      errorMessage.value = error instanceof ConnectError && error.code === Code.PermissionDenied
        ? '当前账户没有查看用户目录的管理员权限'
        : '用户与文件夹数据加载失败，请稍后重试'
    }
  }

  watch([roleFilter, statusFilter, searchQuery], async () => {
    if (state.value !== 'loaded' || filteredUsers.value.some((item) => item.user?.id === selectedUserId.value)) return
    selectedUserId.value = filteredUsers.value[0]?.user?.id || ''
    await loadFolders(selectedUserId.value)
  })
  onMounted(() => void load())

  return {
    state, folderState, users, folders, selectedUserId, searchQuery, roleFilter, statusFilter, sort, errorMessage,
    filteredUsers, selectedSummary, totalFolderCount, enabledUserCount, disabledUserCount,
    load, loadFolders, selectUser,
  }
}
