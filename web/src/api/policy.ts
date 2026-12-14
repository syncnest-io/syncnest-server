import { Code, ConnectError } from '@connectrpc/connect'
import type { UserPolicy } from '../gen/admin/v1/admin_pb'
import type { PolicyInput } from '../utils/policy'
import { adminClient } from './connect'

function requirePolicy(policy: UserPolicy | undefined): UserPolicy {
  if (!policy) throw new ConnectError('response did not include a policy', Code.Internal)
  return policy
}

export const policyApi = {
  async getDefault(): Promise<UserPolicy> {
    const response = await adminClient.getDefaultUserPolicy({})
    return requirePolicy(response.policy)
  },

  async updateDefault(input: PolicyInput): Promise<UserPolicy> {
    const response = await adminClient.updateDefaultUserPolicy({ policy: input })
    return requirePolicy(response.policy)
  },

  async getUser(userId: string): Promise<UserPolicy> {
    const response = await adminClient.getUserPolicy({ userId })
    return requirePolicy(response.policy)
  },

  async updateUser(userId: string, input: PolicyInput): Promise<UserPolicy> {
    const response = await adminClient.updateUserPolicy({ userId, policy: input })
    return requirePolicy(response.policy)
  },
}
