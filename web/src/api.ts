import { Code, ConnectError, createClient } from '@connectrpc/connect'
import { createConnectTransport } from '@connectrpc/connect-web'
import { AdminService, type User } from './gen/v1/admin_pb'

const transport = createConnectTransport({
  baseUrl: window.location.origin,
  fetch: (input, init) => fetch(input, { ...init, credentials: 'include' }),
})

const client = createClient(AdminService, transport)

function requireUser(currentUser: User | undefined): User {
  if (!currentUser) throw new ConnectError('response did not include a user', Code.Internal)
  return currentUser
}

export const authApi = {
  async login(username: string, password: string): Promise<User> {
    const response = await client.login({ username, password })
    return requireUser(response.user)
  },

  async currentUser(): Promise<User> {
    const response = await client.getCurrentUser({})
    return requireUser(response.user)
  },

  async logout(): Promise<void> {
    await client.logout({})
  },
}

export { Code, ConnectError }
export type { User }
