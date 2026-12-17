import { Code, ConnectError } from '@connectrpc/connect'
import type { Session, User } from '../gen/admin/v1/admin_pb'
import { adminClient, clearTokens, publicAdminClient } from './connect'

function requireUser(currentUser: User | undefined): User {
  if (!currentUser) throw new ConnectError('response did not include a user', Code.Internal)
  return currentUser
}

export const authApi = {
  async login(username: string, password: string): Promise<User> {
    const response = await publicAdminClient.login({ username, password })
    const currentUser = requireUser(response.user)
    return currentUser
  },

  async currentUser(): Promise<User> {
    const response = await adminClient.getCurrentUser({})
    return requireUser(response.user)
  },

  async changePassword(currentPassword: string, newPassword: string): Promise<User> {
    const response = await adminClient.changePassword({ currentPassword, newPassword })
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
  },

  async logout(): Promise<void> {
    try {
      await publicAdminClient.logout({})
    } finally {
      clearTokens()
    }
  },
}
