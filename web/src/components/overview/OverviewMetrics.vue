<script setup lang="ts">
import { AlertCircle, CheckCircle2, File, HardDrive, UsersRound } from '@lucide/vue'
import type { GetOverviewResponse } from '../../gen/admin/v1/admin_pb'
import { formatBytes, formatCount } from '../../utils/format'

defineProps<{ overview: GetOverviewResponse; issueCount: number }>()
</script>

<template>
  <section class="overview-hero-metrics" aria-label="核心指标">
    <article><span class="metric-icon metric-icon-green"><UsersRound :size="19" /></span><div><small>用户总数</small><strong>{{ formatCount(overview.users?.totalCount) }}</strong><span>{{ formatCount(overview.users?.enabledCount) }} 个已启用</span></div></article>
    <article><span class="metric-icon metric-icon-blue"><File :size="19" /></span><div><small>文件总数</small><strong>{{ formatCount(overview.content?.fileCount) }}</strong><span>{{ formatCount(overview.content?.folderCount) }} 个同步文件夹</span></div></article>
    <article><span class="metric-icon metric-icon-amber"><HardDrive :size="19" /></span><div><small>逻辑存储</small><strong>{{ formatBytes(overview.content?.logicalStorageBytes) }}</strong><span>{{ formatCount(overview.content?.blobCount) }} 个就绪 Blob</span></div></article>
    <article :class="{ 'overview-metric-warning': issueCount > 0 }"><span class="metric-icon" :class="issueCount > 0 ? 'metric-icon-red' : 'metric-icon-green'"><AlertCircle v-if="issueCount > 0" :size="19" /><CheckCircle2 v-else :size="19" /></span><div><small>需要关注</small><strong>{{ formatCount(issueCount) }}</strong><span>{{ issueCount ? '存在待检查项目' : '当前未发现异常' }}</span></div></article>
  </section>
</template>
