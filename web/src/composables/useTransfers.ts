import { computed, onMounted, ref } from 'vue'
import { Code, ConnectError } from '../api/connect'
import { transfersApi } from '../api/transfers'
import type { TransferActivity } from '../gen/admin/v1/admin_pb'
import { useNavigationStore } from '../stores/navigation'
import type { LoadState, TransferStatusFilter } from '../types/ui'
import { isActiveTransfer, isProblemTransfer } from '../utils/transfer'

export function useTransfers() {
  const navigation = useNavigationStore()
  const state = ref<LoadState>('idle')
  const activities = ref<TransferActivity[]>([])
  const query = ref('')
  const status = ref<TransferStatusFilter>('all')
  const errorMessage = ref('')

  const filteredActivities = computed(() => {
    const normalizedQuery = query.value.trim().toLocaleLowerCase()
    return activities.value.filter((item) => {
      const matchesQuery = !normalizedQuery
        || item.fileName.toLocaleLowerCase().includes(normalizedQuery)
        || item.ownerUsername.toLocaleLowerCase().includes(normalizedQuery)
        || item.ownerDisplayName.toLocaleLowerCase().includes(normalizedQuery)
      if (!matchesQuery || status.value === 'all') return matchesQuery
      if (status.value === 'active') return isActiveTransfer(item.status)
      if (status.value === 'problem') return isProblemTransfer(item.status)
      return item.status === 'completed'
    })
  })
  const activeCount = computed(() => activities.value.filter((item) => isActiveTransfer(item.status)).length)
  const completedCount = computed(() => activities.value.filter((item) => item.status === 'completed').length)
  const problemCount = computed(() => activities.value.filter((item) => isProblemTransfer(item.status)).length)

  async function load() {
    state.value = 'loading'
    errorMessage.value = ''
    try {
      activities.value = await transfersApi.list()
      state.value = 'loaded'
      navigation.setActiveTransfers(activeCount.value)
    } catch (error) {
      activities.value = []
      state.value = 'error'
      navigation.setActiveTransfers(0)
      errorMessage.value = error instanceof ConnectError && error.code === Code.PermissionDenied
        ? '当前账户没有查看传输活动的管理员权限'
        : '传输活动加载失败，请稍后重试'
    }
  }

  onMounted(() => void load())
  return { state, activities, query, status, errorMessage, filteredActivities, activeCount, completedCount, problemCount, load }
}
