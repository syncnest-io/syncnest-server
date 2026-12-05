import { Code, ConnectError, createClient, type Interceptor } from '@connectrpc/connect'
import { createConnectTransport } from '@connectrpc/connect-web'
import { AdminService, type GetOverviewResponse, type TransferActivity, type User, type UserFolder, type UserSummary } from './gen/web/v1/admin_pb'

const accessTokenKey = 'syncnest_access_token'
const refreshTokenKey = 'syncnest_refresh_token'

const publicTransport = createConnectTransport({
  baseUrl: window.location.origin,
})
const publicClient = createClient(AdminService, publicTransport)

let refreshPromise: Promise<string> | null = null

function clearTokens() {
  localStorage.removeItem(accessTokenKey)
  localStorage.removeItem(refreshTokenKey)
}

async function refreshAccessToken(): Promise<string> {
  if (refreshPromise) return refreshPromise
  refreshPromise = (async () => {
    const refreshToken = localStorage.getItem(refreshTokenKey)
    if (!refreshToken) throw new ConnectError('refresh token is missing', Code.Unauthenticated)
    try {
      const response = await publicClient.refreshToken({ refreshToken })
      if (!response.accessToken || !response.refreshToken) {
        throw new ConnectError('response did not include refreshed tokens', Code.Internal)
      }
      localStorage.setItem(accessTokenKey, response.accessToken)
      localStorage.setItem(refreshTokenKey, response.refreshToken)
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
  const accessToken = localStorage.getItem(accessTokenKey)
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
const authenticatedClient = createClient(AdminService, authenticatedTransport)

function requireUser(currentUser: User | undefined): User {
  if (!currentUser) throw new ConnectError('response did not include a user', Code.Internal)
  return currentUser
}

export const authApi = {
  async login(username: string, password: string): Promise<User> {
    const response = await publicClient.login({ username, password })
    if (!response.accessToken || !response.refreshToken) {
      throw new ConnectError('response did not include tokens', Code.Internal)
    }
    const currentUser = requireUser(response.user)
    localStorage.setItem(accessTokenKey, response.accessToken)
    localStorage.setItem(refreshTokenKey, response.refreshToken)
    return currentUser
  },

  async currentUser(): Promise<User> {
    const response = await authenticatedClient.getCurrentUser({})
    return requireUser(response.user)
  },

  async logout(): Promise<void> {
    const refreshToken = localStorage.getItem(refreshTokenKey) ?? ''
    try {
      await publicClient.logout({ refreshToken })
    } finally {
      clearTokens()
    }
  },
}

export const directoryApi = {
  async listUsers(): Promise<UserSummary[]> {
    const response = await authenticatedClient.listUsers({})
    return response.users
  },

  async listUserFolders(userId: string): Promise<UserFolder[]> {
    const response = await authenticatedClient.listUserFolders({ userId })
    return response.folders
  },
}

export const overviewApi = {
  async get(): Promise<GetOverviewResponse> {
    return authenticatedClient.getOverview({})
  },
}

export const userApi = {
  async createUser(input: {
    username: string
    password: string
    displayName: string
    role: string
  }): Promise<User> {
    const response = await authenticatedClient.createUser(input)
    return requireUser(response.user)
  },

  async updateUser(input: {
    userId: string
    displayName: string
    role: string
    status: string
    password: string
  }): Promise<User> {
    const response = await authenticatedClient.updateUser(input)
    return requireUser(response.user)
  },
}

export const transferApi = {
  async listActivities(limit = 200): Promise<TransferActivity[]> {
    const response = await authenticatedClient.listTransferActivities({ limit })
    return response.activities
  },
}

export { Code, ConnectError }
export type { GetOverviewResponse, TransferActivity, User, UserFolder, UserSummary }
