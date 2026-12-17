import { Code, ConnectError, createClient, type Interceptor } from '@connectrpc/connect'
import { createConnectTransport } from '@connectrpc/connect-web'
import { AdminService } from '../gen/admin/v1/admin_pb'

const transportOptions = { baseUrl: window.location.origin, fetch: withCredentials }
const publicTransport = createConnectTransport(transportOptions)
export const publicAdminClient = createClient(AdminService, publicTransport)

let refreshPromise: Promise<string> | null = null

function withCredentials(input: RequestInfo | URL, init?: RequestInit): Promise<Response> {
  return globalThis.fetch(input, { ...init, credentials: 'include' })
}

export function clearTokens(): void {
  // Authentication state is held by HttpOnly cookies and cannot be read by JavaScript.
}

async function refreshAccessToken(): Promise<string> {
  if (refreshPromise) return refreshPromise
  refreshPromise = withRefreshLock(async () => {
    try {
      await publicAdminClient.refreshToken({})
      return 'cookie'
    } catch (error) {
      clearTokens()
      throw error
    }
  }).finally(() => {
    refreshPromise = null
  })
  return refreshPromise
}

async function withRefreshLock<T>(refresh: () => Promise<T>): Promise<T> {
  if ('locks' in navigator) {
    return navigator.locks.request('syncnest-admin-token-refresh', { mode: 'exclusive' }, refresh)
  }
  return refresh()
}

const authInterceptor: Interceptor = (next) => async (request) => {
  try {
    return await next(request)
  } catch (error) {
    if (!(error instanceof ConnectError) || error.code !== Code.Unauthenticated || request.stream) throw error
    await refreshAccessToken()
    try {
      return await next(request)
    } catch (retryError) {
      if (retryError instanceof ConnectError && retryError.code === Code.Unauthenticated) clearTokens()
      throw retryError
    }
  }
}

const authenticatedTransport = createConnectTransport({
  baseUrl: window.location.origin,
  fetch: withCredentials,
  interceptors: [authInterceptor],
})

export const adminClient = createClient(AdminService, authenticatedTransport)
export { Code, ConnectError }
