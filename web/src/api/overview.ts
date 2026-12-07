import type { GetOverviewResponse } from '../gen/web/v1/admin_pb'
import { adminClient } from './connect'

export const overviewApi = {
  async get(): Promise<GetOverviewResponse> {
    return adminClient.getOverview({})
  },
}
