export const OVERVIEW_REFRESH_STORAGE_KEY = 'syncnest_overview_refresh_interval'

export const overviewRefreshOptions = [
  { value: 1000, label: '1 秒' },
  { value: 5000, label: '5 秒' },
  { value: 15000, label: '15 秒' },
  { value: 30000, label: '30 秒' },
  { value: 60000, label: '1 分钟' },
] as const

export type OverviewRefreshInterval = typeof overviewRefreshOptions[number]['value']
