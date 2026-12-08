import { computed, onMounted, ref, watch } from 'vue'
import { Code, ConnectError } from '../api/connect'
import { overviewApi } from '../api/overview'
import { OVERVIEW_REFRESH_STORAGE_KEY, overviewRefreshOptions, type OverviewRefreshInterval } from '../constants/overview'
import type { GetOverviewResponse } from '../gen/admin/v1/admin_pb'
import { useNavigationStore } from '../stores/navigation'
import type { LoadState } from '../types/ui'

function storedRefreshInterval(): OverviewRefreshInterval {
  const stored = Number(localStorage.getItem(OVERVIEW_REFRESH_STORAGE_KEY))
  return overviewRefreshOptions.some((option) => option.value === stored)
    ? stored as OverviewRefreshInterval
    : 5000
}

export function useOverview() {
  const navigation = useNavigationStore()
  const state = ref<LoadState>('idle')
  const overview = ref<GetOverviewResponse | null>(null)
  const refreshing = ref(false)
  const refreshFailed = ref(false)
  const refreshInterval = ref<OverviewRefreshInterval>(storedRefreshInterval())
  const errorMessage = ref('')
  let request: Promise<void> | null = null

  const issueCount = computed(() => Number(
    (overview.value?.content?.pendingBlobCount ?? 0n)
    + (overview.value?.content?.failedBlobCount ?? 0n)
    + (overview.value?.uploads?.failed24hCount ?? 0n)
    + (overview.value?.uploads?.expired24hCount ?? 0n),
  ))
  const physicalStoragePercent = computed(() => {
    const logical = overview.value?.content?.logicalStorageBytes ?? 0n
    const physical = overview.value?.content?.physicalStorageBytes ?? 0n
    if (logical === 0n) return 0
    return Math.min(100, Math.round(Number(physical * 100n / logical)))
  })
  const refreshLabel = computed(() => overviewRefreshOptions.find((option) => option.value === refreshInterval.value)?.label ?? '5 秒')

  async function load(background = false) {
    if (request) return request
    request = (async () => {
      const keepCurrentData = background && overview.value !== null
      refreshing.value = keepCurrentData
      if (!keepCurrentData) state.value = 'loading'
      errorMessage.value = ''
      try {
        overview.value = await overviewApi.get()
        state.value = 'loaded'
        refreshFailed.value = false
        navigation.setOverviewIssues(issueCount.value)
      } catch (error) {
        refreshFailed.value = keepCurrentData
        if (!keepCurrentData) {
          overview.value = null
          state.value = 'error'
          errorMessage.value = error instanceof ConnectError && error.code === Code.PermissionDenied
            ? '当前账户没有查看系统概览的管理员权限'
            : '系统概览加载失败，请稍后重试'
        }
      } finally {
        refreshing.value = false
        request = null
      }
    })()
    return request
  }

  watch(refreshInterval, (interval) => localStorage.setItem(OVERVIEW_REFRESH_STORAGE_KEY, String(interval)))
  watch(refreshInterval, (interval, _, onCleanup) => {
    const timer = window.setInterval(() => void load(true), interval)
    onCleanup(() => window.clearInterval(timer))
  }, { immediate: true })
  onMounted(() => void load())

  return { state, overview, refreshing, refreshFailed, refreshInterval, errorMessage, issueCount, physicalStoragePercent, refreshLabel, load }
}
