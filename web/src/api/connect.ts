import { Code, ConnectError, createClient, type Interceptor } from '@connectrpc/connect'
import { createConnectTransport } from '@connectrpc/connect-web'
import { ACCESS_TOKEN_KEY, REFRESH_TOKEN_KEY } from '../constants/auth'
import { AdminService } from '../gen/admin/v1/admin_pb'

const publicTransport = createConnectTransport({ baseUrl: window.location.origin })
export const publicAdminClient = createClient(AdminService, publicTransport)

let refreshPromise: Promise<string> | null = null

export function clearTokens(): void {
  localStorage.removeItem(ACCESS_TOKEN_KEY)
  localStorage.removeItem(REFRESH_TOKEN_KEY)
}

async function refreshAccessToken(): Promise<string> {
  if (refreshPromise) return refreshPromise
  refreshPromise = (async () => {
    const refreshToken = localStorage.getItem(REFRESH_TOKEN_KEY)
    if (!refreshToken) throw new ConnectError('refresh token is missing', Code.Unauthenticated)
    try {
      const response = await publicAdminClient.refreshToken({ refreshToken })
      if (!response.accessToken || !response.refreshToken) {
        throw new ConnectError('response did not include refreshed tokens', Code.Internal)
      }
      localStorage.setItem(ACCESS_TOKEN_KEY, response.accessToken)
      localStorage.setItem(REFRESH_TOKEN_KEY, response.refreshToken)
      return response.accessToken
    } catch (error) {
      clearTokens()
      throw error
    } finally {
      refreshPromise = null
    }
  })()
  return refreshPromise
}

const authInterceptor: Interceptor = (next) => async (request) => {
  const accessToken = localStorage.getItem(ACCESS_TOKEN_KEY)
  if (accessToken) request.header.set('Authorization', `Bearer ${accessToken}`)
  try {
    return await next(request)
  } catch (error) {
    if (!(error instanceof ConnectError) || error.code !== Code.Unauthenticated || request.stream) throw error
    const refreshedAccessToken = await refreshAccessToken()
    request.header.set('Authorization', `Bearer ${refreshedAccessToken}`)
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
  interceptors: [authInterceptor],
})

export const adminClient = createClient(AdminService, authenticatedTransport)
export { Code, ConnectError }
