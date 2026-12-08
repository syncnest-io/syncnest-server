<script setup lang="ts">
import { ArrowUpToLine } from '@lucide/vue'
import type { TransferActivity } from '../../gen/admin/v1/admin_pb'
import { formatBytes, formatDateTime, formatRelative } from '../../utils/format'
import { transferOwner, transferProgress, transferStatusLabel } from '../../utils/transfer'

defineProps<{ activities: TransferActivity[]; total: number }>()
</script>

<template>
  <section class="transfer-section" aria-labelledby="transfer-list-title">
    <header class="transfer-section-heading"><div><h2 id="transfer-list-title">最近活动</h2><p>按创建时间从新到旧排列</p></div><span>{{ activities.length }} 条</span></header>
    <div v-if="!activities.length" class="transfer-empty"><ArrowUpToLine :size="25" /><strong>{{ total ? '没有匹配的活动' : '暂无上传活动' }}</strong><span>{{ total ? '尝试调整搜索词或状态筛选' : '桌面客户端开始上传后，任务会显示在这里' }}</span></div>
    <div v-else class="transfer-table" role="table" aria-label="传输活动列表">
      <div class="transfer-table-head" role="row"><span role="columnheader">文件</span><span role="columnheader">用户</span><span role="columnheader">进度</span><span role="columnheader">大小</span><span role="columnheader">创建时间</span><span role="columnheader">状态</span></div>
      <div v-for="item in activities" :key="item.id" class="transfer-row" role="row">
        <div class="transfer-file" role="cell"><span class="transfer-file-icon"><ArrowUpToLine :size="18" /></span><span><strong>{{ item.fileName || '未命名文件' }}</strong><small>上传 ID {{ item.id }} · 文件夹 {{ item.folderId }}</small></span></div>
        <div class="transfer-owner" role="cell"><strong>{{ transferOwner(item) }}</strong><small>@{{ item.ownerUsername || item.ownerId }}</small></div>
        <div class="transfer-progress" role="cell"><div><i :style="{ width: `${transferProgress(item)}%` }"></i></div><span>{{ transferProgress(item) }}%</span></div>
        <span class="tabular transfer-size" role="cell">{{ formatBytes(item.transferredBytes) }} / {{ formatBytes(item.expectedBytes) }}</span>
        <span class="transfer-time" role="cell" :title="formatDateTime(item.createdAt)">{{ formatRelative(item.createdAt) }}</span>
        <span role="cell"><span class="transfer-status" :class="`transfer-status-${item.status}`"><i></i>{{ transferStatusLabel(item.status) }}</span></span>
      </div>
    </div>
  </section>
</template>
