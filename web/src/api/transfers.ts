import type { TransferActivity } from '../gen/admin/v1/admin_pb'
import { adminClient } from './connect'

export const transfersApi = {
  async list(limit = 200): Promise<TransferActivity[]> {
    const response = await adminClient.listTransferActivities({ limit })
    return response.activities
  },
}
