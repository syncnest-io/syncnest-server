import { Code, ConnectError } from '@connectrpc/connect'
import { ACCESS_TOKEN_KEY, REFRESH_TOKEN_KEY } from '../constants/auth'
import type { Session, User } from '../gen/admin/v1/admin_pb'
import { adminClient, clearTokens, publicAdminClient } from './connect'

function requireUser(currentUser: User | undefined): User {
  if (!currentUser) throw new ConnectError('response did not include a user', Code.Internal)
  return currentUser
}

export const authApi = {
  async login(username: string, password: string): Promise<User> {
    const response = await publicAdminClient.login({ username, password })
    if (!response.accessToken || !response.refreshToken) {
      throw new ConnectError('response did not include tokens', Code.Internal)
    }
    const currentUser = requireUser(response.user)
    localStorage.setItem(ACCESS_TOKEN_KEY, response.accessToken)
    localStorage.setItem(REFRESH_TOKEN_KEY, response.refreshToken)
    return currentUser
  },

  async currentUser(): Promise<User> {
    const response = await adminClient.getCurrentUser({})
    return requireUser(response.user)
  },

  async changePassword(currentPassword: string, newPassword: string): Promise<User> {
    const response = await adminClient.changePassword({ currentPassword, newPassword })
    if (!response.accessToken || !response.refreshToken) throw new ConnectError('response did not include tokens', Code.Internal)
    localStorage.setItem(ACCESS_TOKEN_KEY, response.accessToken)
    localStorage.setItem(REFRESH_TOKEN_KEY, response.refreshToken)
    return requireUser(response.user)
  },

  async listSessions(): Promise<Session[]> {
    const response = await adminClient.listSessions({})
    return response.sessions
  },

  async revokeSession(sessionId: string): Promise<void> {
    await adminClient.revokeSession({ sessionId })
  },

  async revokeOtherSessions(): Promise<void> {
    const response = await adminClient.revokeOtherSessions({})
    if (!response.accessToken || !response.refreshToken) throw new ConnectError('response did not include tokens', Code.Internal)
    localStorage.setItem(ACCESS_TOKEN_KEY, response.accessToken)
    localStorage.setItem(REFRESH_TOKEN_KEY, response.refreshToken)
  },

  async logout(): Promise<void> {
    const refreshToken = localStorage.getItem(REFRESH_TOKEN_KEY) ?? ''
    try {
      await publicAdminClient.logout({ refreshToken })
    } finally {
      clearTokens()
    }
  },
}
