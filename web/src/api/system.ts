import type { GetSystemInfoResponse } from '../gen/admin/v1/admin_pb'
import { adminClient } from './connect'

export interface HealthProbe {
  ok: boolean
  status: number | null
  latencyMs: number | null
  error: string | null
}

export interface ServiceStatusSnapshot {
  info: GetSystemInfoResponse | null
  rpc: HealthProbe
  healthz: HealthProbe
  checkedAt: Date
}

const probeTimeout = 5000

export async function getSystemInfo(): Promise<GetSystemInfoResponse> {
  return adminClient.getSystemInfo({})
}

export async function probeHealthz(): Promise<HealthProbe> {
  const startedAt = performance.now()
  const controller = new AbortController()
  const timeout = window.setTimeout(() => controller.abort(), probeTimeout)
  try {
    const response = await fetch('/healthz', {
      cache: 'no-store',
      headers: { Accept: 'text/plain' },
      signal: controller.signal,
    })
    return {
      ok: response.ok,
      status: response.status,
      latencyMs: Math.round(performance.now() - startedAt),
      error: response.ok ? null : `HTTP ${response.status}`,
    }
  } catch (error) {
    return {
      ok: false,
      status: null,
      latencyMs: Math.round(performance.now() - startedAt),
      error: error instanceof DOMException && error.name === 'AbortError' ? '请求超时' : '无法连接健康检查端点',
    }
  } finally {
    window.clearTimeout(timeout)
  }
}
