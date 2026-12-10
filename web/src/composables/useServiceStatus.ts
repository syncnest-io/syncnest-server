import { computed, onMounted, onUnmounted, ref } from 'vue'
import { ConnectError } from '../api/connect'
import { getSystemInfo, probeHealthz, type HealthProbe, type ServiceStatusSnapshot } from '../api/system'
import type { LoadState } from '../types/ui'

const refreshInterval = 15000

const unavailableProbe = (error: string): HealthProbe => ({
  ok: false,
  status: null,
  latencyMs: null,
  error,
})

export function useServiceStatus() {
  const state = ref<LoadState>('idle')
  const snapshot = ref<ServiceStatusSnapshot | null>(null)
  const refreshing = ref(false)
  const errorMessage = ref('')
  let request: Promise<void> | null = null
  let timer: number | undefined

  const healthy = computed(() => snapshot.value?.rpc.ok === true && snapshot.value?.healthz.ok === true)
  const checkedAt = computed(() => snapshot.value?.checkedAt ?? null)

  async function load(background = false) {
    if (request) return request
    request = (async () => {
      const keepCurrentData = background && snapshot.value !== null
      refreshing.value = keepCurrentData
      if (!keepCurrentData) state.value = 'loading'
      errorMessage.value = ''

      const [infoResult, healthz] = await Promise.allSettled([getSystemInfo(), probeHealthz()])
      const rpc = infoResult.status === 'fulfilled'
        ? { ok: true, status: 200, latencyMs: null, error: null }
        : unavailableProbe(infoResult.reason instanceof ConnectError ? '管理服务 RPC 不可用' : '管理服务 RPC 请求失败')
      const info = infoResult.status === 'fulfilled' ? infoResult.value : null
      const health = healthz.status === 'fulfilled' ? healthz.value : unavailableProbe('健康检查失败')

      if (info || health.ok || snapshot.value) {
        snapshot.value = { info, rpc, healthz: health, checkedAt: new Date() }
        state.value = 'loaded'
      } else {
        state.value = 'error'
        errorMessage.value = '服务状态加载失败，请稍后重试'
      }
      refreshing.value = false
      request = null
    })()
    return request
  }

  onMounted(() => {
    void load()
    timer = window.setInterval(() => void load(true), refreshInterval)
  })
  onUnmounted(() => {
    if (timer !== undefined) window.clearInterval(timer)
  })

  return { state, snapshot, refreshing, errorMessage, healthy, checkedAt, load }
}
