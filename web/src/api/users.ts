import { Code, ConnectError } from '@connectrpc/connect'
import type { User, UserFolder, UserSummary } from '../gen/admin/v1/admin_pb'
import { adminClient } from './connect'

function requireUser(currentUser: User | undefined): User {
  if (!currentUser) throw new ConnectError('response did not include a user', Code.Internal)
  return currentUser
}

export const usersApi = {
  async list(): Promise<UserSummary[]> {
    const response = await adminClient.listUsers({})
    return response.users
  },

  async listFolders(userId: string): Promise<UserFolder[]> {
    const response = await adminClient.listUserFolders({ userId })
    return response.folders
  },

  async create(input: { username: string; password: string; displayName: string; role: string }): Promise<User> {
    const response = await adminClient.createUser(input)
    return requireUser(response.user)
  },

  async update(input: { userId: string; displayName: string; role: string; status: string; password: string }): Promise<User> {
    const response = await adminClient.updateUser(input)
    return requireUser(response.user)
  },
}
