import { reactive, readonly } from 'vue'

const metrics = reactive({ overviewIssues: 0, users: 0, activeTransfers: 0 })

export function useNavigationStore() {
  return {
    metrics: readonly(metrics),
    setOverviewIssues(value: number) { metrics.overviewIssues = value },
    setUsers(value: number) { metrics.users = value },
    setActiveTransfers(value: number) { metrics.activeTransfers = value },
    reset() {
      metrics.overviewIssues = 0
      metrics.users = 0
      metrics.activeTransfers = 0
    },
  }
}
