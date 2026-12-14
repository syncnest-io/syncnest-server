import type { UserPolicy } from '../gen/admin/v1/admin_pb'

const GIB_IN_BYTES = 1_073_741_824

/** Form state, with capacity fields expressed in GiB as text inputs. */
export interface PolicyDraft {
  quotaGiB: string
  maxFileSizeGiB: string
  maxConcurrentUploads: string
  dailyUploadGiB: string
  dailyUploadCount: string
}

export interface PolicyInput {
  quotaBytes: bigint
  maxFileSizeBytes: bigint
  maxConcurrentUploads: number
  dailyUploadBytes: bigint
  dailyUploadCount: number
}

/** Mirrors model.DefaultPolicy: permissive, except for the 10 GiB per-file cap. */
export const INITIAL_POLICY_DRAFT: PolicyDraft = {
  quotaGiB: '0',
  maxFileSizeGiB: '10',
  maxConcurrentUploads: '0',
  dailyUploadGiB: '0',
  dailyUploadCount: '0',
}

function bytesToGiB(value: bigint): string {
  if (value <= 0n) return '0'
  const amount = Number(value) / GIB_IN_BYTES
  if (!Number.isFinite(amount)) return '0'
  return String(Math.round(amount * 1000) / 1000)
}

function giBToBytes(value: string): bigint {
  const amount = Number(value)
  if (!Number.isFinite(amount) || amount <= 0) return 0n
  return BigInt(Math.round(amount * GIB_IN_BYTES))
}

function toCounter(value: string): number {
  const amount = Number(value)
  if (!Number.isFinite(amount) || amount <= 0) return 0
  return Math.min(4_294_967_295, Math.floor(amount))
}

function isNumeric(value: string): boolean {
  return value.trim() !== '' && Number.isFinite(Number(value))
}

export function policyToDraft(policy: UserPolicy): PolicyDraft {
  return {
    quotaGiB: bytesToGiB(policy.quotaBytes),
    maxFileSizeGiB: bytesToGiB(policy.maxFileSizeBytes),
    maxConcurrentUploads: String(policy.maxConcurrentUploads),
    dailyUploadGiB: bytesToGiB(policy.dailyUploadBytes),
    dailyUploadCount: String(policy.dailyUploadCount),
  }
}

export function draftToInput(draft: PolicyDraft): PolicyInput {
  return {
    quotaBytes: giBToBytes(draft.quotaGiB),
    maxFileSizeBytes: giBToBytes(draft.maxFileSizeGiB),
    maxConcurrentUploads: toCounter(draft.maxConcurrentUploads),
    dailyUploadBytes: giBToBytes(draft.dailyUploadGiB),
    dailyUploadCount: toCounter(draft.dailyUploadCount),
  }
}

/** Returns a user-facing validation message, or null when the draft is valid. */
export function validatePolicyDraft(draft: PolicyDraft): string | null {
  if (!isNumeric(draft.quotaGiB) || Number(draft.quotaGiB) < 0) {
    return '存储配额必须是不小于 0 的数字'
  }
  if (!isNumeric(draft.maxFileSizeGiB) || Number(draft.maxFileSizeGiB) <= 0) {
    return '单文件上限必须大于 0 GiB'
  }
  if (!isNumeric(draft.maxConcurrentUploads) || !Number.isInteger(Number(draft.maxConcurrentUploads)) || Number(draft.maxConcurrentUploads) < 0) {
    return '并发上传数必须是不小于 0 的整数'
  }
  if (!isNumeric(draft.dailyUploadGiB) || Number(draft.dailyUploadGiB) < 0) {
    return '每日上传流量必须是不小于 0 的数字'
  }
  if (!isNumeric(draft.dailyUploadCount) || !Number.isInteger(Number(draft.dailyUploadCount)) || Number(draft.dailyUploadCount) < 0) {
    return '每日上传次数必须是不小于 0 的整数'
  }
  const quota = Number(draft.quotaGiB)
  if (quota > 0 && Number(draft.maxFileSizeGiB) > quota) {
    return '单文件上限不能大于存储配额'
  }
  return null
}
