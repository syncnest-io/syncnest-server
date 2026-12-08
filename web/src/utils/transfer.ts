import type { TransferActivity } from '../gen/admin/v1/admin_pb'

export function isActiveTransfer(status: string): boolean {
  return status === 'initiated' || status === 'uploading' || status === 'completing'
}

export function isProblemTransfer(status: string): boolean {
  return status === 'failed' || status === 'expired' || status === 'aborted'
}

export function transferStatusLabel(status: string): string {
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

export function transferProgress(item: TransferActivity): number {
  if (item.status === 'completed') return 100
  if (item.expectedBytes === 0n) return 0
  return Math.min(100, Number(item.transferredBytes * 100n / item.expectedBytes))
}

export function transferOwner(item: TransferActivity): string {
  return item.ownerDisplayName || item.ownerUsername || `用户 ${item.ownerId}`
}
