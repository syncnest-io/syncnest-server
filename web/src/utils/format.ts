import type { Timestamp } from '@bufbuild/protobuf/wkt'

export function formatBytes(value?: bigint): string {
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

export function formatCount(value?: bigint | number): string {
  return new Intl.NumberFormat('zh-CN').format(value ?? 0)
}

export function timestampDate(value?: Timestamp): Date | null {
  if (!value) return null
  return new Date(Number(value.seconds) * 1000 + Math.floor(value.nanos / 1_000_000))
}

export function formatDate(value?: Timestamp): string {
  const date = timestampDate(value)
  if (!date) return '暂无记录'
  return new Intl.DateTimeFormat('zh-CN', { year: 'numeric', month: 'short', day: 'numeric' }).format(date)
}

export function formatRelative(value?: Timestamp): string {
  const date = timestampDate(value)
  if (!date) return '暂无内容'
  const difference = Date.now() - date.getTime()
  if (difference >= 0 && difference < 60_000) return '刚刚'
  if (difference >= 0 && difference < 3_600_000) return `${Math.floor(difference / 60_000)} 分钟前`
  if (difference >= 0 && difference < 86_400_000) return `${Math.floor(difference / 3_600_000)} 小时前`
  if (difference >= 0 && difference < 604_800_000) return `${Math.floor(difference / 86_400_000)} 天前`
  return formatDate(value)
}

export function formatDateTime(value?: Timestamp): string {
  const date = timestampDate(value)
  if (!date) return '—'
  return new Intl.DateTimeFormat('zh-CN', {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  }).format(date)
}

export function formatUptime(value?: Timestamp): string {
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
