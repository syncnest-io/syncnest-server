import type { User } from '../gen/admin/v1/admin_pb'

export function userInitials(current?: User | null): string {
  const source = current?.displayName || current?.username || ''
  return Array.from(source.trim()).slice(0, 2).join('').toUpperCase()
}

export function roleLabel(role?: string): string {
  return role === 'admin' ? '管理员' : '普通用户'
}

export function userStatus(current?: User | null): string {
  return current?.status || 'enabled'
}

export function userStatusLabel(status?: string): string {
  return status === 'disabled' ? '已停用' : '已启用'
}
